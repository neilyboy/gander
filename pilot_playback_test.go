package main

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestApprovalCommitUsesLatestSavedHistory(t *testing.T) {
	old := dataDir
	dataDir = t.TempDir()
	defer func() { dataDir = old }()
	digest := strings.Repeat("a", 64)
	j := fleetJob{ID: "candidate", Digest: digest, PilotKey: "base", Status: "review", Canary: true,
		Targets: []jobTarget{{ID: "first", Serial: "fixture-a", State: "done"}, {ID: "second", Serial: "fixture-b"}}}
	if err := editLedger(func(p *planState) error {
		p.Golden = &goldenSpec{Key: "base", Reference: "first", Version: 1}
		p.Builds[digest] = stagedBuild{Digest: digest, Version: 2, Package: "tv.vanilla.live"}
		p.Jobs = []fleetJob{j}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	p, err := readLedger()
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().Unix()
	h := &playbackHistory{Enabled: true}
	zero := 0
	r := playbackReport{State: "Video advancing", Errors: &zero, Parser: &zero, trial: evidenceKey(&j)}
	h.record(now-60, r)
	book := playbackBook{setupKey("fixture-a"): h}
	if err := savePlaybackBook(book); err != nil {
		t.Fatal(err)
	}
	first := reviewEvidence(p)
	if first == nil {
		t.Fatal("missing first snapshot")
	}
	r.marks = []retryMark{{"retry_limit", now * 1000}}
	h.record(now, r)
	if err := savePlaybackBook(book); err != nil {
		t.Fatal(err)
	}
	commit := func(id string) error {
		return editPlan(true, func(plan *planState) error {
			if historyMu.TryLock() {
				historyMu.Unlock()
				t.Fatal("approval did not hold the playback history lock")
			}
			if e := checkPlaybackApproval(&plan.Jobs[0], reviewEvidenceLocked(*plan), id); e != nil {
				return e
			}
			plan.Jobs[0].Status = "queued"
			return nil
		})
	}
	if commit(first.ReviewID) == nil {
		t.Fatal("old approval accepted after retry limit")
	}
	p, err = readLedger()
	if err != nil || p.Jobs[0].Status != "review" {
		t.Fatal("stale approval changed ledger")
	}
	fresh := reviewEvidence(p)
	if fresh == nil || fresh.Totals.Limits != 1 || commit(fresh.ReviewID) != nil {
		t.Fatal("fresh review failed")
	}
	p, err = readLedger()
	if err != nil || p.Jobs[0].Status != "queued" {
		t.Fatal("fresh approval not saved")
	}
}

func TestPlaybackApprovalTracksRiskNotNormalProgress(t *testing.T) {
	j := &fleetJob{ID: "pilot", PilotKey: "base", Digest: "apk", Targets: []jobTarget{{ID: "first"}, {ID: "next"}}}
	e := pilotEvidence{Monitoring: true, Job: j.ID, Version: 7, Totals: pilotHour{Moving: 2, FirstMoving: 10, LastMoving: 70}}
	id := playbackReviewID(j, e)
	e.ReviewID = id
	e.CleanRun, e.LastSample, e.Totals.Moving, e.Totals.LastMoving = 3, 130, 3, 130
	if playbackReviewID(j, e) != id || checkPlaybackApproval(j, &e, id) != nil {
		t.Fatal("normal playback invalidated approval")
	}
	for _, change := range []func(*pilotEvidence){
		func(v *pilotEvidence) { v.Totals.Reconnects++ },
		func(v *pilotEvidence) { v.Totals.Limits++ },
		func(v *pilotEvidence) { v.Totals.Still++ },
		func(v *pilotEvidence) { v.Totals.RelayGaps++ },
		func(v *pilotEvidence) { v.Totals.ErrorSamples++ },
		func(v *pilotEvidence) { v.ParserSeenAt = 100 },
		func(v *pilotEvidence) { v.Monitoring = false },
		func(v *pilotEvidence) { v.Totals = pilotHour{} },
	} {
		updated := e
		change(&updated)
		updated.ReviewID = playbackReviewID(j, updated)
		if checkPlaybackApproval(j, &updated, id) == nil {
			t.Fatal("stale approval accepted")
		}
	}
	j.Targets[1].Serial = "replacement"
	if playbackReviewID(j, e) == id {
		t.Fatal("replacement TV reused review")
	}
	j.Targets[1].Serial = ""
	j.Targets[1].ID = "other"
	if playbackReviewID(j, e) == id || checkPlaybackApproval(j, nil, id) == nil || checkPlaybackApproval(j, &e, "") == nil {
		t.Fatal("missing evidence or changed rollout accepted")
	}
	j.PilotApp = "gander-launcher"
	if checkPlaybackApproval(j, nil, "") != nil {
		t.Fatal("launcher pilots must retain their own checks")
	}
}

func TestPilotParserObservationIsScopedAndRedacted(t *testing.T) {
	const now = int64(1800000000)
	j := &fleetJob{ID: "pilot", Digest: "sample"}
	h := &playbackHistory{Enabled: true}
	one, zero := 1, 0
	r := playbackReport{State: "Video advancing", trial: evidenceKey(j), Reader: "AAC audio", Parser: &one}
	h.record(now, r)
	r.Parser = &zero
	h.record(now+600, r)
	e := collectEvidence(j, 1, h, now+600)
	if e.Reader != "AAC audio" || e.ParserSeenAt != now || e.Totals.ErrorWindows != 0 {
		t.Fatal("clean sample changed parser observation or invented an error time")
	}
	r.Parser, r.Reader = &one, "untrusted-trace"
	h.record(now+3600, r)
	e = collectEvidence(j, 1, h, now+3600)
	raw, err := json.Marshal(h)
	if err != nil || strings.Contains(string(raw), r.Reader) || e.Reader != "" || e.ParserSeenAt != now+3600 {
		t.Fatal("unrecognized trace retained or associated with previous reader")
	}
	h.Pilot.Hours[1].ReaderCode = 999
	if collectEvidence(j, 1, h, now+3600).Reader != "" {
		t.Fatal("invalid reader code")
	}
	if collectEvidence(j, 1, h, now+3600+7*86400).ParserSeenAt != 0 ||
		collectEvidence(&fleetJob{ID: "new"}, 1, h, now+3600).ParserSeenAt != 0 {
		t.Fatal("parser evidence escaped retention or pilot scope")
	}
}

func TestPilotErrorWindowsAndCleanRun(t *testing.T) {
	const now = int64(1800000000)
	h := &playbackHistory{Enabled: true}
	j := &fleetJob{ID: "new", Digest: "sample"}
	zero := 0
	r := playbackReport{State: "Video advancing", trial: evidenceKey(j), Errors: &zero, Parser: &zero}
	for i, age := range []int{4, 65, 124, 6} {
		r.EventAge = &age
		h.record(now+int64(i)*60, r)
	}
	e := collectEvidence(j, 1, h, now+180)
	if e.Totals.ErrorWindows != 2 || e.Totals.CheckedErrors != 4 || e.CleanRun != 0 {
		t.Fatal(e)
	}
	r.EventAge = nil
	h.record(now+240, r)
	h.record(now+300, r)
	if collectEvidence(j, 1, h, now+300).CleanRun != 2 || collectEvidence(j, 1, h, now+400).CleanRun != 0 {
		t.Fatal("stale or missing clean sample")
	}
	r.marks = []retryMark{{"retry_started", (now + 360) * 1000}, {"retry_ready", (now + 361) * 1000}}
	h.record(now+362, r)
	e = collectEvidence(j, 1, h, now+362)
	if e.CleanRun != 0 || e.Totals.Ready != 1 {
		t.Fatal(e)
	}
	h.record(now+422, r)
	h.record(now+450, playbackReport{State: "Idle"})
	if collectEvidence(j, 1, h, now+450).CleanRun != 0 {
		t.Fatal("idle counted")
	}
}

func TestPilotSamplesRequireReferenceAndArtifact(t *testing.T) {
	old := dataDir
	dataDir = t.TempDir()
	defer func() { dataDir = old }()
	hash := strings.Repeat("f", 64)
	b := BoxRecord{ID: "reference", Serial: "original"}
	err := editLedger(func(p *planState) error {
		p.Golden = &goldenSpec{Key: "base", Reference: b.ID, Version: 1}
		p.Builds[hash] = stagedBuild{Package: "tv.vanilla.live", Digest: hash, Version: 2}
		p.Jobs = []fleetJob{{ID: "trial", PilotKey: "base", Digest: hash, Status: "review", Canary: true, Targets: []jobTarget{{ID: b.ID, Serial: b.Serial, State: "done"}, {ID: "other", State: "waiting"}}}}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if verifiedTrial(b, func() string { return "different" }) != "" {
		t.Fatal("wrong artifact")
	}
	if verifiedTrial(b, func() string { return hash }) == "" {
		t.Fatal("missing verified reference")
	}
	b.Serial = "replacement"
	if verifiedTrial(b, func() string { t.Fatal("read from different TV"); return hash }) != "" {
		t.Fatal("wrong serial")
	}
	p, _ := readLedger()
	if reviewPlayer(p) == nil {
		t.Fatal("expected pilot")
	}
	p.Jobs[0].PilotApp = "gander-launcher"
	if reviewPlayer(p) != nil {
		t.Fatal("launcher")
	}
	p.Jobs[0].PilotApp = ""
	p.Jobs[0].Status = "queued"
	if reviewPlayer(p) != nil {
		t.Fatal("premature evidence")
	}
}

func TestPilotSamplesSeparatePriorBuildAndRepeatedTrials(t *testing.T) {
	const now = int64(1800000000)
	h := &playbackHistory{Enabled: true}
	j := &fleetJob{ID: "one", Digest: "sample"}
	moving := playbackReport{State: "Video advancing"}
	h.record(now, moving)
	if collectEvidence(j, 2, h, now).Totals.Moving != 0 {
		t.Fatal("counted earlier build")
	}
	moving.trial = evidenceKey(j)
	moving.marks = []retryMark{{"retry_started", now * 1000}}
	h.record(now+60, moving)
	h.record(now+120, moving)
	h.record(now+180, playbackReport{State: "Idle"})
	h.record(now+240, playbackReport{State: "No frame advance sampled", trial: moving.trial})
	raw, _ := json.Marshal(h)
	var saved playbackHistory
	if err := json.Unmarshal(raw, &saved); err != nil {
		t.Fatal(err)
	}
	got := collectEvidence(j, 2, &saved, now+240).Totals
	if got.Moving != 2 || got.Still != 1 || got.Reconnects != 1 || got.FirstMoving != now+60 || got.LastMoving != now+120 {
		t.Fatal(got)
	}
	j.ID = "another"
	if collectEvidence(j, 2, &saved, now+240).Totals.Moving != 0 {
		t.Fatal("same artifact, different pilot")
	}
	saved.trim(now + 8*86400)
	if saved.Pilot != nil {
		t.Fatal("expired samples retained")
	}
}
