package main

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestHistorySummaryWindow(t *testing.T) {
	now := int64(360000)
	h := playbackHistory{Enabled: true, Pending: "video", Hours: []playbackHour{{At: now - 86400, Moving: 100}, {At: now - 23*3600, Still: 1}, {At: now, Moving: 2, RelayGaps: 1, ErrorSamples: 1}}}
	s := h.summary(now)
	if s.Moving != 2 || s.Still != 1 || !s.Pending || s.Gaps != 1 || s.Errors != 1 {
		t.Fatal(s)
	}
}

func TestPlaybackRechecks(t *testing.T) {
	now := time.Now().Unix()
	h := playbackHistory{Enabled: true}
	still := playbackReport{State: "No frame advance sampled"}
	moving := playbackReport{State: "Video advancing"}
	h.record(now, still)
	if h.Pending != "video" || h.Next != now+15 {
		t.Fatal(h)
	}
	h.record(now+16, moving)
	if h.Hours[len(h.Hours)-1].Resumed != 1 || h.Pending != "" {
		t.Fatal(h)
	}
	h.record(now+80, still)
	h.record(now+96, still)
	if h.Pending != "" || !strings.Contains(h.Events[len(h.Events)-1].Label, "pause") {
		t.Fatal(h)
	}
	h.record(now+180, still)
	h.record(now+195, playbackReport{State: "Idle"})
	if h.Pending != "" || h.Next != now+375 {
		t.Fatal(h)
	}
	ms := int64(4200)
	age := 7
	moving.Relay = &relayReading{PacketMS: &ms, Issue: "gap", IssueSec: 8}
	moving.EventAge = &age
	h.record(now+400, moving)
	if h.Pending != "relay" {
		t.Fatal(h)
	}
	n := len(h.Events)
	age += 16
	ms = 50
	moving.Relay.IssueSec += 16
	h.record(now+416, moving)
	if len(h.Events) != n+1 || h.Pending != "" {
		t.Fatal("duplicate event or missed recovery")
	}
	for i := 1; i <= 220; i++ {
		age = 1
		h.record(now+int64(i*3600), moving)
	}
	if len(h.Events) > 60 || len(h.Hours) > 168 {
		t.Fatal("unbounded history")
	}
	h.trim(now + 400*3600)
	if h.Last != 0 || len(h.Hours) != 0 || len(h.Events) != 0 {
		t.Fatal("stale records")
	}
}

func TestPlaybackHistoryLifecycle(t *testing.T) {
	old := dataDir
	dataDir = t.TempDir()
	defer func() { dataDir = old }()
	s := defaultState()
	s.Boxes = []BoxRecord{{ID: "192.0.2.4:5555", Address: "192.0.2.4:5555", Serial: "private-test-serial", Name: "private-test-name"}}
	if e := saveState(s); e != nil {
		t.Fatal(e)
	}
	action := func(act string) playbackHistory {
		req := httptest.NewRequest("POST", "/", strings.NewReader(`{"address":"192.0.2.4:5555","action":"`+act+`"}`))
		w := httptest.NewRecorder()
		playbackHistoryAPI(w, req)
		var h playbackHistory
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &h) != nil {
			t.Fatal(w.Code)
		}
		return h
	}
	if action("read").Enabled || !action("enable").Enabled {
		t.Fatal("opt-in failed")
	}
	b, e := readPlaybackBook()
	if e != nil {
		t.Fatal(e)
	}
	h := b[setupKey(s.Boxes[0].Serial)]
	h.record(time.Now().Unix(), playbackReport{State: "Video advancing", Note: "private-test-note"})
	if e = savePlaybackBook(b); e != nil {
		t.Fatal(e)
	}
	raw, _ := os.ReadFile(historyPath())
	if strings.Contains(string(raw), "private-test") || strings.Contains(string(raw), "192.0.2.") {
		t.Fatal("private details persisted")
	}
	if len(action("read").Hours) != 1 {
		t.Fatal("history not saved")
	}
	if cleared := action("clear"); !cleared.Enabled || len(cleared.Hours) > 0 {
		t.Fatal(cleared)
	}
	if action("disable").Enabled {
		t.Fatal("disable failed")
	}
}
