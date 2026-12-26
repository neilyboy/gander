package main

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// Disposable, empty CI stack only. Never run a provisioning test by default.
func TestIsolatedSuite(t *testing.T) {
	if os.Getenv("GITHUB_ACTIONS") != "true" || os.Getenv("HOME_TV_EMPTY_RUNNER") != "yes" {
		t.Skip("requires a dedicated empty Ubuntu runner")
	}
	old := dataDir
	dataDir = t.TempDir()
	defer func() { dataDir = old }()
	raw, err := os.ReadFile("/opt/home-tv/access.json")
	if err != nil {
		t.Fatal("missing runner configuration")
	}
	var v struct{ LAN string }
	if json.Unmarshal(raw, &v) != nil || initHomeTV(strings.NewReader(string(raw))) != nil {
		t.Fatal("runner initialization")
	}
	s := loadState()
	c, err := newChanmeshClient(s.ChanMesh)
	if err != nil {
		t.Fatal("no client")
	}
	var snapshot struct{ Providers, Devices json.RawMessage }
	if c.doJSON("GET", "/api/state", nil, &snapshot) != nil {
		t.Fatal("cannot read empty relay")
	}
	for _, list := range []json.RawMessage{snapshot.Providers, snapshot.Devices} {
		switch string(list) {
		case "[]", "null", "{}":
		default:
			t.Fatal("not an empty relay")
		}
	}
	w, err := newWGEasy(s.VPN)
	if err != nil {
		t.Fatal("no VPN manager")
	}
	peers, err := w.peers()
	if err != nil || len(peers) != 0 {
		t.Fatal("requires empty VPN")
	}
	peer, err := w.create("Disposable test")
	if err != nil {
		t.Fatal("peer creation failed")
	}
	defer func() {
		if w.remove(peer.ID) != nil {
			t.Error("peer revocation failed")
		}
		if after, e := w.peers(); e != nil || len(after) != 0 {
			t.Error("peer still present")
		}
	}()
	profile, err := w.config(peer.ID)
	if err != nil {
		t.Fatal("no tunnel")
	}
	routes, err := homeRoutes(v.LAN)
	if err != nil {
		t.Fatal("invalid routes")
	}
	split, err := splitTunnel(profile, routes)
	if err != nil || !strings.Contains(split, "AllowedIPs = "+v.LAN+"/32") || strings.Contains(split, "0.0.0.0/0") {
		t.Fatal("home routing mismatch")
	}
	first, err := ensureChanmeshCredential(BoxRecord{Name: "First"}, func(string, ...any) {})
	if err != nil || first.Username != "household" || first.Password == "" {
		t.Fatal("device creation or player login failed")
	}
	next, err := ensureChanmeshCredential(BoxRecord{Name: "Second"}, func(string, ...any) {})
	if err != nil || first != next {
		t.Fatal("second room did not reuse the login")
	}
}
