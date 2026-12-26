package main

import (
	"errors"
	"testing"
)

func TestSiloLifecycle(t *testing.T) {
	old := dataDir
	dataDir = t.TempDir()
	defer func() { dataDir = old }()
	const serial = "fixture-1"
	req := setupSilo{URL: "https://media.example.test", Username: "guest", Password: "example %s !"}
	accepted := func(s siloLogin) error {
		if s.Password != req.Password || s.Username != req.Username || s.URL != req.URL {
			t.Fatal("wrong fields")
		}
		return nil
	}
	if err := applySilo(serial, req, accepted); err != nil {
		t.Fatal(err)
	}
	saved := readSetups()[setupKey(serial)]
	if saved.SiloPass == req.Password || decryptSecret(saved.SiloPass) != req.Password {
		t.Fatal("not encrypted")
	}
	blank := req
	blank.Password = ""
	if err := applySilo(serial, blank, accepted); err != nil {
		t.Fatal(err)
	}
	if _, err := resolveSilo("fixture-2", blank); err == nil {
		t.Fatal("cross-box reuse")
	}
	changed := blank
	changed.Username = "different"
	if _, err := resolveSilo(serial, changed); err == nil {
		t.Fatal("cross-user reuse")
	}
	changed = blank
	changed.URL = "https://other.example.test"
	if _, err := resolveSilo(serial, changed); err == nil {
		t.Fatal("cross-server reuse")
	}
	changed.Password = "replacement"
	if err := applySilo(serial, changed, func(s siloLogin) error { return errors.New("rejected") }); err == nil {
		t.Fatal("expected failure")
	}
	if got, err := resolveSilo(serial, blank); err != nil || got.Password != req.Password {
		t.Fatal("failed attempt replaced good login")
	}
	req.Password = "new value"
	if err := applySilo(serial, req, accepted); err != nil {
		t.Fatal(err)
	}
	if got, err := resolveSilo(serial, blank); err != nil || got.Password != req.Password {
		t.Fatal("edit did not persist")
	}
	req = changed
	if err := applySilo(serial, req, accepted); err != nil {
		t.Fatal(err)
	}
	if _, err := resolveSilo(serial, blank); err == nil {
		t.Fatal("previous server reused")
	}
}

func TestSiloConfirmation(t *testing.T) {
	if siloSuccess(nil) || siloSuccess([]uiNode{{Package: "other", Text: "Home"}}) || siloSuccess([]uiNode{{Package: siloPackage, Text: "Signing in…"}}) {
		t.Fatal("false confirmation")
	}
	if !siloSuccess([]uiNode{{Package: siloPackage, Text: "Who's watching?"}}) {
		t.Fatal("profile picker not detected")
	}
	for _, addr := range []string{"http://media.example.test", "https://user@media.example.test", "https://media.example.test/?token=x"} {
		if (siloLogin{addr, "guest", "example"}).valid() == nil {
			t.Fatal("unsafe address")
		}
	}
}
