package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestAudioHold(t *testing.T) {
	for _, dump := range []string{"", "Permission Denial", "PlaybackActivityMonitor\nstate:started", "players dump time\nstate = STARTED"} {
		if audioHold(dump, nil) == "" {
			t.Fatal("missing audio hold")
		}
	}
	if audioHold("PlaybackActivityMonitor\nstate:paused\nstate:stopped", nil) != "" {
		t.Fatal("blocked idle player")
	}
}

func TestIndependentQueue(t *testing.T) {
	p, s, r := samplePlan(t)
	now := time.Now()
	r.Independent = true
	r.Canary = false
	r.Mode = "apk"
	r.Digest = strings.Repeat("a", 64)
	p.Builds[r.Digest] = stagedBuild{Package: "tv.vanilla.live", Version: 2, Digest: r.Digest}
	if _, err := planJob(&p, r, s, now); err == nil {
		t.Fatal("unguarded queue")
	}
	r.Guard = true
	if _, err := planJob(&p, r, s, now); err == nil {
		t.Fatal("unmanaged device")
	}
	s.DeviceCredentials = map[string]DeviceCredential{}
	for i, b := range s.Boxes {
		s.Boxes[i].ChanMeshUser = b.ID
		s.DeviceCredentials[b.ID] = DeviceCredential{Password: "fixture"}
	}
	j, err := planJob(&p, r, s, now)
	if err != nil {
		t.Fatal(err)
	}
	p.Jobs = []fleetJob{j}
	if _, err = planJob(&p, r, s, now); err == nil {
		t.Fatal("duplicate pending")
	}
	_, i, _ := claim(&p, now)
	if i != 0 {
		t.Fatal(i)
	}
	complete(&p.Jobs[0], 0, "waiting", "offline", now)
	_, i, _ = claim(&p, now)
	if i != 1 {
		t.Fatal("offline target blocked sibling")
	}
	complete(&p.Jobs[0], 1, "failed", "storage", now)
	_, i, _ = claim(&p, now.Add(365*24*time.Hour))
	if i != 0 {
		t.Fatal("failure or expiry blocked retry")
	}
	complete(&p.Jobs[0], 0, "done", "ok", now)
	if p.Jobs[0].Status != "failed" {
		t.Fatal("failure hidden")
	}
}
func TestRoomIsolation(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, _, _ := r.BasicAuth()
		if user != "idle" {
			t.Error("unrelated room queried")
		}
		writeJSON(w, map[string]any{"Protocol": 1, "Version": 1, "Watching": false, "Streams": 0, "Checks": map[string]any{}})
	}))
	defer srv.Close()
	s := AppState{ChanMesh: ChanMeshSettings{URL: srv.URL}, DeviceCredentials: map[string]DeviceCredential{}}
	for _, u := range []string{"idle", "busy"} {
		s.Boxes = append(s.Boxes, BoxRecord{ChanMeshUser: u})
		s.DeviceCredentials[u] = DeviceCredential{Username: u, Password: "example", Server: srv.URL}
	}
	if roomHold(s, s.Boxes[0]) != "" {
		t.Fatal("idle blocked")
	}
	delete(s.DeviceCredentials, "idle")
	if roomHold(s, s.Boxes[0]) == "" {
		t.Fatal("unknown allowed")
	}
}
func TestIndependentTVChecks(t *testing.T) {
	if freeMiB("/dev/x 2000000 100000 248252 95% /data/user/0") != 242 || freeMiB("/dev/x 2000000 100000 248252 95% /system") != -1 {
		t.Fatal("Android mount")
	}
	if freeMiB("filesystem ...\n/dev/x 1000000 10000 409600 12% /data") != 400 || freeMiB("bad") != -1 {
		t.Fatal("storage")
	}
	if !activeMedia.MatchString("PlaybackState {state=3,") || !activeMedia.MatchString("PlaybackState {state=PLAYING(3)") || activeMedia.MatchString("PlaybackState {state=2,") {
		t.Fatal("media")
	}
}
func TestCacheRequestOnce(t *testing.T) {
	old := dataDir
	dataDir = t.TempDir()
	defer func() { dataDir = old }()
	if err := editLedger(func(p *planState) error {
		p.Jobs = []fleetJob{{Independent: true, Status: "running", ID: "test", Targets: []jobTarget{{State: "running", Serial: "demo"}}}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if claimTrim("test", "other") || !claimTrim("test", "demo") || claimTrim("test", "demo") {
		t.Fatal("cache guard")
	}
}
func TestIndependentRecovery(t *testing.T) {
	p := planState{Jobs: []fleetJob{
		{Status: "running", Independent: true, Targets: []jobTarget{{State: "done"}, {State: "running"}}},
		{Status: "running", Targets: []jobTarget{{State: "running"}}},
	}}
	if err := recoverPlans(&p); err != nil {
		t.Fatal(err)
	}
	a, b := p.Jobs[0], p.Jobs[1]
	if a.Status != "queued" || a.Targets[0].State != "done" || a.Targets[1].State != "waiting" || a.Targets[1].Next.IsZero() {
		t.Fatal("unsafe resume")
	}
	if b.Status != "interrupted" || b.Targets[0].State != "unknown" {
		t.Fatal("regular job replay")
	}
}
