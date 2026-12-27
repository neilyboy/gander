package main

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

// Keep the durable ledger separate from credentials. Never store raw ADB output.
type planState struct {
	Golden   *goldenSpec `json:",omitempty"`
	Profiles map[string][]string
	Builds   map[string]stagedBuild
	Jobs     []fleetJob
}
type fleetJob struct {
	PilotApp                                 string `json:",omitempty"`
	PilotKey                                 string `json:",omitempty"`
	RetireLegacy                             bool   `json:",omitempty"`
	MatchHome, CleanExtras, Interrupt        bool
	Golden                                   *goldenSpec `json:",omitempty"`
	Independent                              bool
	ID, Mode, Title, Digest, Catalog, Status string
	Start, Until                             time.Time
	Guard, Canary                            bool
	Targets                                  []jobTarget
}
type jobTarget struct {
	HomeRow                 bool `json:",omitempty"`
	TrimAttempted           bool
	Mapping                 string `json:",omitempty"`
	ID, Serial, State, Note string
	Apps                    []string
	Next                    time.Time
	Attempts                int
}
type planRequest struct {
	ReviewID                               string
	Independent                            bool
	Action, ID, Title, Mode, Digest, Token string
	Revision                               int64
	Apps, Boxes                            []string
	Overrides                              map[string][]string
	Start, Until                           time.Time
	Guard, Canary                          bool
}
type meshStatus struct {
	relay    *relayReading
	Scoped   bool
	Clock    bool
	Shared   bool
	Activity string
	Streams  int
	Version  uint64
	Checks   map[string]struct {
		At               time.Time
		Version, Catalog uint64
	}
	Watching bool
}

var ledgerMu sync.Mutex
var digestPattern = regexp.MustCompile("^[0-9a-f]{64}$")

func ledgerPath() string {
	if os.Getenv("GANDER_PREVIEW") == "1" {
		return filepath.Join(dataDir, "preview-ledger.json")
	}
	return filepath.Join(dataDir, "fleet-ledger.json")
}
func libraryPath(hash string) string { return filepath.Join(dataDir, "library", hash+".apk") }
func readLedger() (planState, error) {
	p := planState{Profiles: map[string][]string{}, Builds: map[string]stagedBuild{}, Jobs: []fleetJob{}}
	raw, err := os.ReadFile(ledgerPath())
	if os.IsNotExist(err) {
		return p, nil
	}
	if err != nil || json.Unmarshal(raw, &p) != nil || p.Profiles == nil || p.Builds == nil {
		return p, errors.New("cannot read deployment ledger; restore backup")
	}
	return p, nil
}
func editLedger(fn func(*planState) error) error {
	return editPlan(false, fn)
}

// Approval holds the history snapshot through the atomic ledger rename.
// Always acquire ledger before history. No TV calls are made under these locks.
func editPlan(approval bool, fn func(*planState) error) error {
	ledgerMu.Lock()
	defer ledgerMu.Unlock()
	if approval {
		historyMu.Lock()
		defer historyMu.Unlock()
	}
	p, err := readLedger()
	if err != nil {
		return err
	}
	if err = fn(&p); err != nil {
		return err
	}
	data, err := json.Marshal(p)
	if err != nil {
		return err
	}
	path := ledgerPath()
	if err = os.WriteFile(path+".new", data, 0600); err != nil {
		return err
	}
	return os.Rename(path+".new", path)
}
func saveBuild(token string) error {
	b, ok := takeBuild(token)
	if !ok {
		return errors.New("upload expired")
	}
	defer os.Remove(b.path)
	return retainAPK(b)
}
func retainAPK(b stagedBuild) error {
	dest := libraryPath(b.Digest)
	if err := os.MkdirAll(filepath.Dir(dest), 0700); err != nil {
		return err
	}
	in, err := os.Open(b.path)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp, err := os.CreateTemp(filepath.Dir(dest), "incoming-")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = io.Copy(tmp, in)
	if tmp.Close() != nil || err != nil || fileSHA256(tmp.Name()) != b.Digest {
		return errors.New("copy verification failed")
	}
	b.Token = ""
	return editLedger(func(p *planState) error {
		if _, exists := p.Builds[b.Digest]; !exists && len(p.Builds) >= 30 {
			return errors.New("remove an unused build first (30 build limit)")
		}
		if err := os.Rename(tmp.Name(), dest); err != nil {
			return err
		}
		p.Builds[b.Digest] = b
		return nil
	})
}
func catalogStamp(s AppState) string {
	// Package discovery during an install may populate an empty package name.
	list := slices.Clone(s.Catalog)
	for i := range list {
		list[i].PackageName = ""
	}
	raw, _ := json.Marshal(list)
	return fmt.Sprintf("%x", sha256.Sum256(raw))
}
func planJob(p *planState, r planRequest, s AppState, now time.Time) (fleetJob, error) {
	return planForPackage(p, r, s, now, "tv.vanilla.live")
}
func planForPackage(p *planState, r planRequest, s AppState, now time.Time, pkg string) (fleetJob, error) {
	j := fleetJob{ID: randHex(12), Mode: r.Mode, Start: r.Start, Until: r.Until, Status: "queued", Guard: r.Guard, Canary: r.Canary, Digest: r.Digest, Catalog: catalogStamp(s)}
	if j.Start.IsZero() {
		j.Start = now
	}
	if j.Until.IsZero() {
		j.Until = j.Start.Add(24 * time.Hour)
	}
	if j.Start.Before(now.Add(-2*time.Minute)) || !j.Until.After(j.Start) || !j.Until.After(now) || j.Until.Sub(j.Start) > 7*24*time.Hour || j.Start.After(now.Add(90*24*time.Hour)) {
		return j, errors.New("choose a future window of up to seven days within 90 days")
	}
	q := rollout{Boxes: r.Boxes, Revision: r.Revision, Mode: "apk", Token: "selection"}
	boxes, err := q.validate(s)
	if err != nil {
		return j, err
	}
	if r.Independent {
		if pkg == "" || r.Mode != "apk" || p.Builds[r.Digest].Package != pkg || !r.Guard {
			return j, errors.New("independent updates require a saved TumbleTV build and playback checks")
		}
		for _, box := range boxes {
			user := chanmeshUsernameForBox(box, s.ChanMesh)
			if user == "" || user == "admin" || s.DeviceCredentials[user].Password == "" {
				return j, errors.New("select only mapped home TVs")
			}
			for _, existing := range p.Jobs {
				if existing.Independent && !terminal(existing.Status) {
					for _, target := range existing.Targets {
						if target.Serial == box.Serial && target.State != "done" && target.State != "failed" {
							return j, errors.New("a selected TV already has a pending player update")
						}
					}
				}
			}
		}
		j.Independent = true
		j.Until = time.Time{}
	}
	switch r.Mode {
	case "apk":
		b, ok := p.Builds[r.Digest]
		if !ok || !digestPattern.MatchString(r.Digest) {
			return j, errors.New("choose a saved APK")
		}
		j.Title = fmt.Sprintf("%s · %d", b.Package, b.Version)
	case "audit", "apps":
		if !slices.Equal(p.Profiles[r.Title], r.Apps) || len(r.Apps) == 0 {
			return j, errors.New("profile changed; reopen the plan")
		}
		j.Title = r.Title
	default:
		return j, errors.New("unsupported action")
	}
	for _, b := range boxes {
		t := jobTarget{ID: b.ID, Serial: b.Serial, State: "waiting", Next: j.Start}
		if j.Independent {
			t.Mapping = chanmeshUsernameForBox(b, s.ChanMesh)
		}
		if r.Mode != "apk" {
			t.Apps = r.Apps
			if custom, ok := r.Overrides[b.ID]; ok {
				t.Apps = custom
			}
			q.Mode = r.Mode
			q.Boxes = []string{b.ID}
			q.Apps = t.Apps
			if _, err = q.validate(s); err != nil {
				return j, err
			}
		}
		j.Targets = append(j.Targets, t)
	}
	return j, nil
}
func meshChecks(s AppState) (map[string]meshStatus, error) {
	// Prefer the box's own read-only status. No login is created or rotated.
	if checks := roomChecks(s); len(checks) > 0 {
		return checks, nil
	}
	c, err := newChanmeshClient(s.ChanMesh)
	if err != nil {
		return nil, err
	}
	result := map[string]struct {
		meshStatus
		Watching *bool
	}{}
	if err = c.doJSON("GET", "/api/edition-status", nil, &result); err != nil {
		return nil, errors.New("cannot confirm playback; check ChanMesh version and integration")
	}
	// HLS leases survive between requests. Lack of a current request is
	// never sufficient evidence that a set is idle.
	var data struct {
		Accounts []struct {
			Username      string
			ActiveStreams *int
			Watching      []struct{ Kind string }
		}
	}
	if err = c.doJSON("GET", "/api/accounts", nil, &data); err != nil {
		return nil, errors.New("ChanMesh playback evidence unavailable")
	}
	confirmed := map[string]meshStatus{}
	for _, a := range data.Accounts {
		entry, ok := result[a.Username]
		if !ok || entry.Watching == nil || a.Username == "" || a.ActiveStreams == nil || *a.ActiveStreams < 0 || a.Watching == nil {
			continue
		}
		m := entry.meshStatus
		m.Streams = *a.ActiveStreams
		m.Watching = *entry.Watching || m.Streams > 0 || len(a.Watching) > 0
		if len(a.Watching) > 0 {
			switch kind := a.Watching[0].Kind; kind {
			case "Live", "HLS", "VOD":
				m.Activity = kind
			}
		}
		confirmed[a.Username] = m
	}
	return confirmed, nil
}
func registerPlanner(mux *http.ServeMux) {
	registerAppPilot(mux)
	registerPilot(mux)
	registerGolden(mux)
	mux.HandleFunc("GET /api/plans", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		ledgerMu.Lock()
		p, e := readLedger()
		ledgerMu.Unlock()
		if e != nil {
			writeErr(w, e)
			return
		}
		evidence := reviewEvidence(p)
		for _, j := range p.Jobs {
			for i := range j.Targets {
				j.Targets[i].Serial = ""
				j.Targets[i].Mapping = ""
			}
		}
		writeJSON(w, struct {
			planState
			Evidence *pilotEvidence `json:",omitempty"`
		}{p, evidence})
	})
	mux.HandleFunc("GET /api/plans/status", func(w http.ResponseWriter, r *http.Request) {
		s := loadState()
		checks, e := meshChecks(s)
		if e != nil {
			writeErr(w, e)
			return
		}
		out := map[string]meshStatus{}
		counts := map[string]int{}
		for _, b := range s.Boxes {
			counts[chanmeshUsernameForBox(b, s.ChanMesh)]++
		}
		for _, b := range s.Boxes {
			if status, ok := checks[chanmeshUsernameForBox(b, s.ChanMesh)]; ok {
				status.Shared = counts[chanmeshUsernameForBox(b, s.ChanMesh)] > 1
				if status.Shared {
					status.Activity = ""
				}
				out[b.ID] = status
			}
		}
		writeJSON(w, out)
	})
	mux.HandleFunc("POST /api/plans", func(w http.ResponseWriter, r *http.Request) {
		var req planRequest
		if err := decodeBody(r, &req); err != nil {
			writeErr(w, err)
			return
		}
		if req.Action == "approve" {
			if err := recheckPilot(req.ID); err != nil {
				writeErr(w, err)
				return
			}
		}
		if req.Action == "retain" {
			if err := saveBuild(req.Token); err != nil {
				writeErr(w, err)
				return
			}
			writeJSON(w, true)
			return
		}
		s := loadState()
		err := editPlan(req.Action == "approve", func(p *planState) error {
			switch req.Action {
			case "profile":
				title := strings.TrimSpace(req.Title)
				if len(title) < 1 || len(title) > 70 || len(req.Apps) == 0 || len(req.Apps) > len(s.Catalog) {
					return errors.New("name the profile and choose apps")
				}
				for _, id := range req.Apps {
					if !slices.ContainsFunc(s.Catalog, func(a CatalogApp) bool { return a.ID == id && a.Enabled }) {
						return errors.New("app unavailable")
					}
				}
				p.Profiles[title] = req.Apps
			case "remove-profile":
				delete(p.Profiles, req.Title)
			case "remove-build":
				if p.Golden != nil && (p.Golden.Digest == req.Digest || bundleUses(*p.Golden, req.Digest)) {
					return errors.New("the household baseline uses this build")
				}
				if !digestPattern.MatchString(req.Digest) {
					return errors.New("invalid build")
				}
				for _, j := range p.Jobs {
					if j.Digest == req.Digest && !terminal(j.Status) {
						return errors.New("active job uses this build")
					}
				}
				delete(p.Builds, req.Digest)
			case "queue":
				j, e := planJob(p, req, s, time.Now())
				if e != nil {
					return e
				}
				if len(p.Jobs) >= 200 {
					idx := -1
					for i := len(p.Jobs) - 1; i >= 0; i-- {
						if terminal(p.Jobs[i].Status) {
							idx = i
							break
						}
					}
					if idx < 0 {
						return errors.New("job queue full")
					}
					p.Jobs = slices.Delete(p.Jobs, idx, idx+1)
				}
				p.Jobs = append([]fleetJob{j}, p.Jobs...)
			case "retry-pilot":
				if len(req.Boxes) == 1 {
					return retryPilot(activePilot(*p), req.ID, req.Boxes[0], time.Now())
				}
				return errors.New("Choose one waiting TV")
			case "cancel", "approve":
				for i := range p.Jobs {
					j := &p.Jobs[i]
					if j.ID != req.ID {
						continue
					}
					if j.Status == "running" || terminal(j.Status) {
						return errors.New("wait for the current box or refresh the job")
					}
					if req.Action == "cancel" {
						j.Status = "cancelled"
					} else if j.Status == "review" {
						if j.PilotKey != "" && (p.Golden == nil || p.Golden.Key != j.PilotKey || len(j.Targets) < 2 || j.Targets[0].ID != p.Golden.Reference || j.Targets[0].State != "done") {
							return errors.New("Pilot baseline changed; cancel and review")
						}
						if j.PilotKey != "" && j.PilotApp == "" {
							if err := checkPlaybackApproval(j, reviewEvidenceLocked(*p), req.ReviewID); err != nil {
								return err
							}
						}
						j.Status = "queued"
						j.Canary = false
					} else {
						return errors.New("not waiting for approval")
					}
					return nil
				}
				return errors.New("unknown job")
			default:
				return errors.New("invalid action")
			}
			return nil
		})
		if err != nil {
			writeErr(w, err)
			return
		}
		if req.Action == "remove-build" {
			ledgerMu.Lock()
			state, e := readLedger()
			if _, ok := state.Builds[req.Digest]; !ok && e == nil {
				os.Remove(libraryPath(req.Digest))
			}
			ledgerMu.Unlock()
		}
		writeJSON(w, true)
	})
}
func terminal(s string) bool {
	return s == "done" || s == "cancelled" || s == "failed" || s == "expired" || s == "interrupted"
}

var errNothingDue = errors.New("idle")

func claim(p *planState, now time.Time) (fleetJob, int, error) {
	for n := len(p.Jobs) - 1; n >= 0; n-- {
		j := &p.Jobs[n]
		if terminal(j.Status) {
			continue
		}
		if !j.Independent && !now.Before(j.Until) {
			j.Status = "expired"
			return fleetJob{}, -1, nil
		}
		if j.Status != "queued" || now.Before(j.Start) {
			continue
		}
		for i := range j.Targets {
			t := &j.Targets[i]
			if j.Canary && i > 0 {
				break
			}
			if t.State == "waiting" && !now.Before(t.Next) {
				t.State = "running"
				t.Attempts++
				j.Status = "running"
				return *j, i, nil
			}
		}
	}
	return fleetJob{}, -1, errNothingDue
}
func complete(j *fleetJob, i int, state, note string, now time.Time) {
	t := &j.Targets[i]
	t.State = state
	t.Note = note
	if state == "failed" && (!j.Independent || j.Canary) {
		j.Status = "failed"
		return
	}
	j.Status = "queued"
	if state == "waiting" {
		t.Next = now.Add(15 * time.Minute)
		if j.Independent && t.Attempts < 4 {
			t.Next = now.Add(3 * time.Minute)
		}
		return
	}
	if j.Canary && i == 0 && len(j.Targets) > 1 {
		j.Status = "review"
		return
	}
	failed := false
	for _, other := range j.Targets {
		if j.Independent && other.State == "failed" {
			failed = true
			continue
		}
		if other.State != "done" {
			return
		}
	}
	if failed {
		j.Status = "failed"
		return
	}
	j.Status = "done"
}
func recoverPlans(p *planState) error {
	for i := range p.Jobs {
		j := &p.Jobs[i]
		if j.Status == "running" {
			if j.Independent && j.Golden == nil {
				j.Status = "queued"
				for n := range j.Targets {
					t := &j.Targets[n]
					if t.State == "running" {
						t.State = "waiting"
						t.Next = time.Now().Add(time.Minute)
						t.Note = "Recheck installed version after restart"
					}
				}
				continue
			}
			j.Status = "interrupted"
			for n := range j.Targets {
				if j.Targets[n].State == "running" {
					j.Targets[n].State = "unknown"
					j.Targets[n].Note = "Check device before retrying"
				}
			}
		}
	}
	return nil
}
func runPlanner() {
	if err := editLedger(recoverPlans); err != nil {
		return
	}
	tick := time.NewTicker(15 * time.Second)
	defer tick.Stop()
	for range tick.C {
		plannerStep(time.Now())
	}
}
func plannerStep(now time.Time) {
	if !rolloutLock.TryLock() {
		return
	}
	defer rolloutLock.Unlock()
	var j fleetJob
	var i int
	var b stagedBuild
	err := editLedger(func(p *planState) error {
		var e error
		j, i, e = claim(p, now)
		b = p.Builds[j.Digest]
		return e
	})
	if err != nil || i < 0 {
		return
	}
	state, note := executeTarget(j, j.Targets[i], b)
	_ = editLedger(func(p *planState) error {
		for n := range p.Jobs {
			if p.Jobs[n].ID == j.ID {
				complete(&p.Jobs[n], i, state, note, time.Now())
				promotePlayer(p, p.Jobs[n])
				return nil
			}
		}
		return errors.New("missing job")
	})
}
func executeTarget(j fleetJob, t jobTarget, b stagedBuild) (string, string) {
	s := loadState()
	var box BoxRecord
	for _, v := range s.Boxes {
		if v.Serial == t.Serial && v.ID == t.ID && v.Serial != "" {
			box = v
		}
	}
	if box.ID == "" {
		return "failed", "Device changed. Review the target."
	}
	if j.Mode == "apk" {
		if !digestPattern.MatchString(j.Digest) || b.Digest != j.Digest || fileSHA256(libraryPath(j.Digest)) != j.Digest {
			return "failed", "Build missing or changed"
		}
		b.path = libraryPath(j.Digest)
		if j.Independent {
			if t.Mapping == "" || t.Mapping != chanmeshUsernameForBox(box, s.ChanMesh) {
				return "failed", "Room mapping changed"
			}
			if j.PilotApp != "" {
				return runAppPilot(j, box, b)
			}
			if !j.Guard || b.Package != "tv.vanilla.live" || b.Version <= 0 {
				return "failed", "Invalid independent update"
			}
			if j.Golden != nil {
				return executeGolden(j, t, box, b)
			}
			if j.PilotKey != "" {
				return runPlayerPilot(j, box, b)
			}
			return independentUpdate(box, b, j.ID)
		}
	} else if catalogStamp(s) != j.Catalog {
		return "failed", "Catalog settings changed. Review again."
	}
	if j.Guard && j.Mode != "audit" {
		checks, e := meshChecks(s)
		status, ok := checks[chanmeshUsernameForBox(box, s.ChanMesh)]
		if e != nil || !ok {
			return "waiting", "Playback unknown"
		}
		if status.Watching {
			return "waiting", "ChanMesh playback active"
		}
	}
	if !time.Now().Before(j.Until) {
		return "failed", "Window ended before launch"
	}
	var notes []string
	err := applyRollout(rollout{Mode: j.Mode, Apps: t.Apps}, box, b, func(f string, args ...any) {
		if j.Mode == "audit" {
			notes = append(notes, fmt.Sprintf(f, args...))
		}
	})
	if errors.Is(err, errOffline) {
		return "waiting", "Offline or pairing required"
	}
	if err != nil {
		return "failed", "Action failed. Check pairing, package and version before retrying."
	}
	if j.Mode == "audit" {
		return "done", strings.Join(notes, "; ")
	}
	return "done", "Completed"
}
