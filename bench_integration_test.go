//go:build !windows

package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Simulate only local Android inventory commands. Never fall back to a real TV.
func benchAndroid(t *testing.T) {
	t.Helper()
	dir := filepath.Join(dataDir, "platform-tools")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("BENCH_TRACE", filepath.Join(dir, "calls"))
	t.Setenv("BENCH_SERIAL", "demo-a")
	t.Setenv("BENCH_SETUP", "1")
	t.Setenv("BENCH_OFFLINE", "")
	t.Setenv("BENCH_UI", "")
	t.Setenv("BENCH_BOOT", "1")
	script := `#!/bin/sh
shift 2
echo "$*" >> "$BENCH_TRACE"
case "$1" in
start-server|connect|disconnect) exit 0;;
-s) target="$2"; shift 2;;
*) exit 1;;
esac
if [ "$target" = "$BENCH_OFFLINE" ]; then exit 1; fi
if [ "$1" = get-state ]; then echo device; exit 0; fi
if [ "$1" != shell ]; then exit 1; fi
case "$2" in
"getprop ro.serialno") if [ "$target" = "10.0.0.2:5555" ]; then echo demo-b; else echo "$BENCH_SERIAL"; fi;;
"getprop ro.product.model") echo TestModel;;
"settings get secure user_setup_complete") echo "$BENCH_SETUP";;
"am get-current-user") echo 0;;
"pm list packages -e --show-versioncode --user 0") echo "package:android versionCode:31";;
"pm list packages"*) printf 'package:android\npackage:com.android.systemui\npackage:app.tiviate\npackage:com.netflix.ninja\n';;
"cmd package query-activities"*) echo com.google.android.tvlauncher/.Home;;
"cmd package resolve-activity"*) if [ -n "$BENCH_UI" ]; then echo org.cygnusx1.qlauncher/.Home; else echo com.google.android.tvlauncher/.Home; fi;;
"dumpsys activity activities") echo "topResumedActivity org.cygnusx1.qlauncher/.Home";;
"sh -c "*uiautomator*) echo "$BENCH_UI";;
"settings get global boot_count") echo "$BENCH_BOOT";;
"getprop sys.boot_completed") echo 1;;
"df -k /data") echo "data 900000 100000 800000 12% /data";;
*) exit 1;;
esac
`
	if err := os.WriteFile(filepath.Join(dir, adbName()), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
}

func TestResetReconnect(t *testing.T) {
	s := defaultState()
	old := "10.0.0.4:5555"
	next := "10.0.0.1:5555"
	s.Boxes = []BoxRecord{{ID: old, Address: old, Serial: "demo-a", Name: "Example", Group: "test"}}
	withTestState(t, s)
	benchAndroid(t)
	if err := editLedger(func(p *planState) error { p.Golden = &goldenSpec{Reference: old, Key: "example"}; return nil }); err != nil {
		t.Fatal(err)
	}
	log := func(string, ...any) {}
	if reconnectSaved(old, "10.0.0.2", log) == nil || reconnectSaved(old, "example.test", log) == nil {
		t.Fatal("incorrect identity or non-LAN accepted")
	}
	if err := reconnectSaved(old, next, log); err != nil {
		t.Fatal(err)
	}
	if err := rememberInspectedBox(BoxInfo{Target: next, Serial: "demo-a", Name: "Android TV"}); err != nil {
		t.Fatal(err)
	}
	p, err := readLedger()
	saved, ok := boxByID(next)
	if err != nil || p.Golden.Reference != next || !ok || saved.Name != "Example" || saved.Group != "test" || len(loadState().Boxes) != 1 {
		t.Fatal("reset lost household metadata")
	}
}

func TestInterruptedVerification(t *testing.T) {
	s := defaultState()
	s.Boxes = []BoxRecord{{ID: "demo", Address: "10.0.0.1:5555", Serial: "demo-a"}}
	withTestState(t, s)
	benchAndroid(t)
	theme := defaultSlate()
	if err := updateSetup("demo-a", func(v *savedSetup) {
		v.Theme = &theme
		v.Tiles = []string{"pkg:example.app"}
		v.Address = "10.0.0.3:5555"
		v.Review = &finishReview{Restart: true, Before: 1}
		v.SiloPending = true
	}); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	registerSetup(mux)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("GET", "/api/setup", nil))
	if !strings.Contains(w.Body.String(), "10.0.0.1:5555") || strings.Contains(w.Body.String(), "10.0.0.3:5555") {
		t.Fatal("setup followed stale address")
	}
	post := func(path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("POST", "/api/setup/"+path, strings.NewReader(`{"address":"10.0.0.1"}`)))
		return w
	}
	t.Setenv("BENCH_UI", `<hierarchy><node package="org.cygnusx1.qlauncher" bounds="[0,0][1920,1080]"/><node package="org.cygnusx1.qlauncher" bounds="[80,20][240,110]" resource-id="clock"/><node package="org.cygnusx1.qlauncher" bounds="[80,800][260,990]" resource-id="card_app:example.app/.Main"/><node package="org.cygnusx1.qlauncher" bounds="[0,30][1920,140]" resource-id="status_bar_gander_24"/></hierarchy>`)
	if post("finish-check").Code == 200 {
		t.Fatal("same boot count accepted")
	}
	t.Setenv("BENCH_BOOT", "2")
	if w := post("finish-check"); w.Code != 200 || !strings.Contains(w.Body.String(), "Restart confirmed") {
		t.Fatal(w.Body.String())
	}
	saved := func() savedSetup { return readSetups()[setupKey("demo-a")] }
	if saved().Review != nil || !saved().SiloPending {
		t.Fatal("incorrect checkpoint")
	}
	if w := post("silo-status"); w.Code != 200 || !saved().SiloPending {
		t.Fatal("unrelated screen confirmed approval")
	}
	t.Setenv("BENCH_UI", `<hierarchy><node package="org.siloserver.silo" text="Who's watching?"/><node package="org.siloserver.silo" text="Manage profiles"/></hierarchy>`)
	if w := post("silo-status"); w.Code != 200 || saved().SiloPending {
		t.Fatal("picker not recorded", w.Body.String())
	}
	trace, _ := os.ReadFile(os.Getenv("BENCH_TRACE"))
	for _, op := range []string{" install ", " reboot", " input ", "settings put", "pm disable", "am start"} {
		if strings.Contains(string(trace), op) {
			t.Fatal("unexpected mutation", op)
		}
	}
}

func TestNewTVAndRecipientIsolation(t *testing.T) {
	withTestState(t, defaultState())
	benchAndroid(t)
	mux := http.NewServeMux()
	registerSetup(mux)
	registerFamily(mux)
	post := func(path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		body := `{"address":"10.0.0.1"}`
		if path == "setup/check-builds" {
			body = `{"address":"10.0.0.1","fresh":true,"home":true}`
		}
		mux.ServeHTTP(w, httptest.NewRequest("POST", "/api/"+path, strings.NewReader(body)))
		return w
	}
	t.Setenv("BENCH_SETUP", "0")
	if post("setup/check-builds").Code == 200 {
		t.Fatal("unfinished setup")
	}
	t.Setenv("BENCH_SETUP", "1")
	w := post("setup/check-builds")
	var got struct{ Inspected string }
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &got) != nil || got.Inspected == "" || strings.Contains(w.Body.String(), "demo-a") {
		t.Fatal(w.Body.String())
	}
	t.Setenv("BENCH_SERIAL", "replacement")
	if err := runSetup(setupRequest{Address: "10.0.0.1", Inspected: got.Inspected, Reboot: true}, func(string, ...any) {}); err == nil || !strings.Contains(err.Error(), "readiness changed") {
		t.Fatal("accepted swapped device", err)
	}
	t.Setenv("BENCH_SERIAL", "demo-a")
	if err := saveBook(recipientBook{Profiles: []recipient{}, Devices: map[string]recipient{recipientKey("demo-a"): {Label: "Example", Apps: []string{"tiviate", "silo"}}}}); err != nil {
		t.Fatal(err)
	}
	if post("setup/check-builds").Code == 200 {
		t.Fatal("recipient admitted")
	}
	w = post("family/inspect")
	var view struct{ Handoff *handoffSummary }
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &view) != nil || view.Handoff == nil {
		t.Fatal(w.Body.String())
	}
	h := view.Handoff
	if !h.Fallback || h.Factory != 1 || strings.Join(h.Missing, ",") != "silo" || strings.Contains(w.Body.String(), "demo-a") || len(loadState().Boxes) != 0 {
		t.Fatal("incorrect handoff", h)
	}
	trace, _ := os.ReadFile(os.Getenv("BENCH_TRACE"))
	for _, op := range []string{" install ", " reboot", " input ", "settings put", "pm disable", "am start"} {
		if strings.Contains(string(trace), op) {
			t.Fatal("unexpected mutation", op)
		}
	}
}

func TestMonitorOfflineRoundTrip(t *testing.T) {
	s := defaultState()
	s.Boxes = []BoxRecord{{ID: "one", Address: "10.0.0.1:5555", Serial: "demo-a"}, {ID: "two", Address: "10.0.0.2:5555", Serial: "demo-b"}}
	withTestState(t, s)
	benchAndroid(t)
	if err := editLedger(func(p *planState) error { p.Golden = &goldenSpec{Key: "example"}; return nil }); err != nil {
		t.Fatal(err)
	}
	if err := saveMonitor(monitorState{Key: "example", Enabled: true}); err != nil {
		t.Fatal(err)
	}
	t.Setenv("BENCH_OFFLINE", s.Boxes[1].Address)
	monitorStep()
	first, err := readMonitor()
	if err != nil || len(first.Runs) != 1 || len(first.Runs[0].Rooms) != 2 || first.Runs[0].Rooms[setupKey("demo-a")] == nil || first.Runs[0].Rooms[setupKey("demo-b")] != nil || first.RetryAt == 0 {
		t.Fatal("initial inventory", first, err)
	}
	first.RetryAt = time.Now().UnixMilli() - 1
	if err := saveMonitor(first); err != nil {
		t.Fatal(err)
	}
	t.Setenv("BENCH_OFFLINE", "")
	t.Setenv("BENCH_TRACE", filepath.Join(dataDir, "retry"))
	monitorStep()
	after, err := readMonitor()
	trace, e := os.ReadFile(os.Getenv("BENCH_TRACE"))
	if err != nil || e != nil || len(after.Runs) != 1 || after.Runs[0].Recovered != 1 || after.Next != first.Next || after.RetryAt != 0 || strings.Contains(string(trace), s.Boxes[0].Address) || !strings.Contains(string(trace), s.Boxes[1].Address) {
		t.Fatal("recheck failed", after, err, e)
	}
	monitorStep()
	again, _ := os.ReadFile(os.Getenv("BENCH_TRACE"))
	if string(again) != string(trace) {
		t.Fatal("duplicate retry")
	}
}
