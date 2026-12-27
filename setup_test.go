package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

const sampleProfile = "[Interface]\nPrivateKey = aaaa\nAddress = 10.8.0.9/24\nDNS = 1.1.1.1\n\n[Peer]\nPublicKey = bbbb\nPresharedKey = cccc\nAllowedIPs = 0.0.0.0/0, ::/0\nPersistentKeepalive = 0\nEndpoint = vpn.example.test:51820\n"

func TestRestoredPeerRequiresNewHandshake(t *testing.T) {
	start := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	p := wgPeer{ID: "example", Enabled: true, LatestHandshakeAt: start.Add(-time.Hour).Format(time.RFC3339)}
	next := p
	check := func(want bool) {
		t.Helper()
		if freshTunnelHandshake(p, next, start, start.Add(time.Minute)) != want {
			t.Fatal("unexpected handshake decision")
		}
	}
	check(false)
	next.LatestHandshakeAt = start.Add(-time.Minute).Format(time.RFC3339)
	check(false)
	next.LatestHandshakeAt = start.Add(time.Hour).Format(time.RFC3339)
	check(false)
	next.LatestHandshakeAt = start.Add(time.Second).Format(time.RFC3339)
	check(true)
	p.LatestHandshakeAt = next.LatestHandshakeAt
	check(false)
	p.LatestHandshakeAt = ""
	check(true)
	next.Enabled = false
	check(false)
	next.Enabled = true
	next.ID = "other"
	check(false)
}

func TestSplitTunnelKeepsOnlyHomeRoutes(t *testing.T) {
	routes, err := homeRoutes("192.168.50.10", "192.168.50.10, 10.20.0.0/24")
	if err != nil || strings.Join(routes, " ") != "192.168.50.10/32 10.20.0.0/24" {
		t.Fatalf("routes %v %v", routes, err)
	}
	conf, err := splitTunnel(sampleProfile, routes)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(conf, "AllowedIPs = 192.168.50.10/32, 10.20.0.0/24\n") || strings.Contains(conf, "0.0.0.0/0") || strings.Contains(conf, "DNS") {
		t.Fatalf("unexpected profile:\n%s", conf)
	}
	for _, keep := range []string{"PrivateKey = aaaa", "PresharedKey = cccc", "Endpoint = vpn.example.test:51820"} {
		if !strings.Contains(conf, keep) {
			t.Fatalf("lost %q", keep)
		}
	}
	if _, err := splitTunnel(sampleProfile, nil); err == nil {
		t.Fatal("a split tunnel without routes must be refused")
	}
}

func TestHomeRoutesRefusePublicAndWideRanges(t *testing.T) {
	for _, bad := range []string{"8.8.8.8", "10.0.0.0/8", "example.test", "fd00::1"} {
		if _, err := homeRoutes(bad); err == nil {
			t.Fatalf("%s should be refused", bad)
		}
	}
	if privateHost("http://192.168.50.10:9393/x") != "192.168.50.10" || privateHost("https://media.example.test") != "" {
		t.Fatal("privateHost")
	}
}

func TestWGEasyClientCreatesReadsAndRemovesOnlyItsPeer(t *testing.T) {
	peers := []wgPeer{{ID: "old", Name: "Phone"}}
	signedIn := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/session" && r.Method == "POST" {
			var body struct{ Password string }
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body.Password != "pw" {
				w.WriteHeader(401)
				return
			}
			signedIn = true
			http.SetCookie(w, &http.Cookie{Name: "s", Value: "1", Path: "/"})
			w.WriteHeader(204)
			return
		}
		if c, err := r.Cookie("s"); err != nil || c.Value != "1" || !signedIn {
			w.WriteHeader(401)
			return
		}
		switch {
		case r.Method == "GET" && r.URL.Path == "/api/wireguard/client":
			_ = json.NewEncoder(w).Encode(peers)
		case r.Method == "POST" && r.URL.Path == "/api/wireguard/client":
			var body struct{ Name string }
			_ = json.NewDecoder(r.Body).Decode(&body)
			peers = append(peers, wgPeer{ID: "new", Name: body.Name, Enabled: true})
			w.WriteHeader(204)
		case r.Method == "GET" && r.URL.Path == "/api/wireguard/client/new/configuration":
			_, _ = w.Write([]byte(sampleProfile))
		case r.Method == "DELETE" && r.URL.Path == "/api/wireguard/client/new":
			peers = peers[:1]
			w.WriteHeader(204)
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()

	if _, err := newWGEasy(VPNSettings{URL: srv.URL}); err == nil {
		t.Fatal("a missing password must be refused")
	}
	bad, _ := newWGEasy(VPNSettings{URL: srv.URL, Password: "nope"})
	if _, err := bad.peers(); err == nil || !strings.Contains(err.Error(), "rejected") {
		t.Fatalf("wrong password: %v", err)
	}
	wg, err := newWGEasy(VPNSettings{URL: srv.URL + "/", Password: "pw"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := wg.create("phone"); err == nil {
		t.Fatal("an existing peer name must not be reused")
	}
	p, err := wg.create("Gander Travel")
	if err != nil || p.ID != "new" {
		t.Fatalf("create %v %v", p, err)
	}
	if conf, err := wg.config(p.ID); err != nil || !strings.Contains(conf, "[Peer]") {
		t.Fatalf("config %v", err)
	}
	if err := wg.remove(p.ID); err != nil {
		t.Fatal(err)
	}
	if _, found, _ := wg.peer("new"); found || len(peers) != 1 || peers[0].ID != "old" {
		t.Fatal("only Gander's own peer may be removed")
	}
}

func TestSetupRequestChecks(t *testing.T) {
	dataDir = t.TempDir()
	theme := defaultSlate()
	ok := setupRequest{Address: "192.168.50.20", Theme: &theme, Tiles: []string{"tumbletv", "silo"}, VPN: &setupVPN{Route: "home"},
		ChanMesh: &setupLiveTV{User: "travel"}, Silo: &setupSilo{URL: "https://media.example.test"}}
	if err := ok.check(); err != nil {
		t.Fatal(err)
	}
	bad := ok
	bad.VPN = &setupVPN{Route: "home", Lockdown: true}
	if bad.check() == nil {
		t.Fatal("lockdown with a split tunnel would cut the box off")
	}
	bad = ok
	bad.Tiles = []string{"not-an-app"}
	if bad.check() == nil {
		t.Fatal("unknown home row app")
	}
	bad = ok
	wrong := theme
	wrong.Scene = "../x"
	bad.Theme = &wrong
	if bad.check() == nil {
		t.Fatal("unknown scene")
	}
	bad = ok
	bad.Silo = &setupSilo{URL: "ftp://x", Username: "guest"}
	if bad.check() == nil {
		t.Fatal("Silo address must be http or https")
	}
}

func TestReusedAddressCannotRevokeOtherPeer(t *testing.T) {
	addr := "10.0.0.1:5555"
	withTestState(t, AppState{Boxes: []BoxRecord{{ID: "new", Address: addr, Serial: "new-tv"}}})
	if err := updateSetup("previous-tv", func(s *savedSetup) { s.Address = addr; s.PeerID = "previous" }); err != nil {
		t.Fatal(err)
	}
	err := revokeSetupTunnel(addr, func(string, ...any) {})
	if err == nil || !strings.Contains(err.Error(), "has not created") || readSetups()[setupKey("previous-tv")].PeerID != "previous" {
		t.Fatal("address reuse was not isolated")
	}
}

func TestHomeObstructions(t *testing.T) {
	if !strings.Contains(homeObstruction("mWakefulness=Dreaming", matchLauncher), "screensaver") || !strings.Contains(homeObstruction("mWakefulness=Asleep", ""), "asleep") || homeObstruction("mWakefulness=Awake", "example.app") == "" || homeObstruction("mWakefulness=Awake", matchLauncher) != "" {
		t.Fatal("unexpected Home visibility")
	}
}

func TestCorruptSetupPreserved(t *testing.T) {
	withTestState(t, defaultState())
	for _, raw := range []string{"null", `{"partial":`} {
		if err := os.WriteFile(setupsPath(), []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
		if updateSetup("example", func(*savedSetup) {}) == nil {
			t.Fatal("accepted damaged setup")
		}
		after, err := os.ReadFile(setupsPath())
		if err != nil || string(after) != raw {
			t.Fatal("overwrote saved data")
		}
	}
}

func TestSavedSetupNeverReturnsSecrets(t *testing.T) {
	withTestState(t, AppState{Boxes: []BoxRecord{{Serial: "SERIAL1", Address: "192.168.50.20:5555"}}})
	if err := updateSetup("SERIAL1", func(s *savedSetup) {
		s.Address, s.Name, s.SiloURL, s.SiloUser, s.SiloPass = "192.168.50.20:5555", "Travel", "https://media.example.test", "guest", encryptSecret("hunter2")
	}); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	registerSetup(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("GET", "/api/setup", nil))
	body := rec.Body.String()
	if rec.Code != 200 || !strings.Contains(body, `"siloSaved":true`) || strings.Contains(body, "hunter2") || strings.Contains(body, "siloPass") || strings.Contains(body, "SERIAL1") {
		t.Fatalf("unexpected body %s", body)
	}
	_ = mutateState(func(s *AppState) error {
		s.VPN = VPNSettings{URL: "http://192.168.50.2:51821", Password: "pw"}
		return nil
	})
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("GET", "/api/settings/vpn", nil))
	if strings.Contains(rec.Body.String(), "pw\"") || !strings.Contains(rec.Body.String(), `"saved":true`) {
		t.Fatalf("vpn settings leak: %s", rec.Body.String())
	}
}
