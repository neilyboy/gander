package main

import (
	"slices"
	"strings"
)

// Return comparisons only. No APK paths, service lists or account details.
type baselineReport struct {
	Apps         map[string]string
	Home, Layout string
	Extras       []string
}

func savedLayout(s savedSetup, g goldenSpec) string {
	if s.Theme == nil || len(s.Tiles) == 0 {
		return "Unknown"
	}
	if *s.Theme != g.Theme {
		return "Scene differs"
	}
	if !slices.Equal(s.Tiles, g.Tiles) {
		return "Row differs"
	}
	for _, id := range g.Tiles {
		if strings.TrimSpace(s.Names[id]) != strings.TrimSpace(g.Names[id]) {
			return "Labels differ"
		}
	}
	return "Matches"
}

func checkBuild(expected, actual string, split bool, id string, installed, pinned int64) string {
	if installed <= 0 {
		return "Not enabled"
	}
	if !digestPattern.MatchString(expected) {
		return "Not pinned"
	}
	if actual == expected {
		return "Exact"
	}
	if split && id == "silo" && installed == pinned && pinned > 0 {
		return "Same version · split"
	}
	if actual == "" {
		return "Unverified"
	}
	return "Build differs"
}

func baselineHome(route bool, services string, known bool) string {
	if !known {
		return "Unverified"
	}
	for _, s := range strings.Split(services, ":") {
		if s == legacyHome+"/"+legacyHome+".HomeButtonService" || s == legacyHome+"/.HomeButtonService" {
			return "Home conflict"
		}
	}
	if !route {
		return "Check Home"
	}
	return "Configured"
}

func verifyBaseline(a ADB, b BoxRecord, g goldenSpec, r setupAudit) baselineReport {
	setupMu.Lock()
	saved := readSetups()[setupKey(b.Serial)]
	setupMu.Unlock()
	out := baselineReport{Apps: map[string]string{}, Layout: savedLayout(saved, g), Extras: r.Cleanup}
	services, err := a.sh("settings", "get", "secure", "enabled_accessibility_services")
	out.Home = baselineHome(r.Launcher, services, err == nil && !strings.Contains(services, "Permission Denial"))
	for _, id := range append([]string{"gander-launcher"}, g.Tiles...) {
		pkg, want := portableApps[id], g.Bundle[id]
		switch id {
		case "tumbletv":
			pkg = "tv.vanilla.live"
			want = g.Digest
		case "gander-launcher":
			want = g.Launcher
		}
		if pkg == "" {
			p, custom := strings.CutPrefix(id, "pkg:")
			if !custom {
				app, _ := catalogAppByID(id)
				p = app.PackageName
			}
			out.Apps[id] = "Not enabled"
			if packageName.MatchString(p) && launchComponent(a, p) != "" {
				out.Apps[id] = "Available"
			}
			continue
		}
		_, got := apkOnTV(a, pkg)
		split, pinned := false, int64(0)
		if id == "silo" && got == "" && r.Versions[id] > 0 && digestPattern.MatchString(want) {
			raw, e := a.sh("pm", "path", "--user", "0", pkg)
			split = e == nil && strings.Count(raw, "package:") > 1
			if split {
				build, e := inspectBuild(bundlePath(want))
				if e == nil && build.Digest == want && build.Package == pkg {
					pinned = build.Version
				}
			}
		}
		out.Apps[id] = checkBuild(want, got, split, id, r.Versions[id], pinned)
	}
	return out
}
