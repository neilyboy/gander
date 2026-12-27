package main

import "testing"

func TestLauncherSourceStatus(t *testing.T) {
	if launcherSourceStatus("v0.2.0-gander.1", "0.2.0") != "Same upstream version" || launcherSourceStatus("v0.2.0-gander.1", "v0.3.0") != "Upstream differs · check clock patch" || launcherSourceStatus("0.2.0", "0.2.0") != "Source comparison unavailable" {
		t.Fatal("unverified source comparison")
	}
}

func TestLauncherPilotRequiresSizeAndCompleteRow(t *testing.T) {
	nodes := []uiNode{
		{Package: matchLauncher, Bounds: "[0,0][1920,1080]"},
		{Package: matchLauncher, ID: "clock", Bounds: "[80,20][240,110]"},
		{Package: matchLauncher, ID: "card_app:example.app/.Main", Bounds: "[80,800][260,990]"},
	}
	check := func() homeEvidence { return measureHome(nodes, "left", []string{"example.app"}) }
	if !layoutPass(check(), "left", false) || layoutPass(check(), "left", true) {
		t.Fatal("legacy size not distinguished")
	}
	nodes = append(nodes, uiNode{Package: matchLauncher, ID: "status_bar_gander_24", Bounds: "[0,30][1920,140]"})
	if !layoutPass(check(), "left", true) || layoutPass(check(), "right", true) {
		t.Fatal("wrong clock evidence")
	}
	nodes[3].ID = "status_bar_gander_32"
	if layoutPass(check(), "left", true) {
		t.Fatal("wrong size accepted")
	}
	nodes[3].ID = "status_bar_gander_24"
	nodes[2].ID = "card_app:example.other/.Main"
	if layoutPass(check(), "left", true) {
		t.Fatal("wrong app accepted")
	}
}

func TestLiveHome(t *testing.T) {
	nodes := []uiNode{
		{Package: matchLauncher, Bounds: "[0,0][1920,1080]"},
		{Package: matchLauncher, ID: "clock", Bounds: "[70,20][240,110]"},
		{Package: matchLauncher, ID: "card_app:example.two/.Main", Bounds: "[300,800][480,990]"},
		{Package: matchLauncher, ID: "card_app:example.one/.Main", Bounds: "[80,800][260,990]"},
		{Package: "example.other", ID: "clock", Bounds: "[1600,20][1900,110]"},
	}
	expected := []string{"example.one", "example.two"}
	if v := measureHome(nodes, "left", expected); v.Clock != "Left · matches" || v.Row != "Matches" {
		t.Fatal(v)
	}
	if v := measureHome(nodes[:3], "right", expected); v.Clock != "Left · review" || v.Row != "Partially visible" {
		t.Fatal(v)
	}
	if v := measureHome(nodes, "left", []string{"example.two", "example.one"}); v.Row == "Matches" {
		t.Fatal("order ignored")
	}
	nodes[1].Bounds = "[1600,20][1900,110]"
	if v := measureHome(nodes, "right", expected); v.Clock != "Right · matches" {
		t.Fatal(v)
	}
	nodes[1].Password = true
	if v := measureHome(nodes, "right", expected); v.Clock != "Not visible" {
		t.Fatal("sensitive node used")
	}
	if v := measureHome(nodes[1:], "left", expected); v.Row == "Matches" {
		t.Fatal("missing display frame")
	}
}
