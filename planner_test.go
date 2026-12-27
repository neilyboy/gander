package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestPlaybackEvidence(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/edition-status" {
			w.Write([]byte(`{"idle":{"Watching":false,"Version":9},"missing":{},"partial":{"Watching":false},"lease":{"Watching":false},"vod":{"Watching":true}}`))
			return
		}
		w.Write([]byte(`{"accounts":[{"Username":"idle","ActiveStreams":0,"Watching":[]},{"Username":"missing","ActiveStreams":0,"Watching":[]},{"Username":"partial","ActiveStreams":0},{"Username":"lease","ActiveStreams":0,"Watching":[{"Kind":"HLS","Title":"private"}]},{"Username":"vod","ActiveStreams":0,"Watching":[]}]}`))
	}))
	defer server.Close()
	got, err := meshChecks(AppState{ChanMesh: ChanMeshSettings{URL: server.URL, Username: "admin", Password: "fixture-only"}})
	if err != nil || len(got) != 3 || got["idle"].Version != 9 || got["idle"].Watching || !got["lease"].Watching || got["lease"].Activity != "HLS" || !got["vod"].Watching {
		t.Fatalf("invalid evidence: %v %v", got, err)
	}
}

func samplePlan(t *testing.T) (planState, AppState, planRequest) {
	t.Helper()
	s := AppState{UpdatedAt: 42, Boxes: []BoxRecord{{ID: "one", Serial: "serial-a"}, {ID: "two", Serial: "serial-b"}}, Catalog: seedCatalog()}
	p := planState{Profiles: map[string][]string{"Default": {"tumbletv", "silo"}}, Builds: map[string]stagedBuild{}}
	r := planRequest{Mode: "apps", Title: "Default", Revision: 42, Boxes: []string{"one", "two"}, Apps: []string{"tumbletv", "silo"}, Canary: true, Overrides: map[string][]string{"two": {"tumbletv"}}}
	return p, s, r
}
func TestPlannerApprovalAndExpiry(t *testing.T) {
	p, s, r := samplePlan(t)
	now := time.Now()
	r.Start = now.Add(time.Hour)
	j, err := planJob(&p, r, s, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(j.Targets[0].Apps) != 2 || len(j.Targets[1].Apps) != 1 {
		t.Fatal("lost overrides")
	}
	p.Jobs = []fleetJob{j}
	if _, _, err = claim(&p, now); err == nil {
		t.Fatal("early start")
	}
	_, idx, err := claim(&p, r.Start)
	if err != nil || idx != 0 {
		t.Fatal("wrong pilot")
	}
	complete(&p.Jobs[0], idx, "waiting", "offline", r.Start)
	if _, _, err = claim(&p, r.Start.Add(14*time.Minute)); err == nil {
		t.Fatal("unexpected retry")
	}
	_, idx, err = claim(&p, r.Start.Add(16*time.Minute))
	if err != nil || idx != 0 {
		t.Fatal("did not retry pilot")
	}
	complete(&p.Jobs[0], 0, "done", "ok", r.Start)
	if _, _, err = claim(&p, r.Start.Add(time.Hour)); err == nil || p.Jobs[0].Status != "review" {
		t.Fatal("bypassed approval")
	}
	p.Jobs[0].Status = "queued"
	p.Jobs[0].Canary = false
	_, idx, err = claim(&p, r.Start.Add(time.Hour))
	if err != nil || idx != 1 {
		t.Fatal("replayed first target")
	}
	complete(&p.Jobs[0], 1, "done", "ok", r.Start)
	if p.Jobs[0].Status != "done" {
		t.Fatal("missing completion")
	}
	p.Jobs = []fleetJob{j}
	claim(&p, j.Until)
	if p.Jobs[0].Status != "expired" {
		t.Fatal("missed expiry")
	}
}
func TestPlannerPersistenceAndGuard(t *testing.T) {
	old := dataDir
	dataDir = t.TempDir()
	defer func() { dataDir = old }()
	p, s, r := samplePlan(t)
	r.Guard = true
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/accounts" {
			writeJSON(w, map[string]any{"accounts": []any{map[string]any{"Username": "demo", "ActiveStreams": 1, "Watching": []any{}}}})
			return
		}
		if r.URL.Path != "/api/edition-status" || r.Method != "GET" {
			t.Errorf("unexpected request")
		}
		writeJSON(w, map[string]meshStatus{"demo": {Watching: false}})
	}))
	defer server.Close()
	s.ChanMesh = ChanMeshSettings{URL: server.URL, Username: "admin", Password: "fixture-only", SharedDeviceName: "demo"}
	if err := saveState(s); err != nil {
		t.Fatal(err)
	}
	s = loadState()
	r.Revision = s.UpdatedAt
	j, err := planJob(&p, r, s, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err = editLedger(func(q *planState) error { q.Jobs = []fleetJob{j}; return nil }); err != nil {
		t.Fatal(err)
	}
	plannerStep(time.Now())
	q, err := readLedger()
	if err != nil {
		t.Fatal(err)
	}
	if q.Jobs[0].Targets[0].Note != "ChanMesh playback active" {
		t.Fatal(q.Jobs[0])
	}
	raw, _ := os.ReadFile(ledgerPath())
	if strings.Contains(string(raw), "fixture-only") {
		t.Fatal("credential persisted in ledger")
	}
	s.ChanMesh.SharedDeviceName = "unmapped"
	saveState(s)
	if state, _ := executeTarget(j, j.Targets[0], stagedBuild{}); state != "waiting" {
		t.Fatal("unknown playback did not hold")
	}
}
func TestPreviewNoActions(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { writeJSON(w, true) })
	for _, path := range []string{"/api/rollout", "/api/plans/status", "/api/boxes/inspect", "/api/apk/install", "/api/configs/push", "/api/catalog/install"} {
		w := httptest.NewRecorder()
		previewOnly(next).ServeHTTP(w, httptest.NewRequest("POST", path, nil))
		if w.Code != 403 {
			t.Fatal(path)
		}
	}
}
func TestPlanRoundTrip(t *testing.T) {
	old := dataDir
	dataDir = t.TempDir()
	defer func() { dataDir = old }()
	p, s, r := samplePlan(t)
	if err := saveState(s); err != nil {
		t.Fatal(err)
	}
	s = loadState()
	r.Revision = s.UpdatedAt
	r.Action = "queue"
	if err := editLedger(func(q *planState) error { q.Profiles = p.Profiles; return nil }); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	registerPlanner(mux)
	raw, _ := json.Marshal(r)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("POST", "/api/plans", strings.NewReader(string(raw))))
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("GET", "/api/plans", nil))
	if strings.Contains(w.Body.String(), "serial-a") || !strings.Contains(w.Body.String(), "queued") {
		t.Fatal("bad queue result")
	}
}
