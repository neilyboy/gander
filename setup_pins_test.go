package main

import (
	"strings"
	"testing"
)

func TestWelcomeButtons(t *testing.T) {
	for _, title := range []string{"Allow notification access?", "Send anonymous crash and error reports?"} {
		n := []uiNode{{ID: "first_run_title", Text: title, Package: matchLauncher}}
		if firstRunDirection(firstRunTitle(n, matchLauncher)) != "DPAD_RIGHT" || firstRunTitle(n, "another") != "" {
			t.Fatal("unexpected permission choice")
		}
	}
	if firstRunDirection("make qlauncher your home screen") != "DPAD_LEFT" || firstRunDirection("another prompt") != "" {
		t.Fatal("unexpected first run choice")
	}
}

func TestSetupBuildSelection(t *testing.T) {
	h := strings.Repeat("b", 64)
	g := &goldenSpec{Key: "current", Launcher: h, Bundle: map[string]string{"gander-launcher": h}, Digest: strings.Repeat("c", 64), Version: 7}
	p := planState{Golden: g}
	r := setupRequest{Address: "test", Baseline: g.Key, Theme: &slateTheme{}}
	builds, e := setupPins(p, r)
	if e != nil || len(builds) != 1 || builds[0].path != bundlePath(h) {
		t.Fatal("home only")
	}
	r.Tiles = []string{"tumbletv"}
	builds, e = setupPins(p, r)
	if e != nil || len(builds) != 2 || builds[1].path != libraryPath(g.Digest) || builds[1].Version != 7 {
		t.Fatal("player tile")
	}
	r.Tiles = append(r.Tiles, "silo", "electriceel")
	if _, e = setupPins(p, r); e == nil {
		t.Fatal("missing optional pins")
	}
	g.Bundle["silo"] = strings.Repeat("d", 64)
	g.Bundle["electriceel"] = strings.Repeat("e", 64)
	if builds, e = setupPins(p, r); e != nil || len(builds) != 4 || builds[2].Package != siloPackage || builds[3].Package != portableApps["electriceel"] {
		t.Fatal("approved optional builds")
	}
	r.Tiles, r.Extras = r.Tiles[:1], r.Tiles[1:]
	if builds, e = setupPins(p, r); e != nil || len(builds) != 4 || builds[2].Package != siloPackage {
		t.Fatal("install-only pins")
	}
	r.Extras = nil
	g.Bundle["gander-launcher"] = g.Digest
	if _, e = setupPins(p, r); e == nil {
		t.Fatal("inconsistent launcher")
	}
	r.Theme = nil
	r.Tiles = nil
	r.ChanMesh = &setupLiveTV{}
	if builds, e = setupPins(p, r); e != nil || len(builds) != 1 || builds[0].Package != "tv.vanilla.live" {
		t.Fatal("player only")
	}
	r.ChanMesh.Preview = true
	if r.check() == nil {
		t.Fatal("preview and pins")
	}
	r.Baseline = "old"
	if _, e = setupPins(p, r); e == nil {
		t.Fatal("stale")
	}
	r.Baseline = g.Key
	p.Jobs = []fleetJob{{PilotKey: g.Key, Status: "review"}}
	if _, e = setupPins(p, r); e == nil {
		t.Fatal("pilot pending")
	}
}

func TestFallbackSelection(t *testing.T) {
	service := matchLauncher + "/.system.QLAccessibilityService"
	for _, pkg := range stockHomes {
		line := "package:" + pkg
		if disabledFallback(line, line, service) != pkg {
			t.Fatal("disabled system Home")
		}
		for _, bad := range [][3]string{{line, "", service}, {"", line, service}, {line, line, ""}, {line + "x", line, service}, {"package:other", "package:other", service}} {
			if disabledFallback(bad[0], bad[1], bad[2]) != "" {
				t.Fatal("unverified fallback")
			}
		}
	}
}
