package main

import (
	"encoding/json"
	"strings"
	"testing"
)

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
