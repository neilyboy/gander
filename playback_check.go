package main

import (
	"context"
	"errors"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Filter on the TV. Never return layer names, account details, channel data,
// network addresses, SSIDs, player messages or raw command errors to the UI.
const playbackSample = `
pid=$(pidof tv.vanilla.live | awk '{print $1}')
case "$pid" in ''|*[!0-9]*) echo absent; exit 0;; esac
echo player "$pid"
dumpsys SurfaceFlinger --list 2>/dev/null | grep -F 'SurfaceView' | grep -F 'tv.vanilla.live' | head -8 | while IFS= read -r layer; do
 dumpsys SurfaceFlinger --latency "$layer" 2>/dev/null | tail -128 | awk 'NF==3 && $2>0 && $2<9e18 {if(!first)first=$2; last=$2;n++} END {if(n>=3 && last>first)printf "frame %.0f %.2f\n",last,(n-1)*1e9/(last-first)}'
done
`

const playbackCounters = `
cmd wifi status 2>/dev/null | grep -oE 'RSSI: -?[0-9]+' | head -1
ip -o -4 addr show 2>/dev/null | awk '/ inet /{known=1} /: tun.* inet /{up=1} END{if(known)print "tunnel",up+0}'
pid=$(pidof tv.vanilla.live | awk '{print $1}')
case "$pid" in ''|*[!0-9]*) exit 0;; esac
now=$(date +%s)
logcat -d -v epoch --pid="$pid" -t 2500 2>/dev/null | awk -v now="$now" '` + counterFilter + `'
`

const counterFilter = `
$1+0>1000000000 && $1<=now+1 {seen=1;if($1<now-300)next
 if(/ExoPlayerImplInternal: Playback error/){errors++;last=$1}
 if(/LoadTask:.*ArrayIndexOutOfBoundsException/){parser++;last=$1;remaining=12;kind=0;stamp=$1}
 else if(remaining>0 && $5=="LoadTask:" && $1>=stamp && $1-stamp<=1){
   remaining--
   if($6=="at" && $7~/^androidx[.]media3[.]extractor[.]ts[.]/){
     if($7~/[.]H264Reader[$.]/)kind=1
     else if($7~/[.]H265Reader[$.]/)kind=2
     else if($7~/[.](AdtsReader|LatmReader)[$.]/)kind=3
     else if($7~/[.]Ac3Reader[$.]/)kind=4
     else if($7~/[.]TsExtractor[$.]/)kind=5
     if(kind)remaining=0
   }
 }
 if($5=="TumbleHealth:" && NF==6 && $6~/^retry_(started|avoided|ready|limit)$/)printf "retry %s %.0f\n",$6,$1*1000
} END{if(seen)print "events",errors+0,parser+0;if(last)print "age",int(now-last);if(kind)print "reader",kind}
`

// Only these fixed labels may cross from device diagnostics into pilot history.
var readerNames = [...]string{"", "H.264 video", "HEVC video", "AAC audio", "AC-3 audio", "MPEG transport"}

type playbackReport struct {
	Reader   string `json:"reader,omitempty"`
	trial    string
	Recovery map[string]int `json:"recovery,omitempty"`
	marks    []retryMark
	Relay    *relayReading `json:"relay,omitempty"`
	Note     string        `json:"note,omitempty"`
	EventAge *int          `json:"eventAge,omitempty"`
	State    string        `json:"state"`
	FPS      float64       `json:"fps,omitempty"`
	Signal   *int          `json:"signal,omitempty"`
	Tunnel   *bool         `json:"tunnel,omitempty"`
	Errors   *int          `json:"errors,omitempty"`
	Parser   *int          `json:"parser,omitempty"`
	Streams  *int          `json:"streams,omitempty"`
}

type retryMark struct {
	kind string
	ms   int64
}

var retryLabels = map[string]string{
	"retry_started": "TumbleTV started a reconnect",
	"retry_ready":   "TumbleTV reported ready after retry",
	"retry_avoided": "TumbleTV resumed before retry",
	"retry_limit":   "TumbleTV reached its retry limit",
}

type frameSample struct {
	pid  int
	last int64
	fps  float64
}

func parseFrames(raw string) frameSample {
	var f frameSample
	for _, line := range strings.Split(raw, "\n") {
		v := strings.Fields(line)
		if len(v) == 2 && v[0] == "player" {
			f.pid, _ = strconv.Atoi(v[1])
		}
		if len(v) != 3 || v[0] != "frame" {
			continue
		}
		last, e := strconv.ParseInt(v[1], 10, 64)
		rate, err := strconv.ParseFloat(v[2], 64)
		if e == nil && err == nil && last > f.last && rate > 0 && rate <= 360 {
			f.last = last
			f.fps = rate
		}
	}
	return f
}
func playbackResult(a, b frameSample, raw string) playbackReport {
	var reader int
	r := playbackReport{State: "Frame data unavailable"}
	switch {
	case a.pid <= 0 && b.pid <= 0:
		r.State = "TumbleTV not detected"
	case a.pid != b.pid:
		r.State = "Player changed during check"
	case a.last > 0 && b.last > a.last:
		r.State = "Video advancing"
		r.FPS = math.Round(b.fps*10) / 10
	case a.last > 0 && a.last == b.last:
		r.State = "No frame advance sampled"
	}
	for _, line := range strings.Split(raw, "\n") {
		v := strings.Fields(line)
		if len(v) < 2 {
			continue
		}
		if v[0] == "retry" && len(v) == 3 && a.pid == b.pid && b.pid > 0 && retryLabels[v[1]] != "" && len(r.marks) < 2500 {
			ms, err := strconv.ParseInt(v[2], 10, 64)
			if err == nil && ms >= 1000000000000 && ms < 10000000000000 {
				if r.Recovery == nil {
					r.Recovery = map[string]int{}
				}
				r.Recovery[v[1]]++
				r.marks = append(r.marks, retryMark{v[1], ms})
			}
			continue
		}
		x, e := strconv.Atoi(v[1])
		if e != nil {
			continue
		}
		switch v[0] {
		case "reader":
			if len(v) == 2 {
				reader = x
			}
		case "age":
			if a.pid == b.pid && b.pid > 0 && x >= 0 && x <= 300 {
				r.EventAge = &x
			}
		case "RSSI:":
			if x >= -110 && x < 0 {
				r.Signal = &x
			}
		case "tunnel":
			if x == 0 || x == 1 {
				up := x == 1
				r.Tunnel = &up
			}
		case "events":
			if len(v) == 3 && a.pid == b.pid && b.pid > 0 {
				y, e := strconv.Atoi(v[2])
				if e == nil && x >= 0 && x <= 2500 && y >= 0 && y <= 2500 {
					r.Errors = &x
					r.Parser = &y
				}
			}
		}
	}
	if r.Parser != nil && *r.Parser > 0 && reader > 0 && reader < len(readerNames) {
		r.Reader = readerNames[reader]
	}
	return r
}

func checkPlayback(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	var req struct{ Address string }
	if decodeBody(r, &req) != nil || req.Address == "" {
		writeErr(w, errors.New("select a household TV"))
		return
	}
	if !bench.TryLock() {
		writeErr(w, errAuditBusy)
		return
	}
	defer bench.Unlock()
	b, e := householdRecord(req.Address)
	if e != nil {
		writeErr(w, e)
		return
	}
	report, e := samplePlayback(r.Context(), b, false)
	if e != nil {
		writeErr(w, e)
		return
	}
	writeJSON(w, report)
}

// Caller holds bench. Background samples never launch or wake a player.
func samplePlayback(ctx context.Context, b BoxRecord, background bool) (playbackReport, error) {
	a := ADB{path: findADB(), target: normalizeTarget(b.Address)}
	if a.path == "" {
		return playbackReport{}, errors.New("platform tools unavailable")
	}
	if state, _ := a.run(3*time.Second, "get-state"); strings.TrimSpace(state) != "device" {
		_, _ = ADB{path: a.path}.run(5*time.Second, "connect", a.target)
	}
	if adbDeviceSerial(a) != b.Serial {
		return playbackReport{}, errors.New("TV offline or identity not verified")
	}
	if background {
		awake, e := a.run(4*time.Second, "shell", "dumpsys power | grep -m1 mWakefulness=")
		if e != nil || !strings.Contains(awake, "mWakefulness=") {
			return playbackReport{}, errors.New("power unknown")
		}
		if !strings.Contains(awake, "mWakefulness=Awake") {
			return playbackReport{State: "Idle"}, nil
		}
		front := foregroundPackage(a)
		if front == "" {
			return playbackReport{}, errors.New("app unknown")
		}
		if front != "tv.vanilla.live" {
			return playbackReport{State: "Idle"}, nil
		}
	}
	first, e := a.run(5*time.Second, "shell", playbackSample)
	if e != nil {
		return playbackReport{}, errors.New("frame sample unavailable")
	}
	start := time.Now()
	counters, _ := a.run(5*time.Second, "shell", playbackCounters)
	select {
	case <-ctx.Done():
		return playbackReport{}, ctx.Err()
	case <-time.After(time.Second - time.Since(start)):
	}
	second, e := a.run(5*time.Second, "shell", playbackSample)
	before, after := parseFrames(first), parseFrames(second)
	trial := ""
	if background && e == nil && before.pid > 0 && before.pid == after.pid {
		trial = verifiedTrial(b, func() string {
			sum, err := a.run(5*time.Second, "shell", `
path=$(pm path tv.vanilla.live)
case "$path" in package:/*/base.apk) ;; *) exit 1;; esac
sha256sum "${path#package:}" | awk 'NR==1 {print $1}'`)
			if err != nil {
				return ""
			}
			return strings.TrimSpace(sum)
		})
	}
	current, err := householdRecord(b.Address)
	if e != nil || err != nil || current.Serial != b.Serial || adbDeviceSerial(a) != b.Serial {
		return playbackReport{}, errors.New("TV changed or second sample unavailable")
	}
	report := playbackResult(before, after, counters)
	report.trial = trial
	s := loadState()
	s.Boxes = []BoxRecord{b}
	if status, ok := roomChecks(s)[chanmeshUsernameForBox(b, s.ChanMesh)]; ok {
		report.compareRelay(status)
	}
	return report, nil
}
