package main

import (
	"os"
	"strings"
	"testing"
)

func TestTiviateFamilyOnly(t *testing.T) {
	s := normalizeState(AppState{Catalog: []CatalogApp{{ID: "tumbletv", DefaultInstall: true, Enabled: true}, {ID: "tiviate", Repo: "Amitk2108/tiviate", Enabled: true}}})
	var a CatalogApp
	var home bool
	for _, app := range s.Catalog {
		if app.ID == "tiviate" {
			a = app
		}
		if app.ID == "tumbletv" {
			home = app.DefaultInstall
		}
	}
	if !home || !a.Enabled || a.DefaultInstall || a.ConfigProtocol != "" || a.PackageName != "app.tiviate" {
		t.Fatal("incorrect player defaults")
	}
	h := strings.Repeat("a", 64)
	asset := ghAsset{URL: "https://github.com/Amitk2108/tiviate/releases/download/v1/Tiviate.apk", Digest: "sha256:" + h}
	if !verifiedTiviate(a, ghRelease{}, asset, "app.tiviate", h) || verifiedTiviate(a, ghRelease{Prerelease: true}, asset, "app.tiviate", h) || verifiedTiviate(a, ghRelease{}, asset, "wrong", h) || verifiedTiviate(a, ghRelease{}, asset, "app.tiviate", strings.Repeat("b", 64)) {
		t.Fatal("incorrect release validation")
	}
	if path := os.Getenv("TEST_TIVIATE_APK"); path != "" {
		if apkPackageName(path) != "app.tiviate" || apkVersionCode(path) <= 0 {
			t.Fatal("cannot verify release package")
		}
	}
}

func TestFamilyHandoff(t *testing.T) {
	r := recipient{Home: true, Apps: []string{"tiviate", "qlauncher", "silo"}}
	enabled := map[string]bool{"app.tiviate": true, matchLauncher: true}
	h := handoffReport(r, seedCatalog(), enabled, false, true, 2, 400)
	if len(h.Missing) != 1 || h.Missing[0] != "silo" || h.Home || !h.Fallback || h.Factory != 2 {
		t.Fatal("missed recipient drift")
	}
	r.Home = false
	enabled[siloPackage] = true
	h = handoffReport(r, seedCatalog(), enabled, false, true, 0, 400)
	if !h.Home || len(h.Missing) > 0 {
		t.Fatal("unrequested launcher or missing app")
	}
}

func TestFamilySeparation(t *testing.T) {
	info := BoxInfo{SetupDone: true, Serial: "family-123", Target: "192.168.77.55:38888", Debloat: []bloatPkg{{Package: "com.netflix.ninja", Kind: "Curated factory bloat"}, {Package: "user.app", Kind: "Installed app"}}}
	s := AppState{Catalog: seedCatalog(), ChanMesh: ChanMeshSettings{AutoSync: true}}
	key, err := familyIdentity(info, nil)
	if err != nil {
		t.Fatal(err)
	}
	r := familyRequest{Address: info.Target, Fingerprint: key, Apps: []string{"qlauncher", "tumbletv"}, Home: true, Remove: []string{"com.netflix.ninja"}}
	o, err := familyOptions(r, info, s)
	if err != nil || o.IP != "" || o.SetLauncher != "qlauncher" || o.AllowWiFiReset || o.Reboot || o.RemovePlayStore {
		t.Fatalf("unsafe family plan: %v", err)
	}
	for _, b := range []BoxRecord{{Address: "192.168.77.55:5555"}, {Serial: info.Serial}} {
		s.Boxes = []BoxRecord{b}
		if _, err := familyOptions(r, info, s); err == nil {
			t.Fatal("allowed fleet overlap")
		}
	}
	s.Boxes = nil
	for _, addr := range []string{"127.0.0.1", "8.8.8.8", "example.com", "192.168.77.55:0"} {
		if _, err := familyAddress(addr, nil); err == nil {
			t.Fatal("accepted non-LAN endpoint")
		}
	}
	for _, serial := range []string{"", "unknown", "replacement"} {
		other := info
		other.Serial = serial
		if _, err := familyOptions(r, other, s); err == nil {
			t.Fatal("accepted wrong TV")
		}
	}
	r.Remove = []string{"user.app"}
	if _, err := familyOptions(r, info, s); err == nil {
		t.Fatal("allowed non-factory removal")
	}
}
