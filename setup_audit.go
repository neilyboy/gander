package main

import (
	"errors"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Fixed, reversible subset. Never infer removal permission from the absence
// of an app on another TV. Third-party installations are review-only.
var factoryExtras = map[string]string{
	"com.google.android.youtube.tv":      "Stock YouTube",
	"com.google.android.youtube.tvmusic": "YouTube Music",
	"com.google.android.play.games":      "Play Games",
	"com.netflix.ninja":                  "Netflix",
	"com.netflix.tokenmanager":           "Netflix helper",
}

type setupAudit struct {
	Storage  *storageReview   `json:"storage,omitempty"`
	Versions map[string]int64 `json:"versions"`
	Launcher bool             `json:"launcher"`
	Cleanup  []string         `json:"cleanup"`
	Review   []string         `json:"review"`
}

func householdRecord(address string) (BoxRecord, error) {
	b, ok := boxByID(normalizeTarget(address))
	stateMu.Lock()
	book, err := readBook()
	stateMu.Unlock()
	_, recipient := book.Devices[recipientKey(b.Serial)]
	if !ok || err != nil || recipient || normalizedSerial(b.Serial) == "" || b.Address == "" {
		return BoxRecord{}, errors.New("Verified household record required")
	}
	return b, nil
}

func enabledVersions(raw string) (map[string]int64, error) {
	versions := map[string]int64{}
	for _, line := range strings.Split(strings.TrimSpace(raw), "\n") {
		fields := strings.Fields(line)
		if len(fields) != 2 || !strings.HasPrefix(fields[0], "package:") || !strings.HasPrefix(fields[1], "versionCode:") {
			return nil, errors.New("Package inventory incomplete")
		}
		code, err := strconv.ParseInt(strings.TrimPrefix(fields[1], "versionCode:"), 10, 64)
		if err != nil || code < 0 {
			return nil, errors.New("Invalid version code")
		}
		versions[strings.TrimPrefix(fields[0], "package:")] = code
	}
	if _, ok := versions["android"]; !ok {
		return nil, errors.New("Android inventory incomplete")
	}
	return versions, nil
}

func extraPlan(enabled map[string]int64, system, keep map[string]bool) ([]string, []string) {
	disable, review := []string{}, []string{}
	for pkg := range enabled {
		if keep[pkg] || protectedDebloatPackage(pkg, nil) {
			continue
		}
		if _, ok := factoryExtras[pkg]; ok && system[pkg] {
			disable = append(disable, pkg)
			continue
		}
		if system[pkg] {
			continue
		}
		for _, item := range bloatList() {
			if item.Package == pkg {
				review = append(review, item.Label)
				break
			}
		}
	}
	slices.Sort(disable)
	slices.Sort(review)
	return disable, review
}

func hasHomeOverride(pkg, services string) bool {
	if pkg == "" {
		return false
	}
	for _, component := range strings.Split(services, ":") {
		if component == pkg+"/"+pkg+".system.QLAccessibilityService" || component == pkg+"/.system.QLAccessibilityService" {
			return true
		}
	}
	return false
}

// Check both supported routing methods without sending a HOME event.
func managedHomeRoute(a ADB, home, pkg string) bool {
	if pkg == "" {
		return false
	}
	if home == pkg {
		return true
	}
	active, err := a.sh("settings", "get", "secure", "accessibility_enabled")
	if err != nil || active != "1" {
		return false
	}
	services, err := a.sh("settings", "get", "secure", "enabled_accessibility_services")
	return err == nil && hasHomeOverride(pkg, services)
}

func auditPackages(a ADB, keep map[string]bool) (setupAudit, []string, error) {
	var report setupAudit
	raw, err := a.sh("pm", "list", "packages", "-e", "--show-versioncode", "--user", "0")
	if err != nil {
		return report, nil, errors.New("Package list unavailable")
	}
	enabled, err := enabledVersions(raw)
	if err != nil {
		return report, nil, err
	}
	system, err := packages(a, "-s")
	if err != nil || !system["android"] {
		return report, nil, errors.New("System inventory unavailable")
	}
	home := resolvedHomePackage(a)
	keep[home] = true
	launcher := homeLauncher().PackageName
	_, installed := enabled[launcher]
	report.Launcher = installed && managedHomeRoute(a, home, launcher)
	report.Versions = map[string]int64{}
	for _, id := range []string{"gander-launcher", "tumbletv", "silo", "electriceel"} {
		app, _ := catalogAppByID(id)
		if id == "gander-launcher" {
			app = homeLauncher()
		}
		if code, ok := enabled[app.PackageName]; ok {
			report.Versions[id] = code
		}
	}
	disable, review := extraPlan(enabled, system, keep)
	report.Review = review
	report.Cleanup = []string{}
	for _, pkg := range disable {
		report.Cleanup = append(report.Cleanup, factoryExtras[pkg])
	}
	return report, disable, nil
}

func keptPackages(ids []string) map[string]bool {
	keep := map[string]bool{}
	for _, id := range ids {
		if pkg, ok := strings.CutPrefix(id, "pkg:"); ok {
			keep[pkg] = true
		} else if app, ok := catalogAppByID(id); ok {
			keep[app.PackageName] = true
		}
	}
	return keep
}

func reviewedExtras(list, reviewed []string) bool {
	for _, pkg := range list {
		label, ok := factoryExtras[pkg]
		if !ok || !slices.Contains(reviewed, label) {
			return false
		}
	}
	return true
}
func cleanupSetup(a ADB, b BoxRecord, ids, reviewed []string, log logger) error {
	return cleanupWithPolicy(a, b, ids, reviewed, log, false)
}
func cleanupWithPolicy(a ADB, b BoxRecord, ids, reviewed []string, log logger, maintenance bool) error {
	check := func() error {
		current, err := householdRecord(b.Address)
		if err != nil || current.Serial != b.Serial || adbDeviceSerial(a) != b.Serial {
			return errors.New("cleanup stopped: identity changed")
		}
		if hold := localHold(a, "tv.vanilla.live"); hold != "" {
			return errors.New(hold)
		}
		if !maintenance {
			if hold := roomHold(loadState(), current); hold != "" {
				return errors.New(hold)
			}
		}
		if pkg := homeLauncher().PackageName; pkg == "" || foregroundPackage(a) != pkg || !managedHomeRoute(a, resolvedHomePackage(a), pkg) {
			return errors.New("return to the managed home screen before cleanup")
		}
		return nil
	}
	if err := check(); err != nil {
		return err
	}
	keep := keptPackages(append(slices.Clone(ids), b.DesiredApps...))
	report, list, err := auditPackages(a, keep)
	if err != nil {
		return err
	}
	if reviewed != nil && !reviewedExtras(list, reviewed) {
		return errors.New("factory apps changed; compare again before cleanup")
	}
	if len(list) == 0 {
		log("  + No factory changes needed. %d installed extras left for review.", len(report.Review))
		return nil
	}
	path, err := backup(a, b.Serial)
	if err != nil {
		return errors.New("package backup failed")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return errors.New("package backup unavailable")
	}
	saved := parsePackageBackup(string(raw))
	if !saved.enabled["android"] {
		return errors.New("incomplete backup")
	}
	for _, pkg := range list {
		if !saved.enabled[pkg] {
			return errors.New("inventory changed; check again")
		}
	}
	for _, pkg := range list {
		if err := check(); err != nil {
			return err
		}
		out, err := a.sh("pm", "disable-user", "--user", "0", pkg)
		if err != nil || !strings.Contains(out, "disabled-user") {
			return errors.New("disable not confirmed; check package backup")
		}
		log("  + Disabled %s", factoryExtras[pkg])
	}
	_, remaining, err := auditPackages(a, keep)
	if err != nil || len(remaining) != 0 {
		return errors.New("cleanup could not be verified")
	}
	log("  + Verified factory cleanup; no apps uninstalled")
	return nil
}

func registerAudit(m *http.ServeMux) {
	m.HandleFunc("POST /api/setup/playback", checkPlayback)
	m.HandleFunc("POST /api/setup/playback-history", playbackHistoryAPI)
	m.HandleFunc("GET /api/setup/playback-summary", playbackSummaryAPI)
	registerStorageBatch(m)
	m.HandleFunc("POST /api/setup/audit", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		var req struct{ Address, Baseline string }
		if decodeBody(r, &req) != nil {
			writeErr(w, errors.New("Choose a household box"))
			return
		}
		result, err := inspectHousehold(req.Address, req.Baseline)
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, result)
	})
}

var errAuditBusy = errors.New("Setup busy; check again later")

func inspectHousehold(address, key string) (any, error) {
	return inspectWithPlayer(address, key, "", "")
}

func inspectWithPlayer(address, key, serial, digest string) (any, error) {
	return inspectWithApp(address, key, serial, "", digest)
}

func inspectWithApp(address, key, serial, id, digest string) (any, error) {
	if !bench.TryLock() {
		return nil, errAuditBusy
	}
	defer bench.Unlock()
	b, err := householdRecord(address)
	if err != nil {
		return nil, err
	}
	if serial != "" && serial != b.Serial {
		return nil, errors.New("Identity changed")
	}
	a := ADB{path: findADB(), target: normalizeTarget(b.Address)}
	if a.path == "" {
		return nil, errors.New("Platform tools unavailable")
	}
	if state, _ := a.run(4*time.Second, "get-state"); strings.TrimSpace(state) != "device" {
		_, _ = ADB{path: a.path}.run(6*time.Second, "connect", a.target)
	}
	if adbDeviceSerial(a) != b.Serial {
		return nil, errors.New("Offline or identity not verified")
	}
	ids := slices.Clone(b.DesiredApps)
	var g *goldenSpec
	if key != "" {
		ledgerMu.Lock()
		p, e := readLedger()
		ledgerMu.Unlock()
		if e != nil || p.Golden == nil || p.Golden.Key != key {
			return nil, errors.New("Baseline changed; reload first")
		}
		g = p.Golden
		if digest != "" && id != "" {
			if g.Bundle[id] == "" {
				return nil, errors.New("App not pinned")
			}
			g.Bundle[id] = digest
			if id == "gander-launcher" {
				g.Launcher = digest
			}
		} else if digest != "" {
			g.Digest = digest
		}
		ids = append(ids, g.Tiles...)
	}
	report, _, err := auditPackages(a, keptPackages(ids))
	if err != nil {
		return nil, err
	}
	var result any = report
	if g == nil {
		report.Storage, _ = inspectStorage(a, b)
		result = report
	}
	if g != nil {
		result = verifyBaseline(a, b, *g, report)
	}
	current, e := householdRecord(address)
	if e != nil || current.Serial != b.Serial || adbDeviceSerial(a) != b.Serial {
		return nil, errors.New("Identity changed")
	}
	return result, nil
}
