package main

import (
	"encoding/json"
	"errors"
	"time"
)

// A new job testing the same APK must not inherit a previous trial's evidence.
type pilotWindow struct {
	LastErrorAt, LastSample int64
	CleanRun                int
	Key                     string
	Hours                   []pilotHour
}
type pilotHour struct {
	ParserSeenAt                                                                 int64 `json:",omitempty"`
	ReaderCode                                                                   int   `json:",omitempty"`
	ErrorWindows, CheckedErrors, Ready                                           int
	At                                                                           int64
	Moving, Still, Unknown, ErrorSamples, RelayGaps, Reconnects, Avoided, Limits int
	FirstMoving, LastMoving                                                      int64
}
type pilotEvidence struct {
	ReviewID     string
	ParserSeenAt int64  `json:",omitempty"`
	Reader       string `json:",omitempty"`
	CleanRun     int
	LastSample   int64
	Job          string
	Version      int64
	Monitoring   bool
	Totals       pilotHour
}

func reviewPlayer(p planState) *fleetJob {
	j := activePilot(p)
	if j == nil || j.Status != "review" || j.PilotApp != "" || !j.Canary || len(j.Targets) < 2 ||
		p.Golden == nil || p.Golden.Key != j.PilotKey || p.Golden.Reference != j.Targets[0].ID ||
		j.Targets[0].State != "done" || j.Targets[0].Serial == "" || j.ID == "" {
		return nil
	}
	b := p.Builds[j.Digest]
	if b.Package != "tv.vanilla.live" || b.Digest != j.Digest || !digestPattern.MatchString(j.Digest) || b.Version <= p.Golden.Version {
		return nil
	}
	return j
}

func evidenceKey(j *fleetJob) string { return setupKey("trial:" + j.ID + ":" + j.Digest) }

// Only the foreground reference is eligible. Validate the installed artifact,
// rather than treating a time range or a version label as a verified build.
func verifiedTrial(b BoxRecord, readHash func() string) string {
	ledgerMu.Lock()
	p, err := readLedger()
	ledgerMu.Unlock()
	if err != nil {
		return ""
	}
	j := reviewPlayer(p)
	if j == nil || j.Targets[0].ID != b.ID || j.Targets[0].Serial != b.Serial || readHash() != j.Digest {
		return ""
	}
	return evidenceKey(j)
}

func (h *playbackHistory) trialBucket(now int64, key string) *pilotHour {
	if key == "" {
		return nil
	}
	if h.Pilot == nil || h.Pilot.Key != key {
		h.Pilot = &pilotWindow{Key: key}
	}
	hours := h.Pilot.Hours
	at := now - now%3600
	if len(hours) == 0 || hours[len(hours)-1].At < at {
		hours = append(hours, pilotHour{At: at})
		h.Pilot.Hours = hours
	}
	if hours[len(hours)-1].At != at {
		return nil
	}
	return &hours[len(hours)-1]
}

func collectEvidence(j *fleetJob, version int64, h *playbackHistory, now int64) pilotEvidence {
	e := pilotEvidence{Job: j.ID, Version: version}
	if h == nil {
		return e
	}
	e.Monitoring = h.Enabled
	if h.Pilot == nil || h.Pilot.Key != evidenceKey(j) {
		return e
	}
	t := &e.Totals
	if h.Pilot.LastSample > now-7*86400 && h.Pilot.LastSample <= now {
		e.LastSample = h.Pilot.LastSample
		if h.Enabled && now-e.LastSample <= 90 {
			e.CleanRun = h.Pilot.CleanRun
		}
	}
	for _, v := range h.Pilot.Hours {
		if v.At <= now-7*86400 || v.At > now {
			continue
		}
		t.Moving += v.Moving
		if v.ParserSeenAt > e.ParserSeenAt && v.ParserSeenAt >= v.At && v.ParserSeenAt < v.At+3600 && v.ParserSeenAt <= now {
			e.ParserSeenAt, e.Reader = v.ParserSeenAt, ""
			if v.ReaderCode > 0 && v.ReaderCode < len(readerNames) {
				e.Reader = readerNames[v.ReaderCode]
			}
		}
		t.Still += v.Still
		t.Unknown += v.Unknown
		t.ErrorSamples += v.ErrorSamples
		t.ErrorWindows += v.ErrorWindows
		t.CheckedErrors += v.CheckedErrors
		t.Ready += v.Ready
		t.RelayGaps += v.RelayGaps
		t.Reconnects += v.Reconnects
		t.Avoided += v.Avoided
		t.Limits += v.Limits
		if v.FirstMoving > 0 && (t.FirstMoving == 0 || v.FirstMoving < t.FirstMoving) {
			t.FirstMoving = v.FirstMoving
		}
		if v.LastMoving > t.LastMoving {
			t.LastMoving = v.LastMoving
		}
	}
	return e
}

func reviewEvidence(p planState) *pilotEvidence {
	historyMu.Lock()
	defer historyMu.Unlock()
	return reviewEvidenceLocked(p)
}

func reviewEvidenceLocked(p planState) *pilotEvidence {
	j := reviewPlayer(p)
	if j == nil {
		return nil
	}
	book, err := readPlaybackBook()
	if err != nil {
		return nil
	}
	e := collectEvidence(j, p.Builds[j.Digest].Version, book[setupKey(j.Targets[0].Serial)], time.Now().Unix())
	e.ReviewID = playbackReviewID(j, e)
	return &e
}

// A stale confirmation must not queue the fleet after an interruption.
// Ordinary advancing frames need not invalidate an open confirmation.
func playbackReviewID(j *fleetJob, e pilotEvidence) string {
	e.ReviewID, e.LastSample, e.CleanRun = "", 0, 0
	e.Totals.LastMoving = 0
	if e.Totals.Moving > 0 {
		e.Totals.Moving = 1
	}
	ids := make([][2]string, len(j.Targets))
	for i, target := range j.Targets {
		ids[i] = [2]string{target.ID, target.Serial}
	}
	raw, _ := json.Marshal([]any{j.ID, j.Digest, j.PilotKey, ids, e})
	return setupKey("playback-review:" + string(raw))
}

func checkPlaybackApproval(j *fleetJob, e *pilotEvidence, reviewID string) error {
	if j.PilotKey == "" || j.PilotApp != "" {
		return nil
	}
	if e == nil || e.Job != j.ID || reviewID == "" || e.ReviewID != reviewID {
		return errors.New("Playback evidence changed or is unavailable. Refresh Fleet history and review the reference TV again")
	}
	return nil
}
