package main

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
)

// Only local verification state, never instructions to replay an installation.
type finishReview struct {
	Restart     bool `json:"restart"`
	Before      int  `json:"before,omitempty"`
	Tunnel      bool `json:"tunnel"`
	Silo        bool `json:"silo"`
	HomeChecked bool `json:"homeChecked"`
}

func bootCount(a ADB) int {
	s, e := a.sh("settings", "get", "global", "boot_count")
	n, err := strconv.Atoi(s)
	if e != nil || err != nil || n < 1 {
		return 0
	}
	return n
}

func confirmSiloPicker(serial string) error {
	setupMu.Lock()
	defer setupMu.Unlock()
	all, err := loadSetups()
	if err != nil {
		return err
	}
	k := setupKey(serial)
	s := all[k]
	if !s.SiloPending {
		return nil
	}
	s.SiloPending = false
	all[k] = s
	return writeSetups(all)
}

func finishHomeReview(s *savedSetup) {
	if s.Review != nil && s.Review.Silo {
		s.Review.HomeChecked = true
	} else {
		s.Review = nil
	}
}

func homeObstruction(power string, foreground string) string {
	switch {
	case strings.Contains(power, "mWakefulness=Dreaming"):
		return "The screensaver is covering Home. Press Home on the remote, then verify again."
	case strings.Contains(power, "mWakefulness=Asleep"), strings.Contains(power, "mWakefulness=Dozing"):
		return "The TV is asleep. Wake it and leave QLauncher visible, then verify again."
	case foreground != matchLauncher:
		return "QLauncher is not in front. Return to Home when ready, then verify again."
	}
	return ""
}

func checkSavedHome(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	var q struct{ Address string }
	if decodeBody(r, &q) != nil || q.Address == "" {
		writeErr(w, errors.New("select a saved TV"))
		return
	}
	if !rolloutLock.TryLock() {
		writeErr(w, errAuditBusy)
		return
	}
	defer rolloutLock.Unlock()
	if !bench.TryLock() {
		writeErr(w, errAuditBusy)
		return
	}
	defer bench.Unlock()
	b, err := householdRecord(q.Address)
	if err != nil {
		writeErr(w, err)
		return
	}
	setupMu.Lock()
	all, err := loadSetups()
	setupMu.Unlock()
	s := all[setupKey(b.Serial)]
	if err != nil || s.Theme == nil || !s.Theme.valid() || len(s.Tiles) == 0 {
		writeErr(w, errors.New("no verified layout saved for this TV"))
		return
	}
	a, err := connect(b.Address, func(string) {})
	if err != nil || adbDeviceSerial(a) != b.Serial {
		writeErr(w, errors.New("TV unavailable or identity changed"))
		return
	}
	b.Address = a.target
	lines := []string{}
	if v := s.Review; v != nil {
		if v.Restart {
			done, e := a.sh("getprop", "sys.boot_completed")
			if e != nil || done != "1" {
				writeErr(w, errors.New("wait for Android startup to finish"))
				return
			}
			if v.Before > 0 {
				if bootCount(a) <= v.Before {
					writeErr(w, errors.New("restart not confirmed; restart the TV and check again"))
					return
				}
				lines = append(lines, "Restart confirmed")
			} else {
				lines = append(lines, "Android is running. Restart history unavailable.")
			}
		}
		if v.Tunnel {
			if !tunnelUp(a) {
				writeErr(w, errors.New("VPN interface not visible; check the TV before continuing"))
				return
			}
			lines = append(lines, "VPN interface present")
		}
	}
	if !stockFallback(a) || !managedHomeRoute(a, resolvedHomePackage(a), matchLauncher) {
		writeErr(w, errors.New("check Home routing and stock fallback"))
		return
	}
	power, _ := a.sh("dumpsys", "power")
	if reason := homeObstruction(power, foregroundPackage(a)); reason != "" {
		writeErr(w, errors.New(reason))
		return
	}
	evidence, err := visibleLayout(a, b, goldenSpec{Theme: *s.Theme, Tiles: s.Tiles})
	if err != nil {
		writeErr(w, errors.New("Home could not be read. Leave the full row visible and verify again."))
		return
	}
	if !layoutPass(evidence, s.Theme.Clock, true) {
		size := "not detected"
		if evidence.ClockSize != 0 {
			size = strconv.Itoa(evidence.ClockSize) + " sp"
		}
		writeErr(w, errors.New("Clock: "+evidence.Clock+" ("+size+"). Row: "+evidence.Row+" · "+strconv.Itoa(evidence.Visible)+" of "+strconv.Itoa(evidence.Expected)+" visible."))
		return
	}
	lines = append(lines, "Home route and fallback verified", "24 sp clock on the "+s.Theme.Clock+" · "+strconv.Itoa(evidence.Visible)+" apps in saved order")
	if s.Review != nil {
		setupMu.Lock()
		current, e := loadSetups()
		k := setupKey(b.Serial)
		rec := current[k]
		if e == nil && rec.UpdatedAt == s.UpdatedAt && rec.Review != nil && *rec.Review == *s.Review {
			finishHomeReview(&rec)
			current[k] = rec
			e = writeSetups(current)
		} else {
			e = errors.New("saved setup changed; reload before checking again")
		}
		setupMu.Unlock()
		if e != nil {
			writeErr(w, e)
			return
		}
		if rec.Review != nil {
			lines = append(lines, "Silo still needs setup. Review the server and apply Silo only.")
		}
	}
	writeJSON(w, lines)
}
