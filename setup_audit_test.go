package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
)

func TestCleanupSequence(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixture requires sh")
	}
	old := dataDir
	dataDir = t.TempDir()
	defer func() { dataDir = old }()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/player/status" {
			t.Error("unexpected request")
		}
		writeJSON(w, map[string]any{"Protocol": 1, "Version": 1, "Watching": false, "Streams": 0, "Checks": map[string]any{}})
	}))
	defer srv.Close()
	b := BoxRecord{Address: "192.0.2.1:5555", ID: "192.0.2.1:5555", Serial: "sample", ChanMeshUser: "demo"}
	s := defaultState()
	s.Boxes = []BoxRecord{b}
	s.ChanMesh.URL = srv.URL
	s.DeviceCredentials = map[string]DeviceCredential{"demo": {Username: "demo", Password: "fixture", Server: srv.URL}}
	if err := saveState(s); err != nil {
		t.Fatal(err)
	}
	a := ADB{path: filepath.Join(dataDir, "adb"), target: b.Address}
	t.Setenv("TEST_DIR", dataDir)
	const fake = `#!/bin/sh
case "$*" in
 *ro.serialno*) echo sample;;
 *"dumpsys activity activities"*) echo "topResumedActivity org.cygnusx1.qlauncher/.MainActivity";;
 *"dumpsys media_session"*) echo "MEDIA SESSION SERVICE";;
 *"dumpsys audio"*) echo "PlaybackActivityMonitor";;
 *resolve-activity*) echo "org.cygnusx1.qlauncher/.MainActivity";;
 *--show-versioncode*)
 echo "package:android versionCode:34"
 echo "package:org.cygnusx1.qlauncher versionCode:2"
 if [ ! -f "$TEST_DIR/done" ]; then echo "package:com.netflix.ninja versionCode:1"; fi;;
 *"pm list packages -d"*) exit 0;;
 *"pm list packages -"[se]) echo "package:android";echo "package:com.netflix.ninja";;
 *"pm disable-user --user 0 com.netflix.ninja")
 test -f "$TEST_DIR"/backups/sample-*.packages.txt || exit 1
 test ! -f "$TEST_DIR/done" || exit 1
 touch "$TEST_DIR/done";echo disabled-user;;
 *) exit 1;;
esac
`
	if err := os.WriteFile(a.path, []byte(fake), 0700); err != nil {
		t.Fatal(err)
	}
	if cleanupSetup(a, b, nil, []string{}, t.Logf) == nil || len(packageBackups(b.Serial)) != 0 {
		t.Fatal("unreviewed change")
	}
	for range 2 {
		if err := cleanupSetup(a, b, nil, []string{"Netflix"}, t.Logf); err != nil {
			t.Fatal(err)
		}
	}
	if len(packageBackups(b.Serial)) != 1 {
		t.Fatal("expected one backup across two passes")
	}
}

func TestFactoryEligibility(t *testing.T) {
	enabled := map[string]int64{"android": 34, "com.netflix.ninja": 1, "com.google.android.youtube.tv": 2, "com.google.android.play.games": 3, "com.google.android.apps.mediashell": 1, "com.android.vending": 1, "com.hulu.livingroomplus": 1}
	system := map[string]bool{"com.netflix.ninja": true, "com.google.android.youtube.tv": true, "com.google.android.apps.mediashell": true, "com.android.vending": true}
	list, review := extraPlan(enabled, system, map[string]bool{"com.google.android.youtube.tv": true})
	if !slices.Equal(list, []string{"com.netflix.ninja"}) || !slices.Contains(review, "Hulu") || !slices.Contains(review, "Google Play Games") {
		t.Fatal(list, review)
	}
	if reviewedExtras(list, []string{}) || reviewedExtras(list, []string{"Stock YouTube"}) || !reviewedExtras(list, []string{"Netflix"}) {
		t.Fatal("review did not bind actions")
	}
	delete(enabled, "com.netflix.ninja")
	if left, _ := extraPlan(enabled, system, map[string]bool{"com.google.android.youtube.tv": true}); len(left) != 0 {
		t.Fatal("cleanup not idempotent")
	}
}
func TestAuditInventory(t *testing.T) {
	good := "package:android versionCode:34\r\npackage:example.app versionCode:123"
	v, e := enabledVersions(good)
	if e != nil || v["example.app"] != 123 {
		t.Fatal(v, e)
	}
	for _, bad := range []string{"", "Permission Denial", "package:example.app versionCode:1", good + "\nError", "package:android versionCode:bad"} {
		if _, e := enabledVersions(bad); e == nil {
			t.Fatal("accepted incomplete inventory")
		}
	}
	if (setupRequest{Address: "example.test", Cleanup: true, PlayerOnly: &sceneUpdate{Theme: defaultSlate()}}).check() == nil {
		t.Fatal("mixed player and cleanup")
	}
}
func TestHomeRouteMatch(t *testing.T) {
	const pkg = "example.launcher"
	if !hasHomeOverride(pkg, "other/.Reader:example.launcher/example.launcher.system.QLAccessibilityService") || !hasHomeOverride(pkg, "example.launcher/.system.QLAccessibilityService") || hasHomeOverride(pkg, "other.example.launcher/.system.QLAccessibilityService") || hasHomeOverride(pkg, "example.launcher/.Reader") {
		t.Fatal("must match the exact launcher service")
	}
}
