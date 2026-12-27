package main

import (
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"
)

func setupPins(p planState, r setupRequest) ([]stagedBuild, error) {
	g := p.Golden
	if g == nil || r.Baseline == "" || r.Baseline != g.Key || activePilot(p) != nil {
		return nil, errors.New("refresh the household baseline after any active pilot finishes")
	}
	var builds []stagedBuild
	if r.Theme != nil {
		if !digestPattern.MatchString(g.Launcher) || g.Bundle["gander-launcher"] != g.Launcher {
			return nil, errors.New("check household launcher pins")
		}
		builds = append(builds, stagedBuild{Package: matchLauncher, Digest: g.Launcher, path: bundlePath(g.Launcher)})
	}
	if r.ChanMesh != nil || slices.Contains(r.Tiles, "tumbletv") {
		if !digestPattern.MatchString(g.Digest) || g.Version <= 0 {
			return nil, errors.New("check household player pin")
		}
		builds = append(builds, stagedBuild{Package: "tv.vanilla.live", Digest: g.Digest, Version: g.Version, path: libraryPath(g.Digest)})
	}
	if len(builds) == 0 {
		return nil, errors.New("select Home or Live TV for household builds")
	}
	for _, id := range []string{"silo", "electriceel"} {
		if !slices.Contains(r.Tiles, id) && !slices.Contains(r.Extras, id) && !(id == "silo" && r.Silo != nil) {
			continue
		}
		hash := g.Bundle[id]
		if !digestPattern.MatchString(hash) {
			return nil, fmt.Errorf("no approved %s build; review the household baseline", id)
		}
		builds = append(builds, stagedBuild{Package: portableApps[id], Digest: hash, path: bundlePath(hash)})
	}
	return builds, nil
}

// This inspection neither enrolls the TV nor changes the debugging port.
func newBoxCheck(a ADB, info BoxInfo, home bool) (string, int64, error) {
	key, e := familyIdentity(info, loadState().Boxes)
	if e != nil {
		return "", 0, e
	}
	stateMu.Lock()
	book, e := readBook()
	stateMu.Unlock()
	if _, blocked := book.Devices[recipientKey(info.Serial)]; blocked || e != nil {
		return "", 0, errors.New("check recipient records before household enrollment")
	}
	if _, e = sweepEnabled(a); e != nil {
		return "", 0, e
	}
	df, e := a.sh("df", "-k", "/data")
	free := freeMiB(df)
	if e != nil || free < 350 {
		return "", 0, errors.New("verify at least 350 MiB free on the TV")
	}
	if home && !stockFallback(a) {
		return "", 0, errors.New("restore stock Home before setting up a launcher")
	}
	if adbDeviceSerial(a) != normalizedSerial(info.Serial) {
		return "", 0, errors.New("TV changed; inspect again")
	}
	return key, free, nil
}

func registerPinCheck(m *http.ServeMux) {
	m.HandleFunc("POST /api/setup/check-builds", func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		var q struct {
			Address, Baseline   string
			Home, Player        bool
			Silo, YouTube, Pair bool
			Fresh               bool
		}
		if decodeBody(req, &q) != nil || (q.Baseline == "" && !q.Fresh) || (q.Baseline != "" && !q.Home && !q.Player) {
			writeErr(w, errors.New("select a saved build"))
			return
		}
		if !bench.TryLock() {
			writeErr(w, errAuditBusy)
			return
		}
		defer bench.Unlock()
		r := setupRequest{Address: q.Address, Baseline: q.Baseline}
		if q.Silo {
			if q.Pair {
				r.Silo = &setupSilo{}
			}
			r.Tiles = append(r.Tiles, "silo")
		}
		if q.YouTube {
			r.Tiles = append(r.Tiles, "electriceel")
		}
		if q.Home {
			r.Theme = &slateTheme{}
		}
		if q.Player {
			r.ChanMesh = &setupLiveTV{}
		}
		report := []string{}
		log := func(s string, args ...any) { report = append(report, strings.TrimSpace(fmt.Sprintf(s, args...))) }
		if q.Fresh {
			a, info, err := familyConnect(q.Address)
			if err != nil {
				writeErr(w, err)
				return
			}
			defer familyDisconnect(a)
			key, free, err := newBoxCheck(a, info, q.Home)
			if err != nil {
				writeErr(w, err)
				return
			}
			log("%s · Android %s · %d MiB free", info.Model, info.Android, free)
			log("Android setup complete · main profile verified")
			if q.Home {
				log("Stock Home available")
			}
			if q.Baseline != "" {
				r.Inspected = key
				if err := applySetupPins(a, r, info.Serial, true, log); err != nil {
					writeErr(w, err)
					return
				}
			}
			writeJSON(w, map[string]any{"lines": report, "inspected": key})
			return
		}
		box, e := householdRecord(q.Address)
		if e != nil {
			writeErr(w, e)
			return
		}
		a, e := connect(box.Address, func(string) {})
		if e != nil {
			writeErr(w, errors.New("TV unavailable"))
			return
		}
		e = applySetupPins(a, r, box.Serial, true, log)
		if e != nil {
			writeErr(w, e)
			return
		}
		writeJSON(w, report)
	})
}

func applySetupPins(a ADB, r setupRequest, serial string, preview bool, log logger) error {
	same := func() bool {
		if preview && r.Inspected != "" && serial != "" && a.target == normalizeTarget(r.Address) {
			if _, saved := boxByID(a.target); !saved {
				return adbDeviceSerial(a) == serial
			}
		}
		box, e := householdRecord(r.Address)
		return e == nil && serial != "" && box.Serial == serial && adbDeviceSerial(a) == serial
	}
	if !same() {
		return errors.New("verify household TV identity before using saved builds")
	}
	ledgerMu.Lock()
	p, err := readLedger()
	ledgerMu.Unlock()
	if err != nil {
		return errors.New("cannot read household builds")
	}
	builds, err := setupPins(p, r)
	if err != nil {
		return err
	}
	// Check both files and existing apps before installing either. A split
	// package, an unknown inventory or a different APK must never be replaced.
	inventory, err := a.sh("pm", "list", "packages", "-u", "--user", "0")
	if err != nil || !packageListHas(inventory, "android") {
		return errors.New("could not verify installed apps")
	}
	var missing []stagedBuild
	for _, want := range builds {
		b, e := inspectBuild(want.path)
		if e != nil || b.Digest != want.Digest || b.Package != want.Package || (want.Version != 0 && want.Version != b.Version) || verifiedSigner(want.path) == "" {
			return fmt.Errorf("check saved APK and signature for %s", want.Package)
		}
		if packageListHas(inventory, b.Package) {
			if b.Package == siloPackage {
				paths, err := a.sh("pm", "path", "--user", "0", b.Package)
				if err == nil && strings.Contains(strings.TrimSpace(paths), "\n") && installedVersionCode(a, b.Package) == b.Version {
					if r.Silo != nil {
						return errors.New("split Silo preserved; clear Silo pairing and keep the existing Home tile")
					}
					log("Silo build %d: matching version, split install preserved", b.Version)
					continue
				}
			}
			if _, hash := apkOnTV(a, b.Package); hash != b.Digest || installedVersionCode(a, b.Package) != b.Version {
				return fmt.Errorf("existing %s differs; use Fleet review instead", b.Package)
			}
			log("%s build %d: matches", pinName(b.Package), b.Version)
		} else {
			missing = append(missing, b)
		}
	}
	if !same() {
		return errors.New("TV identity changed")
	}
	if preview {
		for _, b := range missing {
			log("%s build %d: would install", pinName(b.Package), b.Version)
		}
		if r.Theme != nil && !stockFallback(a) {
			log("Stock Home fallback unavailable. Review before a launcher update.")
		}
		return nil
	}
	for _, b := range missing {
		if fileSHA256(b.path) != b.Digest || !same() {
			return errors.New("household build or TV changed")
		}
		out, e := a.run(3*time.Minute, "install", "-R", b.path)
		if e != nil || !strings.Contains(out, "Success") || !same() {
			return fmt.Errorf("cannot confirm fresh install of %s", b.Package)
		}
		if _, hash := apkOnTV(a, b.Package); hash != b.Digest || installedVersionCode(a, b.Package) != b.Version {
			return fmt.Errorf("verify household install of %s", b.Package)
		}
		log("  + Verified household %s build %d", b.Package, b.Version)
		if b.Package == matchLauncher {
			do := func(_ string, args ...string) error {
				if !same() {
					return errors.New("TV identity changed during onboarding")
				}
				out, err := a.sh(args...)
				if err != nil || strings.Contains(out, "Error") || strings.Contains(out, "Failure") {
					return errors.New("Android declined launcher setup")
				}
				return nil
			}
			if err := prepareQLauncher(a, matchLauncher, do, log); err != nil {
				return err
			}
			if err := forceHome(a, matchLauncher, do, false, "qlauncher", log); err != nil {
				return err
			}
		}
	}
	return nil
}

func pinName(pkg string) string {
	if pkg == siloPackage {
		return "Silo"
	}
	if pkg == portableApps["electriceel"] {
		return "YouTube"
	}
	if pkg == matchLauncher {
		return "QLauncher"
	}
	return "TumbleTV"
}

func confirmedPlayerPin(a ADB, key string) bool {
	ledgerMu.Lock()
	p, err := readLedger()
	ledgerMu.Unlock()
	if err != nil {
		return false
	}
	builds, e := setupPins(p, setupRequest{Baseline: key, ChanMesh: &setupLiveTV{}})
	if e != nil || len(builds) != 1 {
		return false
	}
	b := builds[0]
	_, hash := apkOnTV(a, b.Package)
	return hash == b.Digest && installedVersionCode(a, b.Package) == b.Version && fileSHA256(b.path) == hash && verifiedSigner(b.path) != ""
}

func verifySetupHome(a ADB, box BoxRecord, r setupRequest, log logger) error {
	if box.Serial == "" || adbDeviceSerial(a) != box.Serial {
		return errors.New("verify setup identity")
	}
	if !stockFallback(a) || !managedHomeRoute(a, resolvedHomePackage(a), matchLauncher) {
		return errors.New("review stock fallback and Home routing")
	}
	if foregroundPackage(a) != matchLauncher && localHold(a, "tv.vanilla.live") == "" && adbDeviceSerial(a) == box.Serial {
		foregroundHome(a)
	}
	g := goldenSpec{Theme: *r.Theme, Tiles: r.Tiles}
	for n := 0; n < 3; n++ {
		v, e := visibleLayout(a, box, g)
		if e == nil && layoutPass(v, r.Theme.Clock, true) {
			log("  + Verified Home route, stock fallback, 24 sp clock and %d visible apps", v.Visible)
			return nil
		}
		time.Sleep(2 * time.Second)
	}
	return errors.New("verify visible Home order and clock; no apps were removed")
}
