package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCleanStartPolicy(t *testing.T) {
	catalog := []CatalogApp{{ID: "player", PackageName: "app.player", Enabled: true, DependsOn: []string{"dep"}}, {ID: "dep", PackageName: "com.netflix.ninja", Enabled: true}}
	keep, e := sweepKeep([]string{"player"}, catalog)
	if e != nil || !keep["com.netflix.ninja"] || !keep["app.player"] {
		t.Fatal("dependency missing")
	}
	if _, e := sweepKeep([]string{"unknown"}, catalog); e == nil {
		t.Fatal("unknown app allowed")
	}
	b := BoxInfo{Homes: []string{"com.disney.disneyplus"}}
	on := map[string]bool{}
	for _, id := range []string{"com.netflix.ninja", "com.disney.disneyplus", "com.android.systemui", "com.android.vending", "com.google.android.gms", "com.google.android.apps.tv.dreamx", "com.google.android.katniss", "com.google.android.apps.mediashell", "new.bundle", "com.hulu.livingroomplus"} {
		on[id] = true
		b.Debloat = append(b.Debloat, bloatPkg{Package: id})
	}
	p := classifySweep(b, on, keep)
	if len(p.Default) != 1 || p.Default[0].Package != "com.hulu.livingroomplus" || len(p.Optional) != 1 || len(p.Other) != 1 || p.Other[0].Package != "new.bundle" {
		t.Fatal("bad classification", p)
	}
	for _, id := range []string{"com.netflix.ninja", "com.disney.disneyplus", "com.android.vending", "com.google.android.katniss", "new.bundle", "com.android.systemui", "com.android.settings"} {
		if checkSweep(p, []string{id}) == nil {
			t.Fatal("allowed protected app", id)
		}
	}
	if checkSweep(p, []string{"com.hulu.livingroomplus", "com.hulu.livingroomplus"}) == nil {
		t.Fatal("duplicate")
	}
}

func TestCleanStartSimulation(t *testing.T) {
	for _, mode := range []string{"ok", "fallback", "refused", "missing", "changed", "secondary", "unreadable"} {
		t.Run(mode, func(t *testing.T) {
			old := dataDir
			dataDir = t.TempDir()
			defer func() { dataDir = old }()
			t.Setenv("BOX", dataDir)
			t.Setenv("MODE", mode)
			script := `#!/bin/sh
echo "$*" >> "$BOX/actions"
case "$*" in
 *ro.serialno*) echo sample;;
 *get-current-user*) if [ "$MODE" = secondary ]; then echo 10; else echo 0; fi;;
 *query-activities*HOME*) echo com.google.android.tvlauncher/.Home;;
 *"pm list packages -3"*) echo package:app.tiviate;;
 *"pm list packages -d"*) exit 0;;
 *"pm list packages"*)
  if [ "$MODE" = unreadable ]; then echo Error;exit 0; fi
  echo package:android
  echo package:com.android.systemui
  echo package:com.google.android.tvlauncher
  if [ "$MODE" != missing ]; then echo package:app.tiviate; fi
  if [ ! -f "$BOX/removed" ]; then echo package:com.netflix.ninja; fi;;
 *"pm uninstall -k --user 0 com.netflix.ninja"*)
  if [ "$MODE" = ok ]; then : > "$BOX/removed"; echo Success;else echo Failure;fi;;
 *"pm disable-user --user 0 com.netflix.ninja"*)
  if [ "$MODE" = fallback ]; then : > "$BOX/removed";fi;;
esac
exit 0
`
			path := filepath.Join(dataDir, "adb")
			if err := os.WriteFile(path, []byte(script), 0700); err != nil {
				t.Fatal(err)
			}
			info := BoxInfo{Serial: "sample"}
			if mode == "changed" {
				info.Serial = "other"
			}
			status, err := finishSweep(ADB{path: path, target: "sample"}, info, map[string]bool{"app.tiviate": true}, []string{"com.netflix.ninja"}, func(string, ...any) {})
			raw, _ := os.ReadFile(filepath.Join(dataDir, "actions"))
			actions := string(raw)
			if mode == "ok" || mode == "fallback" {
				if err != nil || status != "Cleanup verified" || len(packageBackups("sample")) == 0 {
					t.Fatal(status, err)
				}
			} else if err == nil {
				t.Fatal("false success")
			}
			if mode != "ok" && mode != "fallback" && mode != "refused" && (strings.Contains(actions, "uninstall") || strings.Contains(actions, "disable-user")) {
				t.Fatal("unsafe mutation")
			}
			if strings.Contains(actions, "pm clear") || strings.Contains(actions, "uninstall -k com.") {
				t.Fatal("destructive action")
			}
		})
	}
}
