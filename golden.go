package main

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// A frozen, non-secret snapshot, not a copy of the source TV's setup record.
type goldenSpec struct {
	Bundle                           map[string]string `json:",omitempty"`
	Key, Reference, Digest, Launcher string
	Version                          int64
	Theme                            slateTheme
	Tiles                            []string
	Names                            map[string]string
}
type goldenRequest struct {
	RetireLegacy                      bool
	MatchHome, CleanExtras, Interrupt bool
	Address, Key                      string
	Revision                          int64
	Boxes, HomeRows                   []string
}

func goldenSource(box BoxRecord) (goldenSpec, error) {
	var g goldenSpec
	setupMu.Lock()
	saved := readSetups()[setupKey(box.Serial)]
	setupMu.Unlock()
	if saved.Theme == nil || !saved.Theme.valid() || len(saved.Tiles) == 0 {
		return g, errors.New("first save a home screen on the reference TV")
	}
	app, ok := catalogAppByID("tumbletv")
	if !ok || !app.Enabled || app.PackageName != "tv.vanilla.live" || !strings.EqualFold(app.Repo, "neilyboy/tumbletv") || app.DirectURL != "" {
		return g, errors.New("managed TumbleTV catalog entry required")
	}
	a := ADB{path: findADB(), target: normalizeTarget(box.Address)}
	if a.path == "" {
		return g, errors.New("platform tools unavailable")
	}
	if state, _ := a.run(4*time.Second, "get-state"); strings.TrimSpace(state) != "device" {
		_, _ = ADB{path: a.path}.run(6*time.Second, "connect", a.target)
	}
	if adbDeviceSerial(a) != box.Serial {
		return g, errors.New("reference identity not verified")
	}
	path, digest := apkOnTV(a, app.PackageName)
	_, launcher := apkOnTV(a, homeLauncher().PackageName)
	if digest == "" || launcher == "" {
		return g, errors.New("single-package player and launcher required")
	}
	// Prefer a matching cached release. Do not pull an APK over a busy TV's link.
	cached := libraryPath(digest)
	if fileSHA256(cached) != digest {
		files, _ := filepath.Glob(filepath.Join(dataDir, "downloads", "tumbletv-*", "*.apk"))
		cached = ""
		for _, file := range files {
			if fileSHA256(file) == digest {
				cached = file
				break
			}
		}
		if cached == "" {
			if hold := localHold(a, app.PackageName); hold != "" {
				return g, errors.New(hold)
			}
			if hold := roomHold(loadState(), box); hold != "" {
				return g, errors.New(hold)
			}
			if !archivePlayer(a, path, digest) {
				return g, errors.New("cannot verify reference APK backup")
			}
			cached = filepath.Join(dataDir, "player-backups", digest+".apk")
		}
	}
	build, err := inspectBuild(cached)
	if err != nil || build.Package != app.PackageName || build.Digest != digest || installedVersionCode(a, app.PackageName) != build.Version || adbDeviceSerial(a) != box.Serial {
		return g, errors.New("player changed or could not be verified")
	}
	if err = retainAPK(build); err != nil {
		return g, err
	}
	g = goldenSpec{Key: randHex(16), Reference: box.ID, Digest: digest, Launcher: launcher, Version: build.Version, Theme: *saved.Theme, Tiles: saved.Tiles, Names: saved.Names}
	if localHold(a, app.PackageName) == "" {
		g.Bundle = captureBundle(a, box, g)
	}
	return g, nil
}

func goldenPlan(p *planState, r goldenRequest, s AppState, now time.Time) (fleetJob, error) {
	g := p.Golden
	if g == nil || r.Key == "" || g.Key != r.Key || !g.Theme.valid() || !digestPattern.MatchString(g.Launcher) || p.Builds[g.Digest].Version != g.Version {
		return fleetJob{}, errors.New("baseline changed; refresh and review again")
	}
	if slices.Contains(r.Boxes, g.Reference) {
		return fleetJob{}, errors.New("exclude the reference TV")
	}
	for _, id := range r.HomeRows {
		if !slices.Contains(r.Boxes, id) {
			return fleetJob{}, errors.New("layout requested outside the selection")
		}
	}
	j, err := planJob(p, planRequest{Mode: "apk", Boxes: r.Boxes, Revision: r.Revision, Guard: true, Independent: true, Canary: len(r.Boxes) > 1, Digest: g.Digest}, s, now)
	if err != nil {
		return j, err
	}
	j.Golden = g
	if (r.CleanExtras || r.Interrupt || r.RetireLegacy) && !r.MatchHome || r.MatchHome && (len(r.HomeRows) > 0 || !validBundle(*g)) {
		return fleetJob{}, errors.New("capture a compatible home bundle before matching TVs")
	}
	j.MatchHome, j.CleanExtras, j.Interrupt = r.MatchHome, r.CleanExtras, r.Interrupt
	j.RetireLegacy = r.RetireLegacy
	j.Title = fmt.Sprintf("Household · %s · TumbleTV %d", g.Theme.Scene, g.Version)
	if j.MatchHome {
		j.Title += " · Apps + home"
	}
	for i := range j.Targets {
		j.Targets[i].HomeRow = slices.Contains(r.HomeRows, j.Targets[i].ID)
	}
	return j, nil
}

func registerGolden(m *http.ServeMux) {
	registerLiveHome(m)
	registerMonitor(m)
	registerReleaseReview(m)
	m.HandleFunc("GET /api/baseline", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		ledgerMu.Lock()
		p, err := readLedger()
		ledgerMu.Unlock()
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, p.Golden)
	})
	m.HandleFunc("POST /api/baseline/{action}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		var req goldenRequest
		if os.Getenv("GANDER_PREVIEW") == "1" || decodeBody(r, &req) != nil {
			writeErr(w, errors.New("use the authenticated household console"))
			return
		}
		switch r.PathValue("action") {
		case "capture":
			if !bench.TryLock() {
				writeErr(w, errors.New("setup busy"))
				return
			}
			defer bench.Unlock()
			box, err := householdRecord(req.Address)
			if err != nil {
				writeErr(w, err)
				return
			}
			g, err := goldenSource(box)
			if err != nil {
				writeErr(w, err)
				return
			}
			err = editLedger(func(p *planState) error {
				if activePilot(*p) != nil {
					return errors.New("Complete or cancel the player pilot before changing the baseline")
				}
				if (p.Golden == nil && req.Key != "") || (p.Golden != nil && req.Key != p.Golden.Key) || p.Builds[g.Digest].Digest != g.Digest {
					return errors.New("library changed; reload first")
				}
				p.Golden = &g
				return nil
			})
			if err != nil {
				writeErr(w, err)
				return
			}
			writeJSON(w, g)
		case "queue":
			s := loadState()
			for _, id := range req.Boxes {
				box, ok := boxByID(id)
				if !ok {
					writeErr(w, errors.New("missing household record"))
					return
				}
				verified, err := householdRecord(box.Address)
				if err != nil || verified.ID != id {
					writeErr(w, errors.New("household verification failed"))
					return
				}
			}
			err := editLedger(func(p *planState) error {
				j, e := goldenPlan(p, req, s, time.Now())
				if e != nil {
					return e
				}
				if len(p.Jobs) >= 200 {
					return errors.New("job history full")
				}
				p.Jobs = append([]fleetJob{j}, p.Jobs...)
				return nil
			})
			if err != nil {
				writeErr(w, err)
				return
			}
			writeJSON(w, true)
		default:
			http.NotFound(w, r)
		}
	})
}

func executeGolden(j fleetJob, t jobTarget, box BoxRecord, build stagedBuild) (string, string) {
	if !bench.TryLock() {
		return "waiting", "Box setup busy"
	}
	defer bench.Unlock()
	g := j.Golden
	if g == nil || g.Reference == box.ID || !g.Theme.valid() || g.Version != build.Version || g.Digest != build.Digest {
		return "failed", "Invalid baseline"
	}
	current, err := householdRecord(box.Address)
	if err != nil || current.Serial != box.Serial {
		return "failed", "Household identity changed"
	}
	a := ADB{path: findADB(), target: normalizeTarget(box.Address)}
	if a.path == "" {
		return "waiting", "Missing platform tools"
	}
	if state, _ := a.run(4*time.Second, "get-state"); strings.TrimSpace(state) != "device" {
		_, _ = ADB{path: a.path}.run(6*time.Second, "connect", a.target)
	}
	if adbDeviceSerial(a) != box.Serial {
		return "waiting", "Offline or identity not verified"
	}
	if installedVersionCode(a, build.Package) > g.Version {
		return "failed", "Newer player installed; downgrade blocked"
	}
	if j.MatchHome {
		return matchHousehold(a, j, t, box, build)
	}
	if t.HomeRow {
		_, hash := apkOnTV(a, homeLauncher().PackageName)
		if hash == "" || hash != g.Launcher {
			return "failed", "Launcher build differs; use Box setup first"
		}
		if !slices.Contains(g.Tiles, "tumbletv") || len(g.Tiles) > 12 || catalogStamp(loadState()) != j.Catalog {
			return "failed", "Review the home row and catalog"
		}
		for _, id := range g.Tiles {
			pkg, own := strings.CutPrefix(id, "pkg:")
			if !own {
				app, ok := catalogAppByID(id)
				if !ok || !app.Enabled {
					return "failed", "Required tile unavailable"
				}
				pkg = app.PackageName
			}
			if !packageName.MatchString(pkg) || launchComponent(a, pkg) == "" {
				return "failed", "A home app is missing or disabled"
			}
		}
		if foregroundPackage(a) != homeLauncher().PackageName {
			return "waiting", "Return to the managed home screen"
		}
	}
	state, note := independentUpdate(box, build, j.ID)
	if state != "done" {
		return state, note
	}
	check := func() bool {
		if adbDeviceSerial(a) != box.Serial || localHold(a, build.Package) != "" || roomHold(loadState(), box) != "" {
			return false
		}
		_, hash := apkOnTV(a, build.Package)
		return hash == g.Digest
	}
	if !check() {
		return "waiting", "Recheck player and playback before applying the look"
	}
	silent := func(string, ...any) {}
	if t.HomeRow {
		pkg := homeLauncher().PackageName
		if foregroundPackage(a) != pkg {
			return "waiting", "Return to home for layout backup"
		}
		if _, err = backup(a, box.Serial); err != nil {
			return "failed", "Inventory backup failed"
		}
		if err = captureHomeBackup(box.Address, box.Serial, pkg, silent); err != nil {
			return "failed", "Launcher export not confirmed; layout unchanged"
		}
		if !check() {
			return "failed", "Recheck TV after export; layout not applied"
		}
		if err = setupHome(a, g.Theme, g.Tiles, g.Names, func(string, ...string) error { return errors.New("manual launcher setup required") }, silent); err != nil || foregroundPackage(a) != pkg {
			return "failed", "Check launcher import and saved backup"
		}
		if err = updateSetup(box.Serial, func(s *savedSetup) {
			s.Address = box.Address
			s.Name = box.Name
			s.Theme = &g.Theme
			s.Tiles = g.Tiles
			s.Names = g.Names
		}); err != nil {
			return "failed", "Could not save layout record"
		}
	}
	if !check() || !syncScene(a, g.Theme, silent) {
		return "failed", "Verify player scene; exact build installed"
	}
	if t.HomeRow {
		return "done", "Build and player scene verified · home row import completed"
	}
	return "done", "Build and player scene verified · launcher preserved"
}
