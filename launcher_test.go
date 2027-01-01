package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHomePilotSelection(t *testing.T) {
	t.Setenv("GANDER_HOME_PILOT", "  Demo TV  ")
	if launcherPilotName() != "Demo TV" {
		t.Fatal("pilot name override ignored")
	}
	t.Setenv("GANDER_HOME_PILOT", " ")
	if launcherPilotName() != "Travel" {
		t.Fatal("missing compatibility default")
	}
}
func TestLauncherPlan(t *testing.T) {
	old := dataDir
	dataDir = t.TempDir()
	defer func() { dataDir = old }()
	l := launcherLook{Theme: defaultSlate(), Tiles: []string{"tumbletv"}}
	rooms := []launcherRoom{{Key: "home", Revision: 1, Look: l}, {Key: "pilot", Revision: 2, Pilot: true, Look: l}}
	q := launcherRequest{Look: l, Targets: []launcherTarget{{"home", 1}}}
	p, e := launcherPlan(rooms, q)
	if e != nil || len(p) != 2 || !p[0].Pilot {
		t.Fatal("must recheck pilot first")
	}
	q.Look.Theme.Clock = "right"
	if _, e = launcherPlan(rooms, q); e == nil {
		t.Fatal("new layout bypassed pilot")
	}
	if e = launcherRecordPilot("pilot", q.Look); e != nil {
		t.Fatal(e)
	}
	q.VerifyOnly = true
	if _, e = launcherPlan(rooms, q); e == nil {
		t.Fatal("verification permitted an import")
	}
	q.VerifyOnly = false
	if single, err := launcherPlan(rooms, q); err != nil || len(single) != 1 || single[0].Key != "home" {
		t.Fatal("approved room override")
	}
	if launcherProven("other", q.Look) {
		t.Fatal("different pilot identity")
	}
	q.Targets = append(q.Targets, launcherTarget{"pilot", 2})
	p, e = launcherPlan(rooms, q)
	if e != nil || len(p) != 2 || p[1].Key != "home" {
		t.Fatal("bad rollout order")
	}
	for _, v := range []launcherTarget{{"other", 1}, {"home", 2}, {"pilot", 2}} {
		q.Targets[0] = v
		if _, e = launcherPlan(rooms, q); e == nil {
			t.Fatal("accepted stale, unknown or duplicate room")
		}
	}
	if _, e = launcherPlan(rooms[:1], q); e == nil {
		t.Fatal("missing pilot")
	}
}
func TestLauncherIsolation(t *testing.T) {
	m := http.NewServeMux()
	registerLauncher(m)
	for _, raw := range []string{`{"look":{"vpn":{}}}`, `{"reboot":true}`, `{"cleanup":true}`, `{}{}`, `{"targets":[{"address":"other"}]}`} {
		w := httptest.NewRecorder()
		m.ServeHTTP(w, httptest.NewRequest("POST", "/api/launcher/apply", strings.NewReader(raw)))
		if w.Code != 400 || !strings.Contains(w.Body.String(), "invalid launcher request") {
			t.Fatal(raw)
		}
	}
	old := dataDir
	dataDir = t.TempDir()
	defer func() { dataDir = old }()
	l := launcherLook{Theme: defaultSlate(), Tiles: []string{"pkg:com.example.tv"}}
	if e := l.validate(); e != nil {
		t.Fatal(e)
	}
	if e := launcherHistory("room", l); e != nil {
		t.Fatal(e)
	}
	b, e := os.ReadFile(filepath.Join(launcherDir(), "room.json"))
	var saved launcherLook
	if e != nil || json.Unmarshal(b, &saved) != nil || saved.stamp() != l.stamp() {
		t.Fatal("previous layout")
	}
	l.Tiles = append(l.Tiles, l.Tiles[0])
	if l.validate() == nil {
		t.Fatal("duplicate app")
	}
}
