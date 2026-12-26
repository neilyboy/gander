package main

import (
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
)

type homeEvidence struct {
	Clock, Row        string
	Visible, Expected int
	ClockSize         int
}

// Keep the UI hierarchy local. Only launcher test tags and geometry count.
func measureHome(nodes []uiNode, side string, packages []string) homeEvidence {
	out := homeEvidence{Clock: "Not visible", Row: "Not visible", Expected: len(packages)}
	type card struct {
		x, y int
		pkg  string
	}
	var cards []card
	width, height, cx, cy, clocks := 0, 0, 0, 0, 0
	for _, n := range nodes {
		if n.Package != matchLauncher || n.Password {
			continue
		}
		m := boundsRe.FindStringSubmatch(n.Bounds)
		if len(m) != 5 {
			continue
		}
		l, _ := strconv.Atoi(m[1])
		top, _ := strconv.Atoi(m[2])
		r, _ := strconv.Atoi(m[3])
		bottom, _ := strconv.Atoi(m[4])
		if r <= l || bottom <= top {
			continue
		}
		if l == 0 && top == 0 && r > width {
			width, height = r, bottom
		}
		x, y := (l+r)/2, (top+bottom)/2
		id := strings.TrimPrefix(n.ID, matchLauncher+":id/")
		if raw, ok := strings.CutPrefix(id, "status_bar_gander_"); ok {
			if sp, err := strconv.Atoi(raw); err == nil && sp >= 16 && sp <= 64 {
				out.ClockSize = sp
			}
		}
		if id == "clock" {
			cx, cy = x, y
			clocks++
		}
		if key, ok := strings.CutPrefix(id, "card_"); ok && key != "title" {
			pkg, _, valid := strings.Cut(strings.TrimPrefix(key, "app:"), "/")
			if !valid || !strings.HasPrefix(key, "app:") {
				pkg = ""
			}
			cards = append(cards, card{x, y, pkg})
		}
	}
	out.Visible = len(cards)
	if width <= height || height <= 0 {
		return out
	}
	if clocks == 1 && cy < height/3 {
		switch {
		case cx < width/3:
			out.Clock = "Left"
		case cx > width*2/3:
			out.Clock = "Right"
		default:
			out.Clock = "Check position"
		}
		if strings.EqualFold(side, out.Clock) {
			out.Clock += " · matches"
		} else {
			out.Clock += " · review"
		}
	}
	if len(cards) == 0 {
		return out
	}
	if len(cards) < len(packages) {
		out.Row = "Partially visible"
		return out
	}
	if len(cards) != len(packages) {
		out.Row = "Extra cards"
		return out
	}
	slices.SortFunc(cards, func(a, b card) int { return a.x - b.x })
	for i, c := range cards {
		if c.pkg == "" || c.pkg != packages[i] || c.x >= width || c.y >= height || c.y < height/2 || c.y > cards[0].y+height/12 || c.y < cards[0].y-height/12 || (i > 0 && cards[i-1].x == c.x) {
			out.Row = "Review order or position"
			return out
		}
	}
	out.Row = "Matches"
	return out
}

func layoutPass(v homeEvidence, side string, requireSize bool) bool {
	return v.Expected > 0 && v.Visible == v.Expected && v.Row == "Matches" && strings.EqualFold(v.Clock, side+" · matches") && (!requireSize || v.ClockSize == 24)
}

func visibleLayout(a ADB, b BoxRecord, g goldenSpec) (homeEvidence, error) {
	var zero homeEvidence
	packages := make([]string, 0, len(g.Tiles))
	for _, id := range g.Tiles {
		pkg, custom := strings.CutPrefix(id, "pkg:")
		if !custom {
			app, _ := catalogAppByID(id)
			pkg = app.PackageName
		}
		if !packageName.MatchString(pkg) {
			return zero, errors.New("Review app catalog")
		}
		packages = append(packages, pkg)
	}
	if b.Serial == "" || foregroundPackage(a) != matchLauncher || adbDeviceSerial(a) != b.Serial {
		return zero, errors.New("Screen or identity changed")
	}
	nodes, err := dumpUINodes(a)
	current, e := householdRecord(b.Address)
	if err != nil || e != nil || current.Serial != b.Serial || adbDeviceSerial(a) != b.Serial || foregroundPackage(a) != matchLauncher {
		return zero, errors.New("Cannot confirm visible Home. Try again.")
	}
	return measureHome(nodes, g.Theme.Clock, packages), nil
}

func registerLiveHome(m *http.ServeMux) {
	m.HandleFunc("POST /api/live-home", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		var q struct{ Key, Address string }
		if decodeBody(r, &q) != nil || q.Key == "" {
			writeErr(w, errors.New("Choose a saved TV"))
			return
		}
		if !rolloutLock.TryLock() {
			writeErr(w, errors.New("Deployment busy"))
			return
		}
		defer rolloutLock.Unlock()
		if !bench.TryLock() {
			writeErr(w, errAuditBusy)
			return
		}
		defer bench.Unlock()
		ledgerMu.Lock()
		p, e := readLedger()
		ledgerMu.Unlock()
		g := p.Golden
		if e != nil || g == nil || g.Key != q.Key || !validBundle(*g) {
			writeErr(w, errors.New("Refresh the household baseline"))
			return
		}
		b, e := householdRecord(q.Address)
		if e != nil {
			writeErr(w, e)
			return
		}
		a := ADB{path: findADB(), target: normalizeTarget(b.Address)}
		if a.path == "" {
			writeErr(w, errors.New("Platform tools unavailable"))
			return
		}
		if state, _ := a.run(4*time.Second, "get-state"); strings.TrimSpace(state) != "device" {
			_, _ = ADB{path: a.path}.run(6*time.Second, "connect", a.target)
		}
		if adbDeviceSerial(a) != b.Serial {
			writeErr(w, errors.New("Offline or identity not confirmed"))
			return
		}
		if foregroundPackage(a) != matchLauncher {
			writeErr(w, errors.New("Home is not visible. No wake or input sent."))
			return
		}
		_, hash := apkOnTV(a, matchLauncher)
		allowed := hash == g.Launcher
		if job := activePilot(p); job != nil && job.PilotApp == "gander-launcher" && job.PilotKey == g.Key && hash == job.Digest {
			for _, target := range job.Targets {
				if target.Serial == b.Serial && target.Attempts > 0 {
					allowed = true
				}
			}
		}
		if !allowed {
			writeErr(w, errors.New("Launcher differs from the saved build"))
			return
		}
		v, err := visibleLayout(a, b, *g)
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, v)
	})
}
