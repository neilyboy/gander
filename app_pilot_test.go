package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAppSignerEvidence(t *testing.T) {
	cert := strings.Repeat("b", 64)
	good := "Signer #1 certificate SHA-256 digest: " + cert + "\n"
	if singleSigner(good) != cert || singleSigner(good+good) != "" || singleSigner("bad") != "" || singleSigner(strings.Replace(good, "#1", "#2", 1)) != "" {
		t.Fatal("single signer required")
	}
	old := stagedBuild{Package: "example.app", Version: 4, Digest: "old"}
	candidate := stagedBuild{Package: "example.app", Version: 5, Digest: "new"}
	if compareSigners(old, candidate, cert, cert) != "Newer version · same signer" {
		t.Fatal("valid candidate")
	}
	for _, bad := range []string{"", strings.Repeat("a", 64)} {
		if compareSigners(old, candidate, cert, bad) == "Newer version · same signer" {
			t.Fatal("bad signer accepted")
		}
	}
	candidate.Version = 4
	if compareSigners(old, candidate, cert, cert) != "Not a newer version" {
		t.Fatal("same version accepted")
	}
	candidate.Package = "another.app"
	if compareSigners(old, candidate, cert, cert) != "Package mismatch" {
		t.Fatal("package mismatch accepted")
	}
	if eligibleApp("gander-launcher") || eligibleApp("custom") {
		t.Fatal("unsafe app eligibility")
	}
}
func TestAppPromotionKeepsPlayer(t *testing.T) {
	old := dataDir
	dataDir = t.TempDir()
	defer func() { dataDir = old }()
	file := filepath.Join(dataDir, "fake")
	if err := os.WriteFile(file, []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	hash := fileSHA256(file)
	if err := os.MkdirAll(filepath.Dir(bundlePath(hash)), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(file, bundlePath(hash)); err != nil {
		t.Fatal(err)
	}
	p := planState{Golden: &goldenSpec{Key: "one", Reference: "first", Digest: "keep", Bundle: map[string]string{"silo": "old"}}, Builds: map[string]stagedBuild{hash: {Digest: hash, Package: siloPackage}}}
	j := fleetJob{PilotKey: "stale", PilotApp: "silo", Digest: hash, Status: "done", Targets: []jobTarget{{ID: "first", State: "done"}, {ID: "second", State: "done"}}}
	promotePlayer(&p, j)
	if p.Golden.Bundle["silo"] != "old" {
		t.Fatal("stale baseline")
	}
	j.PilotKey = "one"
	j.Targets[1].State = "failed"
	promotePlayer(&p, j)
	if p.Golden.Bundle["silo"] != "old" {
		t.Fatal("partial rollout")
	}
	j.Targets[1].State = "done"
	promotePlayer(&p, j)
	if p.Golden.Bundle["silo"] != hash || p.Golden.Digest != "keep" || p.Golden.Key == "one" {
		t.Fatal("incorrect promotion")
	}
}
