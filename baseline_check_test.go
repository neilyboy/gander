package main

import (
	"strings"
	"testing"
)

func TestBaselineBuildEvidence(t *testing.T) {
	h := strings.Repeat("a", 64)
	for _, c := range []struct {
		hash, id string
		split    bool
		code     int64
		want     string
	}{
		{h, "tumbletv", false, 8, "Exact"},
		{strings.Repeat("b", 64), "tumbletv", false, 8, "Build differs"},
		{"", "silo", true, 8, "Same version · split"},
		{"", "silo", false, 8, "Unverified"},
		{"", "silo", true, 7, "Unverified"},
		{"", "tumbletv", true, 8, "Unverified"},
		{h, "silo", false, 0, "Not enabled"},
	} {
		if got := checkBuild(h, c.hash, c.split, c.id, c.code, 8); got != c.want {
			t.Fatalf("%s: %s", c.id, got)
		}
	}
	if checkBuild("", "", false, "silo", 8, 0) != "Not pinned" {
		t.Fatal("empty digests matched")
	}
}

func TestBaselineRoutesAndLayout(t *testing.T) {
	if baselineHome(true, legacyHome+"/.HomeButtonService", true) != "Home conflict" || baselineHome(true, "", false) != "Unverified" || baselineHome(false, "", true) != "Check Home" {
		t.Fatal("route")
	}
	g := goldenSpec{Theme: defaultSlate(), Tiles: []string{"tumbletv", "silo"}}
	s := savedSetup{Theme: &g.Theme, Tiles: g.Tiles, VPN: &setupVPN{}}
	if savedLayout(s, g) != "Matches" {
		t.Fatal("VPN changed layout")
	}
	s.Tiles = []string{"silo", "tumbletv"}
	if savedLayout(s, g) != "Row differs" {
		t.Fatal("order ignored")
	}
}
