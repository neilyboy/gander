package main

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestADBCommandArgsUsePrivateServerPort(t *testing.T) {
	t.Setenv("GANDER_ADB_SERVER_PORT", "")
	a := ADB{target: "192.0.2.10:5555"}
	got := a.commandArgs("shell", "echo ok")
	want := []string{"-P", "15037", "-s", "192.0.2.10:5555", "shell", "echo ok"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("commandArgs() = %#v, want %#v", got, want)
	}
}

func TestADBServerPortCanBeOverridden(t *testing.T) {
	t.Setenv("GANDER_ADB_SERVER_PORT", "16037")
	a := ADB{}
	got := a.commandArgs("devices")
	want := []string{"-P", "16037", "devices"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("commandArgs() = %#v, want %#v", got, want)
	}
}

func TestPersistentADBTarget(t *testing.T) {
	if got := persistentADBTarget("192.0.2.20:37123", "5555"); got != "192.0.2.20:5555" {
		t.Fatalf("persistentADBTarget() = %q", got)
	}
	for _, servicePort := range []string{"", "0", "65536", "abc", "37123"} {
		if got := persistentADBTarget("192.0.2.20:37123", servicePort); got != "" {
			t.Fatalf("persistentADBTarget(servicePort %q) = %q, want empty", servicePort, got)
		}
	}
}

func TestConnectPrefersPersistentServicePort(t *testing.T) {
	dir := t.TempDir()
	fakeADB := `#!/bin/sh
while [ "$1" = "-P" ] || [ "$1" = "-s" ]; do shift 2; done
cmd="$1"
shift 2>/dev/null || true
case "$cmd $*" in
start-server*)
	exit 0
	;;
connect*)
	echo connected
	exit 0
	;;
get-state*)
	echo device
	exit 0
	;;
shell*adb_enabled*)
	echo 1
	exit 0
	;;
shell*service.adb.tcp.port*)
	echo 5555
	exit 0
	;;
shell*ro.serialno*)
	echo serial-1
	exit 0
	;;
esac
exit 1
`
	path := filepath.Join(dir, "adb")
	if err := os.WriteFile(path, []byte(fakeADB), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)

	a, err := connect("192.0.2.20:37123", func(string) {})
	if err != nil {
		t.Fatalf("connect() error = %v", err)
	}
	if a.target != "192.0.2.20:5555" {
		t.Fatalf("connect() target = %q, want persistent port", a.target)
	}
}

func TestConnectFallsBackFromStaleEphemeralPortTo5555(t *testing.T) {
	dir := t.TempDir()
	fakeADB := `#!/bin/sh
while [ "$1" = "-P" ] || [ "$1" = "-s" ]; do shift 2; done
cmd="$1"
shift 2>/dev/null || true
case "$cmd $*" in
start-server*)
	exit 0
	;;
connect\ *192.0.2.20:37123*)
	echo 'failed to connect'
	exit 1
	;;
connect\ *192.0.2.20:5555*)
	echo connected
	exit 0
	;;
get-state*)
	echo device
	exit 0
	;;
shell*adb_enabled*)
	echo 1
	exit 0
	;;
shell*service.adb.tcp.port*)
	echo 5555
	exit 0
	;;
shell*ro.serialno*)
	echo serial-1
	exit 0
	;;
esac
exit 1
`
	path := filepath.Join(dir, "adb")
	if err := os.WriteFile(path, []byte(fakeADB), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	oldDataDir := dataDir
	dataDir = t.TempDir()
	defer func() { dataDir = oldDataDir }()
	if err := upsertBox(BoxRecord{ID: "192.0.2.20:37123", Address: "192.0.2.20:37123", Serial: "serial-1", Name: "Living Room"}); err != nil {
		t.Fatal(err)
	}

	a, err := connect("192.0.2.20:37123", func(string) {})
	if err != nil {
		t.Fatalf("connect() error = %v", err)
	}
	if a.target != "192.0.2.20:5555" {
		t.Fatalf("connect() target = %q, want fallback persistent port", a.target)
	}
	state := loadState()
	if len(state.Boxes) != 1 || state.Boxes[0].Address != "192.0.2.20:5555" || state.Boxes[0].Name != "Living Room" {
		t.Fatalf("state was not retargeted while preserving metadata: %+v", state.Boxes)
	}
}

func TestConnectRejectsDifferentSerialAtPersistentFallback(t *testing.T) {
	dir := t.TempDir()
	fakeADB := `#!/bin/sh
while [ "$1" = "-P" ] || [ "$1" = "-s" ]; do shift 2; done
cmd="$1"
shift 2>/dev/null || true
case "$cmd $*" in
start-server*)
	exit 0
	;;
connect\ *192.0.2.20:37123*)
	echo 'failed to connect'
	exit 1
	;;
connect\ *192.0.2.20:5555*)
	echo connected
	exit 0
	;;
get-state*)
	echo device
	exit 0
	;;
shell*adb_enabled*)
	echo 1
	exit 0
	;;
shell*service.adb.tcp.port*)
	echo 5555
	exit 0
	;;
shell*ro.serialno*)
	echo serial-2
	exit 0
	;;
esac
exit 1
`
	path := filepath.Join(dir, "adb")
	if err := os.WriteFile(path, []byte(fakeADB), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	oldDataDir := dataDir
	dataDir = t.TempDir()
	defer func() { dataDir = oldDataDir }()
	if err := upsertBox(BoxRecord{ID: "192.0.2.20:37123", Address: "192.0.2.20:37123", Serial: "serial-1", Name: "Living Room"}); err != nil {
		t.Fatal(err)
	}

	_, err := connect("192.0.2.20:37123", func(string) {})
	if err == nil || !strings.Contains(err.Error(), "different device") {
		t.Fatalf("connect() error = %v, want wrong-device rejection", err)
	}
	state := loadState()
	if state.Boxes[0].Address != "192.0.2.20:37123" {
		t.Fatalf("wrong-device fallback retargeted state: %+v", state.Boxes[0])
	}
}

func TestConnectKeepsEphemeralTargetWhenPersistentSerialDiffers(t *testing.T) {
	dir := t.TempDir()
	fakeADB := `#!/bin/sh
target=""
while [ "$1" = "-P" ] || [ "$1" = "-s" ]; do
	if [ "$1" = "-s" ]; then target="$2"; fi
	shift 2
done
cmd="$1"
shift 2>/dev/null || true
case "$cmd $*" in
start-server*)
	exit 0
	;;
connect*)
	echo connected
	exit 0
	;;
get-state*)
	echo device
	exit 0
	;;
shell*adb_enabled*)
	echo 1
	exit 0
	;;
shell*service.adb.tcp.port*)
	echo 5555
	exit 0
	;;
shell*ro.serialno*)
	if [ "$target" = "192.0.2.20:5555" ]; then echo serial-2; else echo serial-1; fi
	exit 0
	;;
esac
exit 1
`
	path := filepath.Join(dir, "adb")
	if err := os.WriteFile(path, []byte(fakeADB), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)

	a, err := connect("192.0.2.20:37123", func(string) {})
	if err != nil {
		t.Fatalf("connect() error = %v", err)
	}
	if a.target != "192.0.2.20:37123" {
		t.Fatalf("connect() target = %q, want original verified transport", a.target)
	}
}

func TestPairRestartsGanderADBServerAfterUnknownHostService(t *testing.T) {
	dir := t.TempDir()
	marker := filepath.Join(dir, "server-restarted")
	t.Setenv("PAIR_TEST_MARKER", marker)
	fakeADB := `#!/bin/sh
while [ "$1" = "-P" ] || [ "$1" = "-s" ]; do shift 2; done
case "$1" in
kill-server)
	: > "$PAIR_TEST_MARKER"
	exit 0
	;;
start-server)
	exit 0
	;;
pair)
	if [ -f "$PAIR_TEST_MARKER" ]; then
		echo 'Successfully paired'
		exit 0
	fi
	echo 'error: unknown host service'
	exit 1
	;;
esac
exit 1
`
	path := filepath.Join(dir, "adb")
	if err := os.WriteFile(path, []byte(fakeADB), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)

	out, err := pair("192.0.2.20:37123", "123456")
	if err != nil {
		t.Fatalf("pair() error = %v, output %q", err, out)
	}
	if !strings.Contains(out, "Successfully paired") {
		t.Fatalf("pair() output = %q", out)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("adb server was not restarted: %v", err)
	}
}
