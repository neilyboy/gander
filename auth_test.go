package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestMalformedAuthFileDoesNotReopenSetup(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "auth.json"), []byte("not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	a := newAuth(dir)
	if !a.hasPassword() {
		t.Fatal("malformed credentials reopened setup")
	}
	if err := a.setInitialPassword("long-enough"); !errors.Is(err, errPasswordExists) {
		t.Fatalf("setup overwrite error = %v", err)
	}
}

func TestInitialPasswordCannotBeReplaced(t *testing.T) {
	a := newAuth(t.TempDir())
	if err := a.setInitialPassword("long-enough"); err != nil {
		t.Fatal(err)
	}
	if err := a.setInitialPassword("another-password"); !errors.Is(err, errPasswordExists) {
		t.Fatalf("second setup error = %v", err)
	}
}

func TestPasswordChangeRotatesSessionSecret(t *testing.T) {
	dir := t.TempDir()
	a := newAuth(dir)
	if err := a.setInitialPassword("old-password"); err != nil {
		t.Fatal(err)
	}
	before := a.sign("9999999999")
	if err := a.setPassword("new-password"); err != nil {
		t.Fatal(err)
	}
	if a.check("old-password") || !a.check("new-password") {
		t.Fatal("password verification did not rotate")
	}
	if after := a.sign("9999999999"); after == before {
		t.Fatal("session secret did not rotate")
	}
	reloaded := newAuth(dir)
	if !reloaded.check("new-password") {
		t.Fatal("reloaded auth does not accept new password")
	}
}
