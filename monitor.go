package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"
)

type monitorRun struct {
	At    int64
	Rooms map[string]*baselineReport
}
type monitorState struct {
	Key     string
	Enabled bool
	Next    int64
	Runs    []monitorRun
}

var monitorMu sync.Mutex
var monitorWake = make(chan struct{}, 1)

func monitorPath() string { return filepath.Join(dataDir, "household-checks.json") }
func readMonitor() (monitorState, error) {
	var s monitorState
	raw, err := os.ReadFile(monitorPath())
	if os.IsNotExist(err) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	err = json.Unmarshal(raw, &s)
	return s, err
}
func saveMonitor(s monitorState) error {
	raw, err := json.Marshal(s)
	if err != nil {
		return err
	}
	p := monitorPath()
	if err = os.WriteFile(p+".new", raw, 0600); err != nil {
		return err
	}
	return os.Rename(p+".new", p)
}
func currentMonitor() (monitorState, error) {
	ledgerMu.Lock()
	p, err := readLedger()
	ledgerMu.Unlock()
	if err != nil || p.Golden == nil || p.Golden.Key == "" {
		return monitorState{}, errors.New("Baseline unavailable")
	}
	s, err := readMonitor()
	if s.Key != p.Golden.Key {
		s = monitorState{Key: p.Golden.Key, Enabled: s.Enabled}
	}
	return s, err
}
func registerMonitor(m *http.ServeMux) {
	handle := func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		var req struct {
			Key     string
			Enabled *bool
		}
		if r.Method == "POST" && (decodeBody(r, &req) != nil || req.Enabled == nil) {
			writeErr(w, errors.New("Choose a schedule"))
			return
		}
		monitorMu.Lock()
		defer monitorMu.Unlock()
		s, err := currentMonitor()
		if err != nil {
			writeErr(w, errors.New("Check history unavailable"))
			return
		}
		if r.Method == "POST" {
			if req.Key != s.Key {
				writeErr(w, errors.New("Baseline changed; reload first"))
				return
			}
			if s.Enabled != *req.Enabled {
				s.Enabled = *req.Enabled
				s.Next = 0
				if saveMonitor(s) != nil {
					writeErr(w, errors.New("Could not save schedule"))
					return
				}
				select {
				case monitorWake <- struct{}{}:
				default:
				}
			}
		}
		// Resolve room labels in the client. Never send serial-derived history keys.
		runs := make([]monitorRun, len(s.Runs))
		boxes := loadState().Boxes
		for i, run := range s.Runs {
			runs[i] = monitorRun{At: run.At, Rooms: map[string]*baselineReport{}}
			for _, b := range boxes {
				if report, ok := run.Rooms[setupKey(b.Serial)]; ok {
					runs[i].Rooms[b.ID] = report
				}
			}
		}
		s.Runs = runs
		writeJSON(w, s)
	}
	m.HandleFunc("GET /api/monitor", handle)
	m.HandleFunc("POST /api/monitor", handle)
}

var monitorRetry time.Time // guarded by monitorMu

func runMonitor() {
	tick := time.NewTicker(time.Minute)
	defer tick.Stop()
	for {
		monitorStep()
		select {
		case <-tick.C:
		case <-monitorWake:
		}
	}
}
func dueMonitor() string {
	monitorMu.Lock()
	defer monitorMu.Unlock()
	s, err := currentMonitor()
	if err != nil || !s.Enabled || time.Now().Before(monitorRetry) || s.Next > time.Now().UnixMilli() {
		return ""
	}
	return s.Key
}
func (s *monitorState) record(run monitorRun) {
	s.Runs = append([]monitorRun{run}, s.Runs...)
	if len(s.Runs) > 28 {
		s.Runs = s.Runs[:28]
	}
	s.Next = run.At + (12 * time.Hour).Milliseconds()
}
func monitorStep() {
	key := dueMonitor()
	if key == "" {
		return
	}
	run := monitorRun{Rooms: map[string]*baselineReport{}}
	for _, box := range loadState().Boxes {
		if dueMonitor() != key {
			return
		}
		b, err := householdRecord(box.Address)
		if err != nil || b.Serial != box.Serial {
			continue
		}
		if !rolloutLock.TryLock() {
			return
		}
		result, err := inspectHousehold(b.Address, key)
		rolloutLock.Unlock()
		if errors.Is(err, errAuditBusy) {
			return
		}
		var report *baselineReport
		if v, ok := result.(baselineReport); ok {
			report = &v
		}
		run.Rooms[setupKey(b.Serial)] = report
	}
	if len(run.Rooms) == 0 {
		return
	}
	monitorMu.Lock()
	defer monitorMu.Unlock()
	s, err := currentMonitor()
	if err != nil || !s.Enabled || s.Key != key {
		return
	}
	run.At = time.Now().UnixMilli()
	s.record(run)
	if saveMonitor(s) != nil {
		monitorRetry = time.Now().Add(time.Hour)
	}
}
