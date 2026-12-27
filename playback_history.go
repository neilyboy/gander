package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Private controller state only. Keys follow verified serials across address changes.
type playbackHour struct {
	Reconnects, Avoided, Ready, Limits                       int
	At                                                       int64
	Moving, Still, Unknown, RelayGaps, ErrorSamples, Resumed int
}
type playbackEvent struct {
	At    int64
	Label string
}
type playbackHistory struct {
	Pilot                *pilotWindow `json:",omitempty"`
	Enabled              bool
	Next, Last           int64
	Status               string
	Hours                []playbackHour
	Events               []playbackEvent
	Pending              string `json:",omitempty"`
	LastError, LastIssue int64  `json:",omitempty"`
	Generation           uint64
	LastRetry            map[string]int64 `json:",omitempty"`
}
type playbackBook map[string]*playbackHistory

var historyMu sync.Mutex
var historyWake = make(chan struct{}, 1)

func historyPath() string { return filepath.Join(dataDir, "playback-history.json") }
func readPlaybackBook() (playbackBook, error) {
	raw, e := os.ReadFile(historyPath())
	if os.IsNotExist(e) {
		return playbackBook{}, nil
	}
	var b playbackBook
	if e != nil || json.Unmarshal(raw, &b) != nil || b == nil {
		return nil, errors.New("playback history unavailable")
	}
	for _, h := range b {
		if h == nil {
			return nil, errors.New("invalid playback history")
		}
	}
	return b, nil
}
func savePlaybackBook(b playbackBook) error {
	raw, e := json.Marshal(b)
	if e != nil {
		return e
	}
	p := historyPath()
	if e = os.WriteFile(p+".new", raw, 0600); e != nil {
		return e
	}
	return os.Rename(p+".new", p)
}
func (h *playbackHistory) trim(now int64) bool {
	old := now - 7*24*3600
	changed := false
	if h.Pilot != nil {
		for len(h.Pilot.Hours) > 0 && h.Pilot.Hours[0].At <= old {
			h.Pilot.Hours = h.Pilot.Hours[1:]
			changed = true
		}
		if len(h.Pilot.Hours) == 0 {
			h.Pilot = nil
			changed = true
		}
	}
	for len(h.Hours) > 0 && h.Hours[0].At <= old {
		h.Hours = h.Hours[1:]
		changed = true
	}
	for len(h.Events) > 0 && (h.Events[0].At <= old || len(h.Events) > 60) {
		h.Events = h.Events[1:]
		changed = true
	}
	if h.Last != 0 && h.Last <= old {
		h.Status = ""
		h.Last = 0
		h.Pending = ""
		h.LastError = 0
		h.LastIssue = 0
		h.LastRetry = nil
		changed = true
	}
	return changed
}
func (h *playbackHistory) record(now int64, r playbackReport) {
	h.trim(now)
	prev := h.Pending
	if now-h.Last > 90 || now < h.Last {
		prev = ""
	}
	h.Pending = ""
	h.Last = now
	h.Status = r.State
	h.Next = now + 60
	if h.Pilot != nil && (r.trial != h.Pilot.Key || now <= h.Pilot.LastSample || now-h.Pilot.LastSample > 90 || r.State != "Video advancing") {
		h.Pilot.CleanRun = 0
	}
	if r.State == "Idle" || r.State == "Unavailable" {
		h.Next = now + 180
		return
	}
	hour := now - now%3600
	if len(h.Hours) == 0 || h.Hours[len(h.Hours)-1].At < hour {
		h.Hours = append(h.Hours, playbackHour{At: hour})
	}
	bucket := &h.Hours[len(h.Hours)-1]
	trial := h.trialBucket(now, r.trial)
	interrupted := false
	event := func(label string) { h.Events = append(h.Events, playbackEvent{At: now, Label: label}) }
	for _, m := range r.marks {
		if m.ms <= h.LastRetry[m.kind] || retryLabels[m.kind] == "" {
			continue
		}
		if h.LastRetry == nil {
			h.LastRetry = map[string]int64{}
		}
		h.LastRetry[m.kind] = m.ms
		if trial != nil {
			switch m.kind {
			case "retry_started":
				trial.Reconnects++
				interrupted = true
			case "retry_ready":
				trial.Ready++
			case "retry_avoided":
				trial.Avoided++
			case "retry_limit":
				trial.Limits++
				interrupted = true
			}
		}
		switch m.kind {
		case "retry_started":
			bucket.Reconnects++
		case "retry_avoided":
			bucket.Avoided++
		case "retry_ready":
			bucket.Ready++
		case "retry_limit":
			bucket.Limits++
		}
		event(retryLabels[m.kind])
	}
	moving := r.State == "Video advancing"
	still := r.State == "No frame advance sampled"
	switch {
	case moving:
		bucket.Moving++
	case still:
		bucket.Still++
	default:
		bucket.Unknown++
	}
	gap := r.Relay != nil && r.Relay.PacketMS != nil && *r.Relay.PacketMS >= 3000
	if trial != nil {
		switch {
		case moving:
			trial.Moving++
			if trial.FirstMoving == 0 {
				trial.FirstMoving = now
			}
			trial.LastMoving = now
		case still:
			trial.Still++
		default:
			trial.Unknown++
		}
		if gap {
			trial.RelayGaps++
		}
		if r.Parser != nil && *r.Parser > 0 {
			// The observation time is not the time of the underlying error.
			// An unidentified newer trace must clear an older attribution.
			trial.ParserSeenAt, trial.ReaderCode = now, 0
			for code, label := range readerNames {
				if label == r.Reader {
					trial.ReaderCode = code
					break
				}
			}
		}
		if r.EventAge != nil {
			trial.ErrorSamples++
			trial.CheckedErrors++
			at := now - int64(*r.EventAge)
			if at > h.Pilot.LastErrorAt+5 {
				trial.ErrorWindows++
				h.Pilot.LastErrorAt = at
			}
		}
		h.Pilot.LastSample = now
		if moving && !gap && !interrupted && r.Errors != nil && *r.Errors == 0 && r.Parser != nil && *r.Parser == 0 && r.EventAge == nil {
			h.Pilot.CleanRun++
		} else {
			h.Pilot.CleanRun = 0
		}
	}
	if gap {
		bucket.RelayGaps++
	}
	if r.EventAge != nil {
		bucket.ErrorSamples++
		at := now - int64(*r.EventAge)
		if at > h.LastError+5 {
			event("Recent player or parser error observed")
			h.LastError = at
		}
	}
	if r.Relay != nil && r.Relay.Issue != "" {
		at := now - int64(r.Relay.IssueSec)
		if at > h.LastIssue+5 {
			label := "Login relay interruption"
			if r.Relay.Resumed {
				label = "Login relay interruption · packets resumed"
			}
			event(label)
			h.LastIssue = at
		}
	}
	switch prev {
	case "video":
		if moving {
			bucket.Resumed++
			event("Video advanced on recheck")
		} else if still {
			event("Still on recheck · pause or stall")
		} else {
			event("Video recheck inconclusive")
		}
	case "relay":
		if gap {
			event("Login packet gap persisted")
		} else if r.Relay != nil && r.Relay.PacketMS != nil && *r.Relay.PacketMS >= 0 {
			event("Login packets resumed on recheck")
		} else {
			event("Relay recheck inconclusive")
		}
	case "":
		if still {
			h.Pending = "video"
			event("No frame advance · recheck scheduled")
		} else if gap {
			h.Pending = "relay"
			event("Login packet gap · recheck scheduled")
		}
	}
	if h.Pending != "" {
		h.Next = now + 15
	}
	h.trim(now)
}

func playbackHistoryAPI(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	var req struct{ Address, Action string }
	if decodeBody(r, &req) != nil || !oneOf(req.Action, "read", "enable", "disable", "clear") {
		writeErr(w, errors.New("choose a history action"))
		return
	}
	b, e := householdRecord(req.Address)
	if e != nil {
		writeErr(w, e)
		return
	}
	historyMu.Lock()
	defer historyMu.Unlock()
	book, e := readPlaybackBook()
	if e != nil {
		writeErr(w, e)
		return
	}
	k := setupKey(b.Serial)
	h := book[k]
	if h == nil {
		h = &playbackHistory{}
	}
	now := time.Now().Unix()
	h.trim(now)
	if req.Action != "read" {
		h.Generation++
		switch req.Action {
		case "clear":
			h = &playbackHistory{Generation: h.Generation, Enabled: h.Enabled}
		case "enable":
			h.Enabled = true
		case "disable":
			h.Enabled = false
		}
		h.Next = 0
		h.Pending = ""
		book[k] = h
		if savePlaybackBook(book) != nil {
			writeErr(w, errors.New("could not save playback settings"))
			return
		}
		select {
		case historyWake <- struct{}{}:
		default:
		}
	}
	view := *h
	view.Pilot = nil
	writeJSON(w, &view)
}

type playbackSummary struct {
	Reconnects, Avoided, Limits int
	Enabled                     bool
	Last                        int64
	Status                      string
	Pending                     bool
	Moving, Still, Errors, Gaps int
}

func (h *playbackHistory) summary(now int64) playbackSummary {
	s := playbackSummary{Enabled: h.Enabled, Last: h.Last, Status: h.Status, Pending: h.Pending != ""}
	cutoff := now - now%3600 - 23*3600
	for _, v := range h.Hours {
		if v.At >= cutoff && v.At <= now {
			s.Moving += v.Moving
			s.Still += v.Still
			s.Errors += v.ErrorSamples
			s.Gaps += v.RelayGaps
			s.Reconnects += v.Reconnects
			s.Avoided += v.Avoided
			s.Limits += v.Limits
		}
	}
	return s
}
func playbackSummaryAPI(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	historyMu.Lock()
	book, e := readPlaybackBook()
	historyMu.Unlock()
	if e != nil {
		writeErr(w, e)
		return
	}
	now := time.Now().Unix()
	rows := map[string]playbackSummary{}
	for _, b := range loadState().Boxes {
		current, err := householdRecord(b.Address)
		if err != nil || current.Serial != b.Serial {
			continue
		}
		h := book[setupKey(b.Serial)]
		if h == nil {
			h = &playbackHistory{}
		}
		h.trim(now)
		rows[b.ID] = h.summary(now)
	}
	writeJSON(w, rows)
}

func runPlaybackHistory() {
	tick := time.NewTicker(5 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-tick.C:
		case <-historyWake:
		}
		playbackHistoryStep(time.Now().Unix())
	}
}
func playbackHistoryStep(now int64) {
	historyMu.Lock()
	book, e := readPlaybackBook()
	dirty, due := false, false
	for _, h := range book {
		if h.trim(now) {
			dirty = true
		}
		if h.Enabled && h.Next <= now {
			due = true
		}
	}
	if dirty {
		e = savePlaybackBook(book)
	}
	historyMu.Unlock()
	if e != nil || !due || !bench.TryLock() {
		return
	}
	defer bench.Unlock()
	var chosen BoxRecord
	var candidate *playbackHistory
	for _, b := range loadState().Boxes {
		h := book[setupKey(b.Serial)]
		if h == nil || !h.Enabled || h.Next > now || candidate != nil && h.Next >= candidate.Next {
			continue
		}
		current, e := householdRecord(b.Address)
		if e == nil && current.Serial == b.Serial {
			chosen = current
			candidate = h
		}
	}
	if candidate == nil {
		return
	}
	r, e := samplePlayback(context.Background(), chosen, true)
	if e != nil {
		r = playbackReport{State: "Unavailable"}
	}
	historyMu.Lock()
	defer historyMu.Unlock()
	book, e = readPlaybackBook()
	if e != nil {
		return
	}
	h := book[setupKey(chosen.Serial)]
	if h == nil || !h.Enabled || h.Generation != candidate.Generation {
		return
	}
	h.record(time.Now().Unix(), r)
	_ = savePlaybackBook(book)
}
