package main

import (
	"context"
	"errors"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

var signerLine = regexp.MustCompile(`(?m)^Signer #([0-9]+) certificate SHA-256 digest: ([0-9a-fA-F]{64})\r?$`)
var appReviewLock sync.Mutex

func singleSigner(raw string) string {
	matches := signerLine.FindAllStringSubmatch(raw, -1)
	if len(matches) != 1 || matches[0][1] != "1" {
		return ""
	}
	return strings.ToLower(matches[0][2])
}

func verifiedSigner(path string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "apksigner", "verify", "--print-certs", path).Output()
	if err != nil {
		return ""
	}
	return singleSigner(string(out))
}

func bundleUses(g goldenSpec, h string) bool {
	for _, v := range g.Bundle {
		if h == v {
			return true
		}
	}
	return false
}
func eligibleApp(id string) bool {
	return id == "silo" || id == "electriceel" || id == "gander-launcher"
}

type appReview struct {
	ID, Key, Digest, Status string
	Saved, Release          int64
	Ready                   bool
	Rooms                   map[string]string
}

func compareSigners(old, next stagedBuild, first, second string) string {
	switch {
	case !digestPattern.MatchString(first) || !digestPattern.MatchString(second):
		return "Signature not verified"
	case first != second:
		return "Different signer"
	case old.Package == "" || old.Package != next.Package:
		return "Package mismatch"
	case old.Digest == next.Digest:
		return "Saved APK signature verified"
	case next.Version <= old.Version:
		return "Not a newer version"
	default:
		return "Newer version · same signer"
	}
}

func reviewAPK(g goldenSpec, id, digest string) (appReview, stagedBuild, error) {
	out := appReview{ID: id, Key: g.Key, Digest: digest, Rooms: map[string]string{}}
	var next stagedBuild
	a, ok := catalogAppByID(id)
	pin := g.Bundle[id]
	if !ok || !publicReleaseSource(a) || !validBundle(g) || portableApps[id] == "" || a.PackageName != portableApps[id] || !digestPattern.MatchString(pin) || !digestPattern.MatchString(digest) {
		return out, next, errors.New("A pinned public app is required")
	}
	old, err := inspectBuild(bundlePath(pin))
	if err != nil || old.Package != a.PackageName || old.Digest != pin {
		return out, next, errors.New("Saved APK did not match baseline")
	}
	first := verifiedSigner(old.path)
	out.Saved = old.Version
	if first == "" {
		return out, next, errors.New("Could not verify saved APK signature")
	}
	next = old
	second := first
	if digest != pin {
		a, rel, e := reviewRelease(a)
		row := compareRelease(a, pin, rel)
		if e != nil || row.Digest != digest || row.Status != "Different file" {
			return out, next, errors.New("Release changed or ambiguous; review again")
		}
		var url string
		for _, asset := range rel.Assets {
			if asset.Name == row.Asset && asset.Digest == "sha256:"+digest && asset.URL == "https://github.com/"+a.Repo+"/releases/download/"+rel.Tag+"/"+row.Asset {
				url = asset.URL
			}
		}
		if url == "" {
			return out, next, errors.New("Release origin not confirmed")
		}
		dir, e := os.MkdirTemp(dataDir, "app-review-")
		if e != nil {
			return out, next, errors.New("Check controller storage")
		}
		defer os.RemoveAll(dir)
		path, e := downloadFile(url, dir)
		if e != nil || fileSHA256(path) != digest {
			return out, next, errors.New("Download or checksum failed")
		}
		next, e = inspectBuild(path)
		if e != nil || next.Digest != digest {
			return out, next, errors.New("Invalid release APK")
		}
		second = verifiedSigner(path)
	}
	out.Release = next.Version
	out.Status = compareSigners(old, next, first, second)
	if out.Status == "Newer version · same signer" && eligibleApp(id) {
		if err := retainAPK(next); err != nil {
			return out, next, errors.New("Could not retain verified candidate")
		}
		next.path = libraryPath(digest)
		if fileSHA256(bundlePath(digest)) != digest {
			if os.Link(next.path, bundlePath(digest)) != nil {
				return out, next, errors.New("Cannot retain bundle safely")
			}
		}
		out.Ready = true
	}
	return out, next, nil
}

func registerAppPilot(m *http.ServeMux) {
	m.HandleFunc("POST /api/app-pilot", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		var q struct {
			Action, Key, ID, Digest string
			Revision                int64
			Boxes                   []string
		}
		if decodeBody(r, &q) != nil || (q.Action != "inspect" && q.Action != "start") || q.Key == "" {
			writeErr(w, errors.New("Choose an app action"))
			return
		}
		if !appReviewLock.TryLock() {
			writeErr(w, errors.New("Another review is running"))
			return
		}
		defer appReviewLock.Unlock()
		ledgerMu.Lock()
		p, err := readLedger()
		ledgerMu.Unlock()
		if err != nil || p.Golden == nil || p.Golden.Key != q.Key || activePilot(p) != nil {
			writeErr(w, errors.New("Check the current baseline and active pilots"))
			return
		}
		g := *p.Golden
		out, build, err := reviewAPK(g, q.ID, q.Digest)
		if err != nil {
			writeErr(w, err)
			return
		}
		s := loadState()
		for _, box := range s.Boxes {
			result, e := inspectWithApp(box.Address, g.Key, box.Serial, "", "")
			report, ok := result.(baselineReport)
			status := "Not verified"
			if e == nil && ok {
				status = report.Apps[q.ID]
				if status == "Exact" && !pilotMatches(report) {
					status = "Review configuration"
				}
			}
			if status != "Exact" {
				out.Ready = false
			}
			out.Rooms[box.ID] = status
		}
		if q.Action == "inspect" {
			writeJSON(w, out)
			return
		}
		if !out.Ready || len(q.Boxes) < 2 || len(q.Boxes) != len(s.Boxes) || q.Boxes[0] != g.Reference || q.Revision != loadState().UpdatedAt {
			writeErr(w, errors.New("All rooms must match the saved app and configuration"))
			return
		}
		err = editLedger(func(p *planState) error {
			if p.Golden == nil || p.Golden.Key != q.Key || activePilot(*p) != nil || len(p.Jobs) >= 200 {
				return errors.New("Refresh baseline and plans")
			}
			j, e := planForPackage(p, planRequest{Mode: "apk", Revision: q.Revision, Boxes: q.Boxes, Guard: true, Independent: true, Canary: true, Digest: q.Digest}, s, time.Now(), build.Package)
			if e != nil {
				return e
			}
			j.PilotApp = q.ID
			j.PilotKey = g.Key
			j.Title = q.ID + " · Reference first"
			p.Jobs = append([]fleetJob{j}, p.Jobs...)
			return nil
		})
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, true)
	})
}

func runAppPilot(j fleetJob, box BoxRecord, b stagedBuild) (string, string) {
	ledgerMu.Lock()
	p, err := readLedger()
	ledgerMu.Unlock()
	id := j.PilotApp
	if err != nil || !eligibleApp(id) || !j.Guard || j.PilotKey == "" || p.Golden == nil || p.Golden.Key != j.PilotKey || len(j.Targets) < 2 || j.Targets[0].ID != p.Golden.Reference || b.Package != portableApps[id] || catalogStamp(loadState()) != j.Catalog {
		return "failed", "Check app plan and baseline"
	}
	pin := p.Golden.Bundle[id]
	if !digestPattern.MatchString(pin) || fileSHA256(bundlePath(j.Digest)) != j.Digest {
		return "failed", "Missing saved app"
	}
	old, e := inspectBuild(bundlePath(pin))
	if e != nil || old.Digest != pin || compareSigners(old, b, verifiedSigner(old.path), verifiedSigner(b.path)) != "Newer version · same signer" {
		return "failed", "Signature or version mismatch"
	}
	state, note := installPinnedApp(box, b, pin, *p.Golden)
	if state != "done" {
		return state, note
	}
	v, e := inspectWithApp(box.Address, j.PilotKey, box.Serial, id, j.Digest)
	if e != nil {
		return "waiting", "Recheck installation"
	}
	report, ok := v.(baselineReport)
	if !ok || report.Apps[id] != "Exact" || !pilotMatches(report) {
		return "failed", "Check app and household configuration"
	}
	if id == "gander-launcher" {
		return "done", "Launcher checksum, Home routing, visible row and 24 sp clock verified"
	}
	return "done", "App checksum, Home and saved configuration verified"
}

func stockFallback(a ADB) bool {
	for _, pkg := range stockHomes {
		if homeComponent(a, pkg) != "" {
			return true
		}
	}
	return false
}

func disabledFallback(disabled, system, services string) string {
	if !hasHomeOverride(matchLauncher, services) {
		return ""
	}
	for _, pkg := range stockHomes {
		if packageListHas(disabled, pkg) && packageListHas(system, pkg) {
			return pkg
		}
	}
	return ""
}

// Never install a missing system app, change accessibility permissions or
// disable a launcher. A working override must already be configured.
func restoreFallback(a ADB, same func() bool) bool {
	disabled, e1 := a.sh("pm", "list", "packages", "-d", "--user", "0")
	system, e2 := a.sh("pm", "list", "packages", "-s", "--user", "0")
	services, e3 := a.sh("settings", "get", "secure", "enabled_accessibility_services")
	active, e4 := a.sh("settings", "get", "secure", "accessibility_enabled")
	pkg := disabledFallback(disabled, system, services)
	if e1 != nil || e2 != nil || e3 != nil || e4 != nil || active != "1" || pkg == "" || localHold(a, "tv.vanilla.live") != "" || foregroundPackage(a) != matchLauncher || !same() {
		return false
	}
	if _, err := a.sh("pm", "enable", "--user", "0", pkg); err != nil || !stockFallback(a) || !same() {
		return false
	}
	if _, err := a.sh("input", "keyevent", "KEYCODE_HOME"); err != nil {
		return false
	}
	time.Sleep(4 * time.Second)
	return same() && foregroundPackage(a) == matchLauncher
}

func checkNewHome(a ADB, box BoxRecord, g goldenSpec) (string, string) {
	if foregroundPackage(a) != matchLauncher {
		return "waiting", "Return to QLauncher for visible verification"
	}
	v, e := visibleLayout(a, box, g)
	if e != nil {
		return "waiting", "Recheck visible Home"
	}
	if !managedHomeRoute(a, resolvedHomePackage(a), matchLauncher) || !stockFallback(a) {
		return "waiting", "Check QLauncher Home routing and stock fallback, then retry"
	}
	if !layoutPass(v, g.Theme.Clock, true) {
		return "waiting", "Restore the saved app row, clock side and 24 sp size, then retry"
	}
	return "done", "Visible layout verified"
}

func installPinnedApp(box BoxRecord, b stagedBuild, pin string, g goldenSpec) (string, string) {
	if !bench.TryLock() {
		return "waiting", "Setup busy"
	}
	defer bench.Unlock()
	a := ADB{path: findADB(), target: normalizeTarget(box.Address)}
	if a.path == "" || a.target == "" || box.Serial == "" {
		return "failed", "Missing identity or tools"
	}
	if state, _ := a.run(4*time.Second, "get-state"); strings.TrimSpace(state) != "device" {
		_, _ = ADB{path: a.path}.run(6*time.Second, "connect", a.target)
	}
	same := func() bool {
		current, e := householdRecord(box.Address)
		return e == nil && current.ID == box.ID && current.Serial == box.Serial && adbDeviceSerial(a) == box.Serial
	}
	if !same() {
		return "waiting", "Offline or identity not verified"
	}
	_, installed := apkOnTV(a, b.Package)
	launcher := b.Package == matchLauncher
	if installed == b.Digest && installedVersionCode(a, b.Package) == b.Version {
		if launcher {
			return checkNewHome(a, box, g)
		}
		return "done", "Already installed"
	}
	if installed != pin {
		return "failed", "Existing app differs or is split; preserved"
	}
	if hold := roomHold(loadState(), box); hold != "" {
		return "waiting", hold
	}
	guardPkg := b.Package
	if launcher {
		guardPkg = "tv.vanilla.live"
		if foregroundPackage(a) != matchLauncher {
			return "waiting", "Return to QLauncher before update"
		}
		if !stockFallback(a) && !restoreFallback(a, same) {
			return "waiting", "Verify stock Home is enabled and QLauncher answers Home, then retry"
		}
		if !managedHomeRoute(a, resolvedHomePackage(a), matchLauncher) {
			return "waiting", "Check QLauncher Home routing, then retry"
		}
		v, e := visibleLayout(a, box, g)
		if e != nil || !layoutPass(v, g.Theme.Clock, false) {
			return "waiting", "Show the complete saved Home row and clock"
		}
	}
	if hold := localHold(a, guardPkg); hold != "" {
		return "waiting", "App or media active, or idle unknown"
	}
	space, _ := a.sh("df", "-k", "/data")
	if freeMiB(space) < 350 {
		return "waiting", "Check available space"
	}
	_, again := apkOnTV(a, b.Package)
	if again != pin || fileSHA256(b.path) != b.Digest || !same() {
		return "failed", "App or identity changed"
	}
	if localHold(a, guardPkg) != "" || foregroundPackage(a) != matchLauncher || !same() {
		return "waiting", "Return to managed Home"
	}
	raw, e := a.run(3*time.Minute, "install", "-r", b.path)
	if e != nil || !strings.Contains(raw, "Success") {
		return "failed", "Android did not confirm in-place install; no uninstall attempted"
	}
	if !same() || installedVersionCode(a, b.Package) != b.Version {
		return "failed", "Recheck version and identity"
	}
	if launcher {
		_, digest := apkOnTV(a, matchLauncher)
		if digest != b.Digest || !same() {
			return "failed", "Launcher changed; review installation"
		}
		time.Sleep(3 * time.Second)
		fg := foregroundPackage(a)
		if fg != matchLauncher {
			if !slices.Contains(stockHomes, fg) || localHold(a, guardPkg) != "" || !same() {
				return "waiting", "Return to Home for verification"
			}
			_, _ = a.sh("input", "keyevent", "KEYCODE_HOME")
			time.Sleep(3 * time.Second)
		}
		return checkNewHome(a, box, g)
	}
	return "done", "Installed"
}
