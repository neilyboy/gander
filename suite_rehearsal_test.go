package main

import (
	"encoding/json"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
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
	if os.Getenv("HOME_TV_LOCAL_TUNNEL") == "yes" {
		testLocalTunnel(t, split, v.LAN, peer.Address)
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

// Create the interface in the runner's network and move it to a namespace
// without a physical adapter. Only its UDP socket stays on the host.
func testLocalTunnel(t *testing.T, profile, lan, client string) {
	t.Helper()
	if net.ParseIP(client).To4() == nil || !strings.Contains(profile, "Endpoint = "+lan+":51820") {
		t.Fatal("expected a local-only tunnel")
	}
	dir := t.TempDir()
	conf := filepath.Join(dir, "tv.conf")
	if os.WriteFile(conf, []byte(profile), 0600) != nil {
		t.Fatal("profile staging failed")
	}
	raw, err := exec.Command("wg-quick", "strip", conf).Output()
	if err != nil || os.WriteFile(conf, raw, 0600) != nil {
		t.Fatal("profile conversion failed")
	}
	run := func(args ...string) {
		t.Helper()
		if exec.Command("ip", args...).Run() != nil {
			t.Fatalf("local WireGuard check failed: %s", args[0])
		}
	}
	ns := "tv" + randHex(4)
	run("netns", "add", ns)
	defer exec.Command("ip", "netns", "del", ns).Run()
	run("link", "add", ns, "type", "wireguard")
	defer exec.Command("ip", "link", "del", ns).Run()
	run("link", "set", ns, "netns", ns)
	run("netns", "exec", ns, "wg", "setconf", ns, conf)
	run("-n", ns, "address", "add", client+"/32", "dev", ns)
	run("-n", ns, "link", "set", ns, "up")
	run("-n", ns, "route", "add", lan+"/32", "dev", ns)
	for i := 0; i < 4; i++ {
		body, e := exec.Command("ip", "netns", "exec", ns, "curl", "--noproxy", "*", "-fsS", "--max-time", "4", "http://"+lan+":9393/healthz").Output()
		if e == nil && strings.Contains(string(body), "\"ok\"") {
			t.Log("ChanMesh reached over a local-only WireGuard interface")
			return
		}
		time.Sleep(time.Second)
	}
	t.Fatal("no ChanMesh health reply through the test tunnel")
}
