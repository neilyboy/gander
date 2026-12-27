package main

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestLegacyConflict(t *testing.T) {
	services := legacyHome + "/" + legacyHome + ".HomeButtonService:" + matchLauncher + "/.system.QLAccessibilityService"
	homes := legacyHome + "/.MainActivity\n" + matchLauncher + "/.MainActivity"
	full := homes + "\ncom.google.android.tvlauncher/.Home"
	if !legacyConflict(full, services) || legacyConflict(homes, services) || legacyConflict(full, strings.Replace(services, "HomeButtonService", "Other", 1)) || legacyConflict("other."+full, services) || legacyConflict(full, "") {
		t.Fatal("incorrect legacy Home scope")
	}
}

func TestSlateControl(t *testing.T) {
	nodes := []uiNode{
		{Package: matchLauncher, Text: "Import", Bounds: "[0,10][100,60]"},
		{Package: matchLauncher, Text: "Import", Bounds: "[140,10][180,60]"},
		{Package: matchLauncher, Clickable: true, Focusable: true, Bounds: "[120,0][200,100]"},
	}
	if v, f := slateControl(nodes, matchLauncher, "Import"); !v || f {
		t.Fatal("title mistaken for action")
	}
	nodes[2].Focused = true
	if _, f := slateControl(nodes, matchLauncher, "Import"); !f {
		t.Fatal("focused control missed")
	}
	nodes[2].Package = "other.app"
	if v, _ := slateControl(nodes, matchLauncher, "Import"); v {
		t.Fatal("foreign control")
	}
}

func TestMatchWindowAndPackages(t *testing.T) {
	h := strings.Repeat("b", 64)
	g := goldenSpec{Launcher: h, Tiles: []string{"tumbletv", "silo"}, Bundle: map[string]string{"gander-launcher": h}}
	if validBundle(g) {
		t.Fatal("missing optional install")
	}
	g.Bundle["silo"] = h
	if !validBundle(g) {
		t.Fatal("missing valid bundle")
	}
	g.Bundle["other"] = h
	if validBundle(g) {
		t.Fatal("unapproved package")
	}
	now := time.Now()
	j := fleetJob{MatchHome: true, Interrupt: true, Start: now}
	if !interruptionAllowed(j, jobTarget{Attempts: 1}, now) || interruptionAllowed(j, jobTarget{Attempts: 2}, now) || interruptionAllowed(j, jobTarget{Attempts: 1}, now.Add(30*time.Minute)) {
		t.Fatal("maintenance scope")
	}
}

func TestGoldenSnapshot(t *testing.T) {
	p, s, _ := samplePlan(t)
	digest := strings.Repeat("a", 64)
	p.Builds[digest] = stagedBuild{Digest: digest, Version: 7, Package: "tv.vanilla.live"}
	p.Golden = &goldenSpec{Key: "v1", Reference: "pilot", Digest: digest, Version: 7, Launcher: strings.Repeat("b", 64), Theme: defaultSlate(), Tiles: []string{"tumbletv"}}
	s.ChanMesh.SharedDeviceName = "test-room"
	s.DeviceCredentials = map[string]DeviceCredential{"test-room": {Password: "fixture-only"}}
	r := goldenRequest{Revision: s.UpdatedAt, Key: "v1", Boxes: []string{"two", "one"}, HomeRows: []string{"one"}}
	now := time.Now()
	j, err := goldenPlan(&p, r, s, now)
	if err != nil {
		t.Fatal(err)
	}
	if !j.Canary || !j.Guard || !j.Independent || j.Targets[0].ID != "two" || j.Targets[0].HomeRow || !j.Targets[1].HomeRow {
		t.Fatal("scope changed")
	}
	raw, _ := json.Marshal(j.Golden)
	if strings.Contains(string(raw), "fixture-only") || strings.Contains(string(raw), "test-room") {
		t.Fatal("login escaped into baseline")
	}
	for _, bad := range []goldenRequest{{Key: "v1", Revision: 42, Boxes: []string{"one"}, HomeRows: []string{"two"}}, {Key: "v2", Boxes: r.Boxes, Revision: 42}, {Key: "v1", Boxes: r.Boxes, Revision: 43}, {Key: "v1", Boxes: []string{"one", "one"}, Revision: 42}} {
		if _, e := goldenPlan(&p, bad, s, now); e == nil {
			t.Fatal("accepted invalid plan")
		}
	}
	p.Golden = &goldenSpec{Key: "new"}
	p.Jobs = []fleetJob{j}
	if p.Jobs[0].Golden.Key != "v1" {
		t.Fatal("job followed moving reference")
	}
	complete(&p.Jobs[0], 0, "done", "ok", now)
	if p.Jobs[0].Status != "review" {
		t.Fatal("missing pilot approval")
	}
	p.Jobs[0].Status = "running"
	p.Jobs[0].Targets[1].State = "running"
	if e := recoverPlans(&p); e != nil || p.Jobs[0].Status != "interrupted" {
		t.Fatal("unsafe automatic retry after interrupted import")
	}
}
