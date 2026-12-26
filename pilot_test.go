package main

import (
	"strings"
	"testing"
	"time"
)

func TestRetryPilot(t *testing.T) {
	now := time.Now()
	j := fleetJob{ID: "job", PilotKey: "baseline", Status: "queued", Canary: true, Independent: true, Guard: true, Targets: []jobTarget{{ID: "first", State: "done"}, {ID: "other", Attempts: 1, State: "waiting", Next: now.Add(time.Hour)}}}
	if retryPilot(&j, j.ID, "other", now) == nil {
		t.Fatal("approval bypass")
	}
	j.Canary = false
	j.Status = "review"
	if retryPilot(&j, j.ID, "other", now) == nil {
		t.Fatal("review bypass")
	}
	j.Status = "queued"
	if retryPilot(&j, j.ID, "other", now) != nil || !j.Targets[1].Next.Equal(now) || j.Targets[1].Attempts != 1 {
		t.Fatal("retry scheduling")
	}
	if retryPilot(&j, j.ID, "other", now) == nil {
		t.Fatal("duplicate retry")
	}
}

func TestSharedPilotIdle(t *testing.T) {
	a := BoxRecord{Serial: "one"}
	b := BoxRecord{Serial: "two"}
	s := AppState{Boxes: []BoxRecord{a, b}, ChanMesh: ChanMeshSettings{SharedDeviceName: "common"}}
	if !sharedPlayerLogin(s, a) {
		t.Fatal("shared mapping missed")
	}
	s.Boxes[1].ChanMeshUser = "separate"
	if sharedPlayerLogin(s, a) {
		t.Fatal("separate mapping treated as shared")
	}
	ps := "system 100 system_server\n"
	if !sleepingWithoutPlayer("mWakefulness=Dreaming", ps) || !sleepingWithoutPlayer("mWakefulness=Asleep", ps) {
		t.Fatal("idle proof rejected")
	}
	if sleepingWithoutPlayer("mWakefulness=Awake", ps) || sleepingWithoutPlayer("mWakefulness=Dreaming", "") || sleepingWithoutPlayer("mWakefulness=Asleep", ps+"app 123 tv.vanilla.live:remote") {
		t.Fatal("unsafe idle detection")
	}
}

func TestCandidateOrigin(t *testing.T) {
	r := ghRelease{Tag: "v1.2.3-rc.1", Prerelease: true}
	a := ghAsset{Name: "TumbleTV-" + r.Tag + ".apk", Digest: "sha256:" + strings.Repeat("a", 64)}
	a.URL = "https://github.com/" + playerRepo + "/releases/download/" + r.Tag + "/" + a.Name
	r.Assets = []ghAsset{a}
	if _, err := candidateAsset(r); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []ghAsset{{Name: a.Name, URL: a.URL, Digest: ""}, {Name: a.Name, URL: a.URL + "?other", Digest: a.Digest}, {Name: "other.apk", URL: a.URL, Digest: a.Digest}} {
		r.Assets = []ghAsset{bad}
		if _, err := candidateAsset(r); err == nil {
			t.Fatal("accepted unexpected asset")
		}
	}
}
func TestPlayerPilotEvidence(t *testing.T) {
	v := baselineReport{Home: "Configured", Layout: "Matches", Apps: map[string]string{"gander-launcher": "Exact", "tumbletv": "Exact", "silo": "Same version · split"}}
	if !pilotMatches(v) {
		t.Fatal("compatible packaging rejected")
	}
	v.Apps["tumbletv"] = "Available"
	if pilotMatches(v) {
		t.Fatal("unverified player")
	}
	v.Apps["tumbletv"] = "Exact"
	v.Extras = []string{"factory"}
	if pilotMatches(v) {
		t.Fatal("factory drift")
	}
	v.Extras = nil
	v.Layout = "Unknown"
	if pilotMatches(v) {
		t.Fatal("unknown layout")
	}
}
func TestPilotPromotion(t *testing.T) {
	h := strings.Repeat("a", 64)
	p := planState{Golden: &goldenSpec{Key: "original", Reference: "first", Version: 10, Launcher: "keep"}, Builds: map[string]stagedBuild{h: {Digest: h, Package: "tv.vanilla.live", Version: 11}}}
	p.Jobs = []fleetJob{{Digest: h, Independent: true, PilotKey: "original", Canary: true, Status: "queued", Targets: []jobTarget{{ID: "first", State: "waiting"}, {ID: "second", State: "waiting"}}}}
	now := time.Now()
	j := activePilot(p)
	if j == nil {
		t.Fatal("pilot not tracked")
	}
	complete(j, 0, "done", "verified", now)
	promotePlayer(&p, *j)
	if _, _, err := claim(&p, now); err == nil || j.Status != "review" || p.Golden.Version != 10 {
		t.Fatal("review bypassed")
	}
	j.Canary = false
	j.Status = "queued"
	complete(j, 1, "done", "verified", now)
	promotePlayer(&p, *j)
	if p.Golden.Version != 11 || p.Golden.Key == "original" || p.Golden.Digest != h || p.Golden.Launcher != "keep" || activePilot(p) != nil {
		t.Fatal("promotion failed")
	}
}
