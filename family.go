package main

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"time"
)

// These boxes never enter the saved fleet or use the persistent ADB fallback.
var bench sync.Mutex

func verifiedTiviate(app CatalogApp, rel ghRelease, asset ghAsset, pkg, hash string) bool {
	return app.Repo == "Amitk2108/tiviate" && app.DirectURL == "" && !rel.Prerelease &&
		strings.HasPrefix(asset.URL, "https://github.com/Amitk2108/tiviate/releases/download/") &&
		pkg == "app.tiviate" && len(hash) == 64 && asset.Digest == "sha256:"+hash
}

type familyRequest struct {
	Design               *homeDesign
	Label                string
	Address, Fingerprint string
	Apps, Remove         []string
	Home                 bool
}

func familyAddress(raw string, boxes []BoxRecord) (string, error) {
	addr, err := netip.ParseAddrPort(normalizeTarget(raw))
	if err != nil || !addr.Addr().Is4() || !addr.Addr().IsPrivate() || addr.Port() == 0 {
		return "", errors.New("enter the private IPv4 address and connect port shown on the TV")
	}
	for _, b := range boxes {
		for _, s := range []string{b.Address, b.ID} {
			host, _, _ := net.SplitHostPort(normalizeTarget(s))
			if host == addr.Addr().String() {
				return "", errors.New("this address belongs to a saved TV; use a different address")
			}
		}
	}
	return addr.String(), nil
}

func familyIdentity(info BoxInfo, boxes []BoxRecord) (string, error) {
	serial := normalizedSerial(info.Serial)
	if !info.SetupDone || serial == "" || strings.ContainsAny(serial, "/\\") || serial == ".." {
		return "", errors.New("finish Android setup and use a TV with a verifiable serial")
	}
	for _, b := range boxes {
		if normalizedSerial(b.Serial) == serial {
			return "", errors.New("this TV belongs to the managed fleet")
		}
	}
	return fmt.Sprintf("%x", sha256.Sum256([]byte(info.Target+"\x00"+serial))), nil
}

func familyOptions(r familyRequest, info BoxInfo, s AppState) (ProvisionOpts, error) {
	var o ProvisionOpts
	key, err := familyIdentity(info, s.Boxes)
	if err != nil || key != r.Fingerprint {
		return o, errors.New("TV identity changed; inspect again")
	}
	if _, err := familyAddress(info.Target, s.Boxes); err != nil {
		return o, err
	}
	on := map[string]bool{}
	for _, p := range info.Debloat {
		on[p.Package] = true
	}
	for _, pkg := range info.UserApps {
		on[pkg] = true
	}
	for _, pkg := range info.bundleIDs {
		on[pkg] = true
	}
	keep, err := sweepKeep(r.Apps, s.Catalog)
	if err != nil {
		return o, err
	}
	if err := checkSweep(classifySweep(info, on, keep), r.Remove); err != nil {
		return o, err
	}
	if !selectionFrom(r.Apps, r.Home, s.Catalog) {
		return o, errors.New("select supported recipient apps")
	}
	for _, id := range r.Apps {
		if !slices.ContainsFunc(s.Catalog, func(a CatalogApp) bool { return a.ID == id && a.Enabled }) {
			return o, errors.New("selected app unavailable")
		}
	}
	if r.Home {
		if !slices.Contains(r.Apps, "qlauncher") {
			return o, errors.New("select QLauncher first")
		}
		o.SetLauncher = "qlauncher"
	}
	o.Remove = r.Remove
	o.InstallApps = r.Apps
	return o, nil
}

func familyConnect(raw string) (ADB, BoxInfo, error) {
	addr, err := familyAddress(raw, loadState().Boxes)
	if err != nil {
		return ADB{}, BoxInfo{}, err
	}
	a := ADB{path: findADB()}
	if a.path == "" {
		return ADB{}, BoxInfo{}, errors.New("ADB is not installed")
	}
	out, err := adbConnect(a, addr)
	if err != nil || adbConnectFailed(out) {
		return ADB{}, BoxInfo{}, errors.New("check pairing and the wireless debugging connect port")
	}
	a.target = addr
	info, err := inspect(a)
	if err != nil {
		familyDisconnect(a)
		return ADB{}, BoxInfo{}, errors.New("approve debugging on the TV, then inspect again")
	}
	return a, info, nil
}
func familyDisconnect(a ADB) { _, _ = (ADB{path: a.path}).run(10*time.Second, "disconnect", a.target) }

// A handoff is a local inventory comparison, never a sign-in test.
type handoffSummary struct {
	Missing        []string
	Home, Fallback bool
	Factory        int
	Free           int64
}

func handoffReport(saved recipient, catalog []CatalogApp, on map[string]bool, home, fallback bool, factory int, free int64) handoffSummary {
	report := handoffSummary{Missing: []string{}, Home: !saved.Home || home, Fallback: fallback, Factory: factory, Free: free}
	for _, id := range saved.Apps {
		pkg := tilePackage(id, catalog)
		if pkg == "" || !on[pkg] {
			report.Missing = append(report.Missing, id)
		}
	}
	return report
}

func registerFamily(mux *http.ServeMux) {
	registerRecipients(mux)
	registerRemote(mux)
	mux.HandleFunc("POST /api/family/pair", func(w http.ResponseWriter, r *http.Request) {
		var req struct{ Pair, Code string }
		if err := decodeBody(r, &req); err != nil {
			writeErr(w, err)
			return
		}
		addr, err := familyAddress(req.Pair, loadState().Boxes)
		if err != nil || !strings.Contains(req.Pair, ":") || len(req.Code) != 6 || strings.Trim(req.Code, "0123456789") != "" {
			writeErr(w, errors.New("use the pairing port of a new local TV and its temporary code"))
			return
		}
		if !bench.TryLock() {
			writeErr(w, errors.New("family setup is busy"))
			return
		}
		defer bench.Unlock()
		a := ADB{path: findADB()}
		out, err := a.run(30*time.Second, "pair", addr, req.Code)
		if err != nil || !strings.Contains(out, "Successfully paired") {
			writeErr(w, errors.New("pairing failed; check the TV"))
			return
		}
		writeJSON(w, true)
	})
	mux.HandleFunc("POST /api/family/inspect", func(w http.ResponseWriter, r *http.Request) {
		var req familyRequest
		if err := decodeBody(r, &req); err != nil {
			writeErr(w, err)
			return
		}
		if !bench.TryLock() {
			writeErr(w, errors.New("family setup is busy"))
			return
		}
		defer bench.Unlock()
		a, info, err := familyConnect(req.Address)
		if err != nil {
			writeErr(w, err)
			return
		}
		defer familyDisconnect(a)
		key, err := familyIdentity(info, loadState().Boxes)
		if err != nil {
			writeErr(w, err)
			return
		}
		on, err := sweepEnabled(a)
		if err != nil {
			writeErr(w, err)
			return
		}
		list := classifySweep(info, on, nil)
		stateMu.Lock()
		book, bookErr := readBook()
		stateMu.Unlock()
		if bookErr != nil {
			writeErr(w, bookErr)
			return
		}
		df, _ := a.sh("df", "-k", "/data")
		known := book.Devices[recipientKey(info.Serial)]
		var handoff *handoffSummary
		if len(known.Apps) > 0 {
			catalog := loadState().Catalog
			keep, e := sweepKeep(known.Apps, catalog)
			if e != nil {
				writeErr(w, errors.New("review changed recipient catalog"))
				return
			}
			route := managedHomeRoute(a, resolvedHomePackage(a), matchLauncher)
			result := handoffReport(known, catalog, on, route, stockFallback(a), len(classifySweep(info, on, keep).Default), freeMiB(df))
			handoff = &result
		}
		if adbDeviceSerial(a) != normalizedSerial(info.Serial) {
			writeErr(w, errors.New("TV identity changed during inspection"))
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, map[string]any{"model": info.Model, "android": info.Android, "fingerprint": key, "sweep": list, "free": freeMiB(df), "known": known, "handoff": handoff})
	})
	mux.HandleFunc("POST /api/family/apply", func(w http.ResponseWriter, r *http.Request) {
		var req familyRequest
		if err := decodeBody(r, &req); err != nil {
			writeErr(w, err)
			return
		}
		if !bench.TryLock() {
			writeErr(w, errors.New("family setup is busy"))
			return
		}
		opJSON(w, startOperation("family-setup", func(log logger) error {
			defer bench.Unlock()
			a, info, err := familyConnect(req.Address)
			if err != nil {
				return err
			}
			defer familyDisconnect(a)
			o, err := familyOptions(req, info, loadState())
			if err != nil {
				return err
			}
			if req.Design != nil {
				if err := freshLayout(req, a); err != nil {
					return err
				}
			}
			if hold := localHold(a, "tv.vanilla.live"); hold != "" {
				return errors.New(hold)
			}
			if foregroundPackage(a) == "app.tiviate" {
				return errors.New("return to Home first")
			}
			df, _ := a.sh("df", "-k", "/data")
			free := freeMiB(df)
			if slices.Contains(req.Apps, "cannoli") && !gamingReady(info.SDK, info.ABI, free) {
				return errors.New("Cannoli needs Android 9+, ARM and 1.5 GiB free")
			}
			if free < 350 {
				return errors.New("verify at least 350 MiB free before setup")
			}
			keep, err := sweepKeep(req.Apps, loadState().Catalog)
			if err != nil {
				return err
			}
			on, err := sweepEnabled(a)
			if err != nil {
				return err
			}
			if err := checkSweep(classifySweep(info, on, keep), req.Remove); err != nil {
				return err
			}
			o.Remove = nil // Clean only after installing and verifying the replacements.
			if adbDeviceSerial(a) != normalizedSerial(info.Serial) {
				return errors.New("TV identity changed before provisioning")
			}
			if err := recordRecipient(info, req, "Needs verification", free); err != nil {
				return err
			}
			log("Identity verified. Local package backup, factory cleanup and apps only. No account sync.")
			if err := provisionConnected(a, info, o, true, func(string, ...any) {}); err != nil {
				return warningErr("Setup incomplete. Check installed apps and Home on the TV before handoff.")
			}
			enabled, e := sweepEnabled(a)
			if e != nil || adbDeviceSerial(a) != normalizedSerial(info.Serial) {
				return warningErr("Check the main TV profile and identity before handoff.")
			}
			for _, id := range req.Apps {
				app, ok := catalogAppByID(id)
				if !ok || app.PackageName == "" || !enabled[app.PackageName] {
					return warningErr("Check app installation on the TV.")
				}
				if present, e := packageInstalledForUser(a, app.PackageName); e != nil || !present {
					return warningErr("App verification incomplete: " + id)
				}
				log("Verified: %s", id)
			}
			if req.Home {
				if !managedHomeRoute(a, resolvedHomePackage(a), matchLauncher) || !stockFallback(a) {
					return warningErr("Check QLauncher and stock fallback before cleanup.")
				}
			}
			status, err := finishSweep(a, info, keep, req.Remove, log)
			if err != nil {
				return warningErr(err.Error())
			}
			df, _ = a.sh("df", "-k", "/data")
			if free = freeMiB(df); free < 0 {
				return warningErr("Check storage before handoff.")
			}
			if req.Design != nil {
				if adbDeviceSerial(a) != info.Serial || localHold(a, "tv.vanilla.live") != "" {
					return warningErr("Check identity and playback before opening the layout.")
				}
				if err := stageLayout(a, *req.Design); err != nil {
					return warningErr("Apps prepared. Layout not confirmed: " + err.Error())
				}
				if req.Design.Player == "tumbletv" && slices.Contains(req.Design.Order, "tumbletv") {
					if err := sendPlayerStyle(a, req.Design.Palette, req.Design.Accent, false); err != nil {
						log("TumbleTV colors unconfirmed. Use the in-app appearance picker.")
					} else {
						log("TumbleTV accepted the palette.")
					}
				}
				status = "Confirm layout on TV"
				log("Review the new layout in QLauncher. Finish import and check Home on the TV.")
			}
			if err := recordRecipient(info, req, status, free); err != nil {
				return err
			}
			log("%d apps verified · %d MiB free. Test Home, revoke debugging and let the recipient sign in.", len(req.Apps), free)
			return nil
		}))
	})
}
