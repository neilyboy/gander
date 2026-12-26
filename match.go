package main

import (
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Only application binaries are portable. A tile for any other app is
// supported when that app is already present; never clone its private data.
const matchLauncher = "org.cygnusx1.qlauncher"

const legacyHome = "tv.vanilla.launcher"

func legacyConflict(homes, services string) bool {
	candidates := strings.Fields(homes)
	has := func(pkg string) bool {
		for _, s := range candidates {
			if strings.HasPrefix(s, pkg+"/") {
				return true
			}
		}
		return false
	}
	return has(legacyHome) && has(matchLauncher) && (has("com.google.android.apps.tv.launcherx") || has("com.google.android.tvlauncher")) &&
		hasHomeOverride(matchLauncher, services) && slices.Contains(strings.Split(services, ":"), legacyHome+"/"+legacyHome+".HomeButtonService")
}

func retireLegacyHome(a ADB, b BoxRecord, g goldenSpec, same func() bool) bool {
	if keptPackages(append(slices.Clone(g.Tiles), b.DesiredApps...))[legacyHome] {
		return true
	}
	homes, e := a.sh("cmd", "package", "query-activities", "--brief", "-a", "android.intent.action.MAIN", "-c", "android.intent.category.HOME")
	services, err := a.sh("settings", "get", "secure", "enabled_accessibility_services")
	if err != nil || e != nil || !strings.Contains(homes, matchLauncher+"/") {
		return false
	}
	if !slices.Contains(strings.Split(services, ":"), legacyHome+"/"+legacyHome+".HomeButtonService") {
		return true
	}
	if switchedOff(a)[legacyHome] {
		return true
	}
	if !legacyConflict(homes, services) || !same() || foregroundPackage(a) != matchLauncher || localHold(a, "tv.vanilla.live") != "" {
		return false
	}
	_, digest := apkOnTV(a, matchLauncher)
	if digest != g.Launcher || !same() {
		return false
	}
	out, err := a.sh("pm", "disable-user", "--user", "0", legacyHome)
	if err != nil || !strings.Contains(out, "disabled-user") {
		return false
	}
	_, _ = a.sh("input", "keyevent", "KEYCODE_HOME")
	time.Sleep(4 * time.Second)
	if !same() {
		return false
	}
	if !switchedOff(a)[legacyHome] || foregroundPackage(a) != matchLauncher {
		_, _ = a.sh("pm", "enable", "--user", "0", legacyHome)
		return false
	}
	return true
}

var portableApps = map[string]string{
	"gander-launcher": matchLauncher, "silo": siloPackage, "electriceel": "org.cygnusx1.electriceel.stable",
}

func validBundle(g goldenSpec) bool {
	if !digestPattern.MatchString(g.Launcher) || g.Bundle["gander-launcher"] != g.Launcher || !slices.Contains(g.Tiles, "tumbletv") || len(g.Tiles) > 12 {
		return false
	}
	for id, h := range g.Bundle {
		if portableApps[id] == "" || !digestPattern.MatchString(h) || (id != "gander-launcher" && !slices.Contains(g.Tiles, id)) {
			return false
		}
	}
	for _, id := range g.Tiles {
		if portableApps[id] != "" && g.Bundle[id] == "" {
			return false
		}
	}
	return true
}
func bundlePath(hash string) string { return filepath.Join(dataDir, "player-backups", hash+".apk") }
func captureBundle(a ADB, b BoxRecord, g goldenSpec) map[string]string {
	out := map[string]string{}
	if homeLauncher().PackageName != matchLauncher {
		return nil
	}
	for _, id := range append([]string{"gander-launcher"}, g.Tiles...) {
		pkg := portableApps[id]
		if pkg == "" {
			continue
		}
		app, ok := catalogAppByID(id)
		if !ok || !app.Enabled || app.PackageName != pkg || adbDeviceSerial(a) != b.Serial {
			return nil
		}
		path, hash := apkOnTV(a, pkg)
		if hash == "" || !archivePlayer(a, path, hash) {
			return nil
		}
		build, err := inspectBuild(bundlePath(hash))
		if err != nil || build.Package != pkg || build.Digest != hash || installedVersionCode(a, pkg) != build.Version {
			return nil
		}
		out[id] = hash
	}
	g.Bundle = out
	if !validBundle(g) || adbDeviceSerial(a) != b.Serial {
		return nil
	}
	return out
}
func interruptionAllowed(j fleetJob, t jobTarget, now time.Time) bool {
	return j.MatchHome && j.Interrupt && t.Attempts == 1 && !now.Before(j.Start) && now.Before(j.Start.Add(30*time.Minute))
}
func matchHousehold(a ADB, j fleetJob, t jobTarget, b BoxRecord, player stagedBuild) (string, string) {
	g := *j.Golden
	if !validBundle(g) || homeLauncher().PackageName != matchLauncher || catalogStamp(loadState()) != j.Catalog || player.Package != "tv.vanilla.live" {
		return "failed", "Bundle or catalog changed"
	}
	maintenance := interruptionAllowed(j, t, time.Now())
	same := func() bool {
		current, err := householdRecord(b.Address)
		return err == nil && current.ID == t.ID && current.Serial == t.Serial && adbDeviceSerial(a) == t.Serial && chanmeshUsernameForBox(current, loadState().ChanMesh) == t.Mapping
	}
	if !same() {
		return "failed", "Household identity changed"
	}
	if !maintenance {
		if hold := localHold(a, player.Package); hold != "" {
			return "waiting", hold
		}
		if hold := roomHold(loadState(), b); hold != "" {
			return "waiting", hold
		}
	}
	if installedVersionCode(a, player.Package) <= 0 {
		return "failed", "Set up Live TV first; accounts are never cloned"
	}
	builds := []stagedBuild{player}
	for _, id := range []string{"silo", "electriceel", "gander-launcher"} {
		hash := g.Bundle[id]
		if hash == "" {
			continue
		}
		build, err := inspectBuild(bundlePath(hash))
		app, ok := catalogAppByID(id)
		if err != nil || !ok || !app.Enabled || app.PackageName != portableApps[id] || build.Package != app.PackageName || build.Digest != hash {
			return "failed", "Review pinned package: " + id
		}
		builds = append(builds, build)
	}
	space, _ := a.sh("df", "-k", "/data")
	if freeMiB(space) < 350 {
		return "waiting", "Check available storage"
	}
	if _, err := backup(a, b.Serial); err != nil {
		return "failed", "Package inventory failed"
	}
	preserveSilo := false
	for _, build := range builds {
		if installedVersionCode(a, build.Package) > build.Version {
			return "failed", "Newer build installed: " + build.Package
		}
		if installedVersionCode(a, build.Package) > 0 {
			path, h := apkOnTV(a, build.Package)
			if h == "" && build.Package == siloPackage && installedVersionCode(a, siloPackage) == build.Version {
				paths, e := packageAPKPaths(a, siloPackage)
				if e == nil && len(paths) > 1 && launchComponent(a, siloPackage) != "" {
					preserveSilo = true
					continue
				}
			}
			if h == "" || (h != build.Digest && !archivePlayer(a, path, h)) {
				return "failed", "Previous package archive not verified: " + build.Package
			}
		}
	}
	if !same() {
		return "failed", "Identity changed before setup"
	}
	if maintenance {
		_, _ = a.sh("input", "keyevent", "KEYCODE_HOME")
		_, _ = a.sh("am", "force-stop", player.Package)
	}
	for _, build := range builds {
		if preserveSilo && build.Package == siloPackage {
			if installedVersionCode(a, siloPackage) != build.Version {
				return "failed", "Silo changed during setup"
			}
			continue
		}
		if !same() || fileSHA256(build.path) != build.Digest {
			return "failed", "Device or file changed"
		}
		if !maintenance {
			if hold := localHold(a, player.Package); hold != "" {
				return "waiting", hold
			}
			if hold := roomHold(loadState(), b); hold != "" {
				return "waiting", hold
			}
		}
		_, h := apkOnTV(a, build.Package)
		if h != build.Digest {
			out, err := a.run(3*time.Minute, "install", "-r", build.path)
			if strings.Contains(out, "UPDATE_INCOMPATIBLE") {
				return "failed", "Signature differs; manual replacement needed: " + build.Package
			}
			if err != nil || !strings.Contains(out, "Success") {
				return "failed", "Android declined package: " + build.Package
			}
		}
		_, h = apkOnTV(a, build.Package)
		if h != build.Digest || installedVersionCode(a, build.Package) != build.Version {
			return "failed", "Installed package not verified: " + build.Package
		}
		if switchedOff(a)[build.Package] {
			_, _ = a.sh("pm", "enable", "--user", "0", build.Package)
		}
	}
	for _, id := range g.Tiles {
		pkg, own := strings.CutPrefix(id, "pkg:")
		if !own {
			app, ok := catalogAppByID(id)
			if !ok || !app.Enabled {
				return "failed", "Missing tile entry"
			}
			pkg = app.PackageName
		}
		if !packageName.MatchString(pkg) || launchComponent(a, pkg) == "" {
			return "failed", "Tile app unavailable: " + id
		}
	}
	if !same() {
		return "failed", "Identity changed before launcher setup"
	}
	if !maintenance {
		if hold := localHold(a, player.Package); hold != "" {
			return "waiting", hold
		}
		if hold := roomHold(loadState(), b); hold != "" {
			return "waiting", hold
		}
	}
	_, _ = a.sh("input", "keyevent", "KEYCODE_WAKEUP")
	silent := func(string, ...any) {}
	do := func(_ string, args ...string) error {
		out, err := a.sh(args...)
		if err != nil || strings.Contains(out, "Error") || strings.Contains(out, "Failure") {
			return errors.New("Android declined home action")
		}
		return nil
	}
	if !managedHomeRoute(a, resolvedHomePackage(a), matchLauncher) {
		if err := prepareQLauncher(a, matchLauncher, do, silent); err != nil {
			return "failed", "Check launcher welcome screen"
		}
		if err := forceHome(a, matchLauncher, do, false, "qlauncher", silent); err != nil {
			return "failed", "Verify Home button; stock Home preserved"
		}
	}
	if !same() {
		return "failed", "Identity changed before layout import"
	}
	if err := setupHome(a, g.Theme, g.Tiles, g.Names, do, silent); err != nil {
		if strings.HasPrefix(err.Error(), "Launcher step:") {
			return "failed", err.Error()
		}
		for _, stage := range []string{"launcher first run", "building the home screen", "copying the home screen", "the launcher's import screen", "QLauncher is not installed", "pick at least one app", "cannot place", "could not download"} {
			if strings.HasPrefix(err.Error(), stage) {
				return "failed", "Launcher step: " + stage
			}
		}
		return "failed", "Check launcher import preview"
	}
	time.Sleep(3 * time.Second)
	if !same() || foregroundPackage(a) != matchLauncher || !managedHomeRoute(a, resolvedHomePackage(a), matchLauncher) {
		return "failed", "Verify launcher after import"
	}
	if !syncScene(a, g.Theme, silent) {
		return "failed", "Player did not acknowledge scene"
	}
	if j.RetireLegacy && !retireLegacyHome(a, b, g, same) {
		return "failed", "Check legacy Home conflict and stock fallback"
	}
	if err := updateSetup(b.Serial, func(s *savedSetup) {
		s.Name = b.Name
		s.Address = b.Address
		s.Theme = &g.Theme
		s.Tiles = g.Tiles
		s.Names = g.Names
	}); err != nil {
		return "failed", "Layout record not saved"
	}
	if j.CleanExtras {
		if err := cleanupWithPolicy(a, b, g.Tiles, nil, silent, maintenance); err != nil {
			return "failed", "Apps and scene applied; check factory cleanup"
		}
	}
	if preserveSilo {
		return "done", "Home and player scene verified · layout imported · existing split Silo kept at matching version"
	}
	return "done", "Pinned apps, Home route and player scene verified · layout imported"
}
