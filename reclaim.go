package main

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
)

// Exact, versioned by selection: a saved profile never opts into future additions.
var reclaimable = map[string]string{
	"com.google.android.youtube.tv":          "Stock YouTube",
	"com.google.android.youtube.tvmusic":     "YouTube Music",
	"com.google.android.play.games":          "Play Games",
	"com.netflix.ninja":                      "Netflix",
	"com.netflix.tokenmanager":               "Netflix helper",
	"com.instagram.airwave":                  "Instagram",
	"com.google.android.youtube.tvunplugged": "YouTube TV",
	"com.hulu.livingroomplus":                "Hulu",
	"com.haystack.android":                   "Haystack",
	"com.tubitv":                             "Tubi",
	"com.amazon.amazonvideo.livingroom":      "Prime Video",
	"com.disney.disneyplus":                  "Disney+",
}

func validReclaim(ids []string) bool {
	seen := map[string]bool{}
	for _, id := range ids {
		if reclaimable[id] == "" || seen[id] || protectedDebloatPackage(id, nil) {
			return false
		}
		seen[id] = true
	}
	return len(ids) > 0
}

func reclaimCandidates(ids []string, installed, keep map[string]bool, homes []string) ([]string, error) {
	if !validReclaim(ids) || !installed["android"] || !installed[matchLauncher] || len(homes) == 0 {
		return nil, errors.New("cannot verify removal scope")
	}
	if keep["com.netflix.ninja"] {
		keep["com.netflix.tokenmanager"] = true
	}
	var result []string
	for _, id := range ids {
		if installed[id] && !keep[id] && !protectedDebloatPackage(id, homes) {
			result = append(result, id)
		}
	}
	return result, nil
}

func factoryPaths(paths []string) bool {
	for _, p := range paths {
		if !strings.HasPrefix(p, "/product/") && !strings.HasPrefix(p, "/system/") && !strings.HasPrefix(p, "/system_ext/") && !strings.HasPrefix(p, "/vendor/") && !strings.HasPrefix(p, "/odm/") {
			return false
		}
	}
	return len(paths) > 0
}

func reclaimStorage(a ADB, b BoxRecord, selected, ids []string, log logger) error {
	guard := func() error {
		current, e := householdRecord(a.target)
		if e != nil || current.Serial != b.Serial || adbDeviceSerial(a) != b.Serial {
			return errors.New("TV identity changed; storage cleanup stopped")
		}
		if hold := localHold(a, "tv.vanilla.live"); hold != "" {
			return errors.New(hold)
		}
		if foregroundPackage(a) != matchLauncher || !managedHomeRoute(a, resolvedHomePackage(a), matchLauncher) || !stockFallback(a) {
			return errors.New("leave QLauncher visible with stock Home available")
		}
		users, e := a.sh("pm", "list", "users")
		if e != nil || strings.Count(users, "UserInfo{") != 1 || !strings.Contains(users, "UserInfo{0:") {
			return errors.New("storage cleanup requires a single Android user")
		}
		if user, e := a.sh("am", "get-current-user"); e != nil || user != "0" {
			return errors.New("switch to the main TV profile")
		}
		return nil
	}
	if err := guard(); err != nil {
		return err
	}
	if hold := roomHold(loadState(), b); hold != "" {
		return errors.New(hold)
	}
	keep, err := storageKeep(b, selected)
	if err != nil {
		return err
	}
	return removeStorageApps(a, b, ids, keep, guard, log)
}

func storageKeep(b BoxRecord, selected []string) (map[string]bool, error) {
	setupMu.Lock()
	all, err := loadSetups()
	setupMu.Unlock()
	if err != nil {
		return nil, err
	}
	saved := all[setupKey(b.Serial)]
	keepIDs := append(slices.Clone(selected), b.DesiredApps...)
	keepIDs = append(keepIDs, saved.Tiles...)
	keepIDs = append(keepIDs, saved.Extras...)
	keep := keptPackages(keepIDs)
	catalog := loadState().Catalog
	for _, id := range keepIDs {
		if strings.HasPrefix(id, "pkg:") {
			continue
		}
		if deps, e := sweepKeep([]string{id}, catalog); e == nil {
			for pkg := range deps {
				keep[pkg] = true
			}
		}
	}
	return keep, nil
}

func removeStorageApps(a ADB, b BoxRecord, ids []string, keep map[string]bool, guard func() error, log logger) error {
	installed, e := packages(a, "")
	if e != nil {
		return errors.New("cannot read installed packages")
	}
	list, e := reclaimCandidates(ids, installed, keep, homeApps(a))
	if e != nil {
		return e
	}
	if len(list) == 0 {
		log("No selected extras left to remove.")
		return nil
	}
	system, e := packages(a, "-s")
	if e != nil || !system["android"] {
		return errors.New("cannot verify system packages")
	}
	third, e := packages(a, "-3")
	if e != nil {
		return errors.New("cannot verify installed apps")
	}
	help, _ := a.sh("pm", "help")
	before, _ := a.sh("df", "-k", "/data")
	free := freeMiB(before)
	if free < 0 {
		return errors.New("storage reading unavailable")
	}
	path, e := backup(a, b.Serial)
	if e != nil {
		return errors.New("package backup failed")
	}
	raw, e := os.ReadFile(path)
	snap := parsePackageBackup(string(raw))
	if e != nil || !snap.enabled["android"] {
		return errors.New("package backup incomplete")
	}
	updates := map[string]bool{}
	for _, pkg := range list {
		if !snap.all[pkg] || system[pkg] == third[pkg] || adbDeviceSerial(a) != b.Serial {
			return errors.New("inventory changed before cleanup")
		}
		paths, e := packageAPKPaths(a, pkg)
		if e != nil || len(paths) == 0 {
			return errors.New("cannot determine package location")
		}
		writable := strings.HasPrefix(paths[0], "/data/app/")
		if !writable && (!system[pkg] || !factoryPaths(paths)) {
			return errors.New("unexpected application location")
		}
		updates[pkg] = system[pkg] && writable
		if updates[pkg] && !strings.Contains(help, "uninstall-system-updates [<PACKAGE>]") {
			return errors.New("Android does not support per-app update removal")
		}
		if writable {
			n, e := backupPackageAPKs(a, pkg, backupAPKDir(path))
			if e != nil || n != len(paths) {
				return fmt.Errorf("could not save %s installer; no apps removed", reclaimable[pkg])
			}
		}
	}
	log("Package states and writable installers saved locally. App data is not backed up.")
	for _, pkg := range list {
		if err := guard(); err != nil {
			return err
		}
		label := reclaimable[pkg]
		if updates[pkg] {
			// Some Android builds return nonzero even on success. Require
			// positive evidence that every split is back on the factory image.
			_, _ = a.sh("pm", "uninstall-system-updates", pkg)
			paths, e := packageAPKPaths(a, pkg)
			if e != nil || !factoryPaths(paths) {
				return fmt.Errorf("verify %s update removal", label)
			}
			log("Removed writable update: %s", label)
			if err := guard(); err != nil {
				return err
			}
		}
		out, e := a.sh("pm", "uninstall", "--user", "0", pkg)
		if e != nil || strings.TrimSpace(out) != "Success" {
			return fmt.Errorf("Android did not confirm removal of %s; review before retrying", label)
		}
		log("Removed for main profile: %s", label)
	}
	if err := guard(); err != nil {
		return err
	}
	after, e := packages(a, "")
	if e != nil || !after["android"] || !after[matchLauncher] {
		return errors.New("verify remaining packages")
	}
	for _, pkg := range list {
		if after[pkg] {
			return fmt.Errorf("%s is still installed", reclaimable[pkg])
		}
	}
	for pkg := range keep {
		if installed[pkg] && !after[pkg] {
			return errors.New("verify protected app inventory")
		}
	}
	df, _ := a.sh("df", "-k", "/data")
	now := freeMiB(df)
	if now < 0 {
		return warningErr("apps removed; storage reading unavailable")
	}
	log("Verified %d removals. Free storage: %d to %d MiB (%+d MiB net).", len(list), free, now, now-free)
	return nil
}
