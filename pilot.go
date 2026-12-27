package main

import (
	"errors"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"
)

const playerRepo = "neilyboy/tumbletv"

var candidateTag = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+-rc\.[0-9]+$`)

func candidateAsset(rel ghRelease) (ghAsset, error) {
	name := "TumbleTV-" + rel.Tag + ".apk"
	url := "https://github.com/" + playerRepo + "/releases/download/" + rel.Tag + "/" + name
	if rel.Prerelease && candidateTag.MatchString(rel.Tag) {
		for _, a := range rel.Assets {
			if a.Name == name && a.URL == url && strings.HasPrefix(a.Digest, "sha256:") && digestPattern.MatchString(strings.TrimPrefix(a.Digest, "sha256:")) {
				return a, nil
			}
		}
	}
	return ghAsset{}, errors.New("No verified TumbleTV candidate asset")
}

func retryPilot(j *fleetJob, id, box string, now time.Time) error {
	if j != nil && j.PilotKey != "" && j.ID == id && j.Independent && j.Guard && j.Status == "queued" && !now.Before(j.Start) {
		for i := range j.Targets {
			t := &j.Targets[i]
			if t.ID == box && t.State == "waiting" && t.Attempts > 0 && (!j.Canary || i == 0) && t.Next.After(now) {
				t.Next = now
				return nil
			}
		}
	}
	return errors.New("Retry unavailable; refresh the plan")
}

func activePilot(p planState) *fleetJob {
	for i := range p.Jobs {
		j := &p.Jobs[i]
		if j.PilotKey != "" && !terminal(j.Status) {
			return j
		}
	}
	return nil
}

func registerPilot(m *http.ServeMux) {
	m.HandleFunc("GET /api/player-pilot", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		ledgerMu.Lock()
		p, err := readLedger()
		ledgerMu.Unlock()
		if err != nil {
			writeErr(w, errors.New("Pilot history unavailable"))
			return
		}
		if j := activePilot(p); j != nil && len(j.Targets) > 0 {
			writeJSON(w, map[string]string{"Title": j.Title, "Status": j.Status, "Note": j.Targets[0].Note})
			return
		}
		writeJSON(w, nil)
	})
	m.HandleFunc("POST /api/player-candidate", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		var req struct {
			Key, Digest, Action string
			Revision            int64
			Boxes               []string
		}
		if decodeBody(r, &req) != nil || req.Key == "" || (req.Action != "check" && req.Action != "pilot") {
			writeErr(w, errors.New("Choose a release action"))
			return
		}
		ledgerMu.Lock()
		p, err := readLedger()
		ledgerMu.Unlock()
		g := p.Golden
		app, ok := catalogAppByID("tumbletv")
		if err != nil || g == nil || g.Key != req.Key || !ok || !app.Enabled || app.PackageName != "tv.vanilla.live" || !strings.EqualFold(app.Repo, playerRepo) || app.DirectURL != "" {
			writeErr(w, errors.New("Current baseline and managed TumbleTV catalog required"))
			return
		}
		rel, err := latestGitHubRelease(playerRepo, true)
		if err != nil {
			writeErr(w, errors.New("Cannot check GitHub releases right now"))
			return
		}
		a, err := candidateAsset(rel)
		if err != nil {
			writeErr(w, err)
			return
		}
		digest := strings.TrimPrefix(a.Digest, "sha256:")
		if req.Action == "check" {
			writeJSON(w, map[string]string{"Tag": rel.Tag, "Digest": digest})
			return
		}
		if digest != req.Digest || digest == g.Digest || len(req.Boxes) < 2 || req.Boxes[0] != g.Reference {
			writeErr(w, errors.New("Check the release and reference TV again"))
			return
		}
		dir, err := os.MkdirTemp(dataDir, "pilot-")
		if err != nil {
			writeErr(w, errors.New("Check storage"))
			return
		}
		defer os.RemoveAll(dir)
		path, err := downloadFile(a.URL, dir)
		if err != nil || fileSHA256(path) != digest {
			writeErr(w, errors.New("Release download or checksum failed"))
			return
		}
		build, err := inspectBuild(path)
		if err != nil || build.Digest != digest || build.Package != "tv.vanilla.live" || build.Version <= g.Version {
			writeErr(w, errors.New("Not a newer verified TumbleTV APK"))
			return
		}
		if err = retainAPK(build); err != nil {
			writeErr(w, errors.New("Cannot retain this build; check library space"))
			return
		}
		s := loadState()
		for _, id := range req.Boxes {
			saved, found := boxByID(id)
			b, e := householdRecord(saved.Address)
			if !found || e != nil || b.ID != id || b.Serial != saved.Serial {
				writeErr(w, errors.New("Review household membership"))
				return
			}
		}
		err = editLedger(func(p *planState) error {
			if activePilot(*p) != nil || p.Golden == nil || p.Golden.Key != req.Key || len(req.Boxes) != len(s.Boxes) || len(p.Jobs) >= 200 {
				return errors.New("Review baseline, fleet and job capacity")
			}
			j, e := planJob(p, planRequest{Mode: "apk", Revision: req.Revision, Boxes: req.Boxes, Guard: true, Independent: true, Canary: true, Digest: digest}, s, time.Now())
			if e != nil {
				return e
			}
			j.PilotKey = req.Key
			j.Title = "TumbleTV " + rel.Tag + " · Reference first"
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

func recheckPilot(id string) error {
	ledgerMu.Lock()
	p, err := readLedger()
	ledgerMu.Unlock()
	if err != nil {
		return errors.New("Cannot read fleet plans")
	}
	for _, j := range p.Jobs {
		if j.ID != id || j.PilotKey == "" {
			continue
		}
		if j.Status != "review" || len(j.Targets) < 2 || p.Golden == nil || p.Golden.Key != j.PilotKey {
			return errors.New("Pilot or baseline changed")
		}
		t := j.Targets[0]
		b, ok := boxByID(t.ID)
		if !ok || b.Serial != t.Serial || t.ID != p.Golden.Reference || t.State != "done" {
			return errors.New("Reference TV changed")
		}
		result, e := inspectWithApp(b.Address, j.PilotKey, t.Serial, j.PilotApp, j.Digest)
		report, ok := result.(baselineReport)
		if e != nil || !ok || !pilotMatches(report) || (j.PilotApp != "" && report.Apps[j.PilotApp] != "Exact") {
			return errors.New("Cannot confirm reference build and configuration; check the TV and retry")
		}
		if j.PilotApp == "gander-launcher" {
			if !bench.TryLock() {
				return errAuditBusy
			}
			defer bench.Unlock()
			a := ADB{path: findADB(), target: normalizeTarget(b.Address)}
			if adbDeviceSerial(a) != t.Serial {
				return errors.New("Check reference identity")
			}
			if state, _ := checkNewHome(a, b, *p.Golden); state != "done" {
				return errors.New("Show the verified reference Home screen before approving")
			}
		}
	}
	return nil
}
func pilotMatches(v baselineReport) bool {
	if v.Home != "Configured" || v.Layout != "Matches" || len(v.Extras) > 0 || v.Apps["tumbletv"] != "Exact" || v.Apps["gander-launcher"] != "Exact" {
		return false
	}
	for id, status := range v.Apps {
		if status != "Exact" && status != "Available" && !(id == "silo" && status == "Same version · split") {
			return false
		}
	}
	return true
}

func runPlayerPilot(j fleetJob, box BoxRecord, b stagedBuild) (string, string) {
	ledgerMu.Lock()
	p, err := readLedger()
	ledgerMu.Unlock()
	if err != nil || p.Golden == nil || p.Golden.Key != j.PilotKey || len(j.Targets) < 2 || j.Targets[0].ID != p.Golden.Reference || b.Version <= p.Golden.Version {
		return "failed", "Baseline changed; review pilot"
	}
	current, e := householdRecord(box.Address)
	if e != nil || current.Serial != box.Serial {
		return "failed", "Household identity changed"
	}
	state, note := playerUpdate(box, b, j.ID, true)
	if state != "done" {
		return state, note
	}
	result, e := inspectWithPlayer(box.Address, j.PilotKey, box.Serial, b.Digest)
	if e != nil {
		return "waiting", "Recheck installed build and configuration"
	}
	report, ok := result.(baselineReport)
	if !ok || !pilotMatches(report) {
		return "failed", "Review installed player, Home, saved layout and factory extras"
	}
	return "done", "Player checksum, Home, saved layout and extras verified"
}
func promotePlayer(p *planState, j fleetJob) {
	if j.PilotKey == "" || j.Canary || j.Status != "done" || p.Golden == nil || p.Golden.Key != j.PilotKey || len(j.Targets) < 2 || j.Targets[0].ID != p.Golden.Reference {
		return
	}
	for _, t := range j.Targets {
		if t.State != "done" {
			return
		}
	}
	b := p.Builds[j.Digest]
	if j.PilotApp != "" {
		if !eligibleApp(j.PilotApp) || b.Package != portableApps[j.PilotApp] || b.Digest != j.Digest || p.Golden.Bundle[j.PilotApp] == "" || fileSHA256(bundlePath(j.Digest)) != j.Digest {
			return
		}
		p.Golden.Bundle[j.PilotApp] = j.Digest
		if j.PilotApp == "gander-launcher" {
			p.Golden.Launcher = j.Digest
		}
		p.Golden.Key = randHex(16)
		return
	}
	if b.Digest != j.Digest || b.Package != "tv.vanilla.live" || b.Version <= p.Golden.Version {
		return
	}
	p.Golden.Digest = b.Digest
	p.Golden.Version = b.Version
	p.Golden.Key = randHex(16)
}
