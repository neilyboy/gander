package main

import (
	"encoding/json"
	"strings"
	"testing"
)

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
