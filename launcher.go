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
	"strings"
	"time"
)

// No setupRequest on the wire: a layout cannot carry provisioning options.
type launcherLook struct {
	Theme slateTheme        `json:"theme"`
	Tiles []string          `json:"tiles"`
	Names map[string]string `json:"names,omitempty"`
}
type launcherRoom struct {
	Key      string        `json:"key"`
	Name     string        `json:"name"`
	Revision int64         `json:"revision"`
	Look     launcherLook  `json:"look"`
	Previous *launcherLook `json:"previous,omitempty"`
	Pilot    bool          `json:"pilot"`
}
type launcherTarget struct {
	Key      string `json:"key"`
	Revision int64  `json:"revision"`
}
type launcherRequest struct {
	Look       launcherLook     `json:"look"`
	Targets    []launcherTarget `json:"targets"`
	VerifyOnly bool             `json:"verifyOnly"`
}

func (l launcherLook) stamp() string {
	b, _ := json.Marshal(l)
	return fmt.Sprintf("%x", sha256.Sum256(b))
}
func (l launcherLook) validate() error {
	if err := (setupRequest{Address: "layout", Theme: &l.Theme, Tiles: l.Tiles, Names: l.Names}).check(); err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, id := range l.Tiles {
		pkg, custom := strings.CutPrefix(id, "pkg:")
		if !custom {
			a, ok := catalogAppByID(id)
			if !ok || !slateTileID.MatchString(id) || oneOf(a.Kind, "launcher", "utility") {
				return errors.New("choose a supported Home app")
			}
			pkg = a.PackageName
		}
		if seen[pkg] || !packageName.MatchString(pkg) || pkg == matchLauncher {
			return errors.New("check duplicate or unsupported apps")
		}
		seen[pkg] = true
	}
	return nil
}
func launcherDir() string { return filepath.Join(dataDir, "home-history") }
func launcherPilotName() string {
	if name := strings.TrimSpace(os.Getenv("GANDER_HOME_PILOT")); name != "" {
		return name
	}
	return "Travel"
}
func launcherRooms() ([]launcherRoom, map[string]BoxRecord, error) {
	setupMu.Lock()
	saved, err := loadSetups()
	setupMu.Unlock()
	if err != nil {
		return nil, nil, err
	}
	rooms := []launcherRoom{}
	boxes := map[string]BoxRecord{}
	for _, b := range loadState().Boxes {
		box, e := householdRecord(b.Address)
		if e != nil || box.Serial != b.Serial {
			continue
		}
		key := setupKey(box.Serial)
		s, ok := saved[key]
		if !ok || s.Theme == nil || len(s.Tiles) == 0 || !s.Theme.valid() {
			continue
		}
		if _, dup := boxes[key]; dup {
			return nil, nil, errors.New("duplicate household identity")
		}
		name := strings.TrimSpace(box.Name)
		if name == "" {
			name = s.Name
		}
		r := launcherRoom{Key: key, Name: name, Revision: s.UpdatedAt, Look: launcherLook{*s.Theme, s.Tiles, s.Names}, Pilot: strings.EqualFold(name, launcherPilotName())}
		if raw, e := os.ReadFile(filepath.Join(launcherDir(), key+".json")); e == nil {
			var old launcherLook
			if json.Unmarshal(raw, &old) == nil && old.Theme.valid() {
				r.Previous = &old
			}
		}
		rooms = append(rooms, r)
		boxes[key] = box
	}
	return rooms, boxes, nil
}
func launcherProof(key string, l launcherLook) string {
	return filepath.Join(launcherDir(), "pilot-"+key+"-"+l.stamp()+".json")
}
func launcherProven(key string, l launcherLook) bool {
	raw, e := os.ReadFile(launcherProof(key, l))
	var old launcherLook
	return e == nil && json.Unmarshal(raw, &old) == nil && old.stamp() == l.stamp()
}
func launcherRecordPilot(key string, l launcherLook) error {
	if err := os.MkdirAll(launcherDir(), 0700); err != nil {
		return err
	}
	path := launcherProof(key, l)
	b, e := json.Marshal(l)
	if e != nil {
		return e
	}
	if e = os.WriteFile(path+".tmp", b, 0600); e != nil {
		return e
	}
	return os.Rename(path+".tmp", path)
}
func launcherPlan(rooms []launcherRoom, req launcherRequest) ([]launcherRoom, error) {
	if len(req.Targets) == 0 || len(req.Targets) > len(rooms) {
		return nil, errors.New("select household TVs")
	}
	chosen := map[string]bool{}
	plan := []launcherRoom{}
	pilots := 0
	for _, r := range rooms {
		if r.Pilot {
			pilots++
			plan = append(plan, r)
		}
	}
	if pilots != 1 {
		return nil, errors.New("exactly one saved Home pilot is required; check GANDER_HOME_PILOT")
	}
	for _, t := range req.Targets {
		if chosen[t.Key] {
			return nil, errors.New("duplicate room")
		}
		chosen[t.Key] = true
		found := false
		for _, r := range rooms {
			if t.Key == r.Key && t.Revision == r.Revision {
				if req.VerifyOnly && r.Look.stamp() != req.Look.stamp() {
					return nil, errors.New("saved layout differs; verify never imports changes")
				}
				found = true
				if !r.Pilot {
					plan = append(plan, r)
				}
			}
		}
		if !found {
			return nil, errors.New("room or saved layout changed; refresh before deploying")
		}
	}
	if !chosen[plan[0].Key] && plan[0].Look.stamp() != req.Look.stamp() {
		if launcherProven(plan[0].Key, req.Look) {
			return plan[1:], nil
		}
		return nil, errors.New("include the pilot TV to verify this new layout first")
	}
	return plan, nil
}
func launcherHistory(key string, old launcherLook) error {
	dir := launcherDir()
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	b, err := json.Marshal(old)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, key+"-*.json")
	if err != nil {
		return err
	}
	if _, err = f.Write(b); err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	dst := filepath.Join(dir, key+".json")
	if err = os.WriteFile(dst+".tmp", b, 0600); err != nil {
		return err
	}
	return os.Rename(dst+".tmp", dst)
}
func launcherReady(t slateTheme) bool {
	if !t.valid() {
		return false
	}
	f, e := os.Stat(filepath.Join(dataDir, "themes", "slate", t.Scene+"-"+t.Tone+".mp4"))
	return e == nil && f.Mode().IsRegular() && f.Size() > 1<<20
}
func launcherGuard(a ADB, b BoxRecord) error {
	current, err := householdRecord(b.Address)
	if err != nil || current.Serial != b.Serial || adbDeviceSerial(a) != b.Serial {
		return errors.New("identity not confirmed")
	}
	if hold := roomHold(loadState(), b); hold != "" {
		return errors.New(hold)
	}
	if hold := localHold(a, "tv.vanilla.live"); hold != "" {
		return errors.New(hold)
	}
	if foregroundPackage(a) != matchLauncher || !managedHomeRoute(a, resolvedHomePackage(a), matchLauncher) || !stockFallback(a) {
		return errors.New("leave the managed launcher visible with its stock fallback intact")
	}
	return nil
}
func launcherApply(r launcherRoom, b BoxRecord, l launcherLook, verifyOnly bool, log logger) error {
	a, err := connect(b.Address, func(string) {})
	if err != nil {
		return errors.New("TV unavailable")
	}
	if err = launcherGuard(a, b); err != nil {
		return err
	}
	check := func(x launcherLook) error {
		v, e := visibleLayout(a, b, goldenSpec{Theme: x.Theme, Tiles: x.Tiles})
		if e != nil || !layoutPass(v, x.Theme.Clock, true) {
			return errors.New("could not confirm the visible row and clock")
		}
		return nil
	}
	if err = check(r.Look); err != nil {
		return err
	}
	if r.Look.stamp() == l.stamp() {
		log("Saved layout matches; visible row and clock checked. No import.")
		return nil
	}
	if verifyOnly {
		return errors.New("cannot import during verification")
	}
	if !launcherReady(l.Theme) {
		return errors.New("wallpaper is not available locally")
	}
	tiles := []slateTile{}
	for _, id := range l.Tiles {
		pkg, custom := strings.CutPrefix(id, "pkg:")
		tile, title := id, ""
		if custom {
			tile = "p" + recipientKey("tile:" + pkg)[:12]
			title = appLabel(pkg)
		} else {
			item, _ := catalogAppByID(id)
			pkg = item.PackageName
			title = item.Name
			if tileNames[id] != "" {
				title = tileNames[id]
			}
		}
		if n := strings.TrimSpace(l.Names[id]); n != "" {
			title = n
		}
		c := launchComponent(a, pkg)
		if c == "" {
			return fmt.Errorf("app %s is not launchable; no installation attempted", id)
		}
		tiles = append(tiles, slateTile{ID: tile, Name: title, Component: c})
	}
	file, err := buildSlate(l.Theme, tiles, log)
	if err != nil {
		return err
	}
	defer os.RemoveAll(filepath.Dir(file))
	if err = launcherGuard(a, b); err != nil {
		return err
	}
	if err = launcherHistory(r.Key, r.Look); err != nil {
		return errors.New("could not preserve previous layout")
	}
	if adbDeviceSerial(a) != b.Serial {
		return errors.New("identity changed")
	}
	if err = importSlate(a, matchLauncher, file, log); err != nil {
		return err
	}
	for i := 0; i < 3; i++ {
		if check(l) == nil {
			return updateSetup(b.Serial, func(s *savedSetup) { s.Theme = &l.Theme; s.Tiles = l.Tiles; s.Names = l.Names })
		}
		time.Sleep(2 * time.Second)
	}
	return errors.New("import not confirmed; stop and inspect Home before continuing")
}
func runLauncher(req launcherRequest, log logger) error {
	if !rolloutLock.TryLock() {
		return errors.New("rollout busy")
	}
	defer rolloutLock.Unlock()
	if !bench.TryLock() {
		return errors.New("another TV task is running")
	}
	defer bench.Unlock()
	if err := req.Look.validate(); err != nil {
		return err
	}
	rooms, boxes, err := launcherRooms()
	if err != nil {
		return err
	}
	plan, err := launcherPlan(rooms, req)
	if err != nil {
		return err
	}
	for i, r := range plan {
		log("%d of %d: %s", i+1, len(plan), r.Name)
		if err = launcherApply(r, boxes[r.Key], req.Look, req.VerifyOnly, log); err != nil {
			return fmt.Errorf("%s: %w. Later rooms untouched", r.Name, err)
		}
		if r.Pilot {
			if err = launcherRecordPilot(r.Key, req.Look); err != nil {
				return errors.New("cannot save pilot result; rollout stopped")
			}
		}
		log("Verified row and clock.")
	}
	return nil
}
func registerLauncher(m *http.ServeMux) {
	m.HandleFunc("GET /api/launcher", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		rooms, _, err := launcherRooms()
		if err != nil {
			writeErr(w, err)
			return
		}
		available := []string{}
		for _, s := range slateScenes {
			for _, tone := range []string{"dark", "light", "color"} {
				t := defaultSlate()
				t.Scene = s
				t.Tone = tone
				if launcherReady(t) {
					available = append(available, s+"-"+tone)
				}
			}
		}
		proven := []launcherLook{}
		for _, room := range rooms {
			if !room.Pilot {
				continue
			}
			files, _ := filepath.Glob(filepath.Join(launcherDir(), "pilot-"+room.Key+"-*.json"))
			for _, f := range files {
				raw, e := os.ReadFile(f)
				var l launcherLook
				if e == nil && json.Unmarshal(raw, &l) == nil && launcherProof(room.Key, l) == f {
					proven = append(proven, l)
				}
			}
		}
		writeJSON(w, map[string]any{"rooms": rooms, "scenes": slateScenes, "defaults": defaultSlate(), "available": available, "proven": proven})
	})
	m.HandleFunc("POST /api/launcher/apply", func(w http.ResponseWriter, r *http.Request) {
		var req launcherRequest
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<10))
		d.DisallowUnknownFields()
		if d.Decode(&req) != nil || d.Decode(new(any)) != io.EOF {
			writeErr(w, errors.New("invalid launcher request"))
			return
		}
		if err := req.Look.validate(); err != nil {
			writeErr(w, err)
			return
		}
		rooms, _, err := launcherRooms()
		if err == nil {
			_, err = launcherPlan(rooms, req)
		}
		if err != nil {
			writeErr(w, err)
			return
		}
		opJSON(w, startOperation("qlauncher-home", func(log logger) error { return runLauncher(req, log) }))
	})
}
