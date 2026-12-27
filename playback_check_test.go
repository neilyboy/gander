package main

import (
	"encoding/json"
	"os/exec"
	"strings"
	"testing"
)

func TestReaderFilter(t *testing.T) {
	if _, err := exec.LookPath("awk"); err != nil {
		t.Skip("requires awk")
	}
	const failure = "1800000000.000 1 2 E LoadTask: java.lang.ArrayIndexOutOfBoundsException private\n"
	const frame = "1800000000.001 1 2 E LoadTask: at androidx.media3.extractor.ts.H264Reader.consume(private)\n"
	a := frameSample{pid: 1}
	for raw, want := range map[string]string{
		failure + frame: "H.264 video", frame: "", failure + frame + failure: "",
		failure + strings.Replace(frame, "H264Reader", "Unknown", 1):   "",
		failure + strings.Replace(frame, "0000.001", "0002.001", 1):    "",
		failure + strings.Replace(frame, "H264Reader", "Ac3Reader", 1): "AC-3 audio",
	} {
		cmd := exec.Command("awk", "-v", "now=1800000005", counterFilter)
		cmd.Stdin = strings.NewReader(raw)
		out, err := cmd.Output()
		if err != nil || strings.Contains(string(out), "private") || playbackResult(a, a, string(out)).Reader != want || playbackResult(a, frameSample{}, string(out)).Reader != "" {
			t.Fatalf("unexpected filter output: %q %v", out, err)
		}
	}
}

func TestParserTraceSurvivesControllerRestartWithoutRawLogs(t *testing.T) {
	if _, err := exec.LookPath("awk"); err != nil {
		t.Skip("requires awk")
	}
	old := dataDir
	dataDir = t.TempDir()
	defer func() { dataDir = old }()
	const now = int64(1800000005)
	j := &fleetJob{ID: "fixture", Digest: "build"}
	for class, want := range map[string]string{
		"H264Reader": "H.264 video", "H265Reader": "HEVC video",
		"AdtsReader": "AAC audio", "LatmReader": "AAC audio",
		"Ac3Reader": "AC-3 audio", "TsExtractor": "MPEG transport", "Unmapped": "",
	} {
		t.Run(class, func(t *testing.T) {
			cmd := exec.Command("awk", "-v", "now=1800000005", counterFilter)
			cmd.Stdin = strings.NewReader("1800000000.000 1 2 E LoadTask: java.lang.ArrayIndexOutOfBoundsException trace-marker\n" +
				"1800000000.001 1 2 E LoadTask: at androidx.media3.extractor.ts." + class + ".consume(trace-marker)\n")
			out, err := cmd.Output()
			if err != nil {
				t.Fatal(err)
			}
			report := playbackResult(frameSample{pid: 1, last: 10}, frameSample{pid: 1, last: 11}, string(out))
			report.trial = evidenceKey(j)
			h := &playbackHistory{Enabled: true}
			h.record(now, report)
			if err := savePlaybackBook(playbackBook{"test": h}); err != nil {
				t.Fatal(err)
			}
			book, err := readPlaybackBook()
			if err != nil || book["test"] == nil {
				t.Fatal("missing history after reload")
			}
			e := collectEvidence(j, 1, book["test"], now+600)
			if e.Reader != want || e.ParserSeenAt != now || e.Totals.ErrorWindows != 1 || e.CleanRun != 0 {
				t.Fatal("incorrect reader, observation time or error count")
			}
			for _, value := range []any{book, e} {
				data, err := json.Marshal(value)
				if err != nil || strings.Contains(string(data), "trace-marker") || strings.Contains(string(data), class) {
					t.Fatal("raw diagnostic detail persisted")
				}
			}
		})
	}
}

func TestRecoveryHistoryOverlappingSamples(t *testing.T) {
	a := frameSample{pid: 123}
	raw := "retry retry_started 1800000000123\nretry retry_ready 1800000000999\nretry retry_started 1800000002211\nretry private 1800000003000\nretry retry_limit -1"
	r := playbackResult(a, a, raw)
	if r.Recovery["retry_started"] != 2 || len(r.marks) != 3 || playbackResult(a, frameSample{pid: 321}, raw).Recovery != nil {
		t.Fatal("event filtering")
	}
	h := playbackHistory{}
	h.record(1800000005, r)
	h.record(1800000065, r)
	if len(h.Events) != 3 || h.summary(1800000065).Reconnects != 2 || h.Hours[0].Ready != 1 {
		t.Fatal(h.Events)
	}
	b, _ := json.Marshal(r)
	if strings.Contains(string(b), "private") || strings.Contains(string(b), "180000000") {
		t.Fatal("raw content escaped")
	}
}

func TestRelayEvidence(t *testing.T) {
	ms := int64(140)
	age := 12
	s := meshStatus{Streams: 1, relay: &relayReading{PacketMS: &ms, Issue: "timeout", IssueSec: 18, Resumed: true}}
	check := func(want string, visible bool) {
		r := playbackReport{EventAge: &age}
		r.compareRelay(s)
		if (r.Relay != nil) != visible || !strings.Contains(r.Note, want) {
			t.Fatal(r.Note)
		}
	}
	check("within 15 seconds", true)
	age = 99
	check("No matching TV", true)
	ms = 4000
	check("three seconds", true)
	ms = 100
	s.Streams = 2
	check("Several", false)
	s.Streams = 0
	check("No active", false)
	s.Streams = 1
	s.relay.Issue = "private upstream text"
	check("unavailable", false)
	s.relay = nil
	check("unavailable", false)
}

func TestPlaybackSample(t *testing.T) {
	a := parseFrames("player 20\nframe 50000 59.94\nframe 12 25")
	b := parseFrames("player 20\nframe 50100 59.94\nframe 55000 NaN")
	r := playbackResult(a, b, "RSSI: -48\ntunnel 1\nevents 0 2\nprivate text")
	if r.State != "Video advancing" || r.FPS != 59.9 || *r.Signal != -48 || !*r.Tunnel || *r.Errors != 0 || *r.Parser != 2 {
		t.Fatal(r)
	}
	raw, _ := json.Marshal(r)
	if strings.Contains(string(raw), "private") {
		t.Fatal("raw details returned")
	}
	if playbackResult(a, a, "").State != "No frame advance sampled" {
		t.Fatal("frozen frame")
	}
	b.pid++
	if playbackResult(a, b, "events 0 0").Errors != nil {
		t.Fatal("process changed")
	}
	r = playbackResult(frameSample{}, frameSample{}, "RSSI: -127\ntunnel 9\nevents 0 0")
	if r.FPS != 0 || r.Signal != nil || r.Tunnel != nil || r.Errors != nil {
		t.Fatal("missing evidence treated as success")
	}
}
