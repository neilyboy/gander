package main

import "testing"

func TestSiloPickerRecognition(t *testing.T) {
	title := uiNode{Package: siloPackage, Text: "Who's watching?"}
	manage := uiNode{Package: siloPackage, Text: "Manage"}
	if siloScreen([]uiNode{title, manage}) != "picker" {
		t.Fatal("missed profile picker")
	}
	if siloScreen([]uiNode{title}) != "unknown" {
		t.Fatal("partial screen")
	}
	if siloScreen([]uiNode{title, manage, {Package: siloPackage, Text: "Sign in"}}) != "pending" {
		t.Fatal("login screen")
	}
	manage.Package = "other"
	if siloScreen([]uiNode{title, manage}) == "picker" {
		t.Fatal("foreign controls")
	}
	log := func(string, ...any) {}
	if keepSilo("https://example.test/", "https://example.test", log) != nil {
		t.Fatal("unchanged server")
	}
	if keepSilo("https://example.test", "https://other.test", log) == nil || keepSilo("", "https://other.test", log) == nil {
		t.Fatal("unknown or different server")
	}
}

func TestSiloPhoneOnly(t *testing.T) {
	s := setupSilo{URL: "https://media.example.test"}
	if err := s.valid(); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []setupSilo{{URL: s.URL, Password: "dummy"}, {URL: s.URL, Username: "example"}, {URL: "https://user@media.example.test"}, {URL: "http://media.example.test"}, {URL: "https://media.example.test/?token=x"}} {
		if bad.valid() == nil {
			t.Fatal("unexpected Silo credential input accepted")
		}
	}
}
