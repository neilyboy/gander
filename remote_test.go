package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRemoteIsolation(t *testing.T) {
	old := dataDir
	dataDir = t.TempDir()
	defer func() { dataDir = old }()
	m := http.NewServeMux()
	registerRemote(m)
	send := func(body string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		method := "POST"
		if body == "" {
			method = "GET"
		}
		m.ServeHTTP(w, httptest.NewRequest(method, "/api/remote/plans", strings.NewReader(body)))
		return w
	}
	good := `{"Plan":{"Label":"Sample","Profile":"guest","Lineup":"Basic","Streams":1,"Silo":"own"}}`
	for _, bad := range []string{strings.Replace(good, "own", "household", 1), strings.Replace(good, "1", "0", 1), strings.Replace(good, "1", "1,\"Password\":\"forbidden\"", 1), good + good} {
		if send(bad).Code == 200 {
			t.Fatal("invalid plan accepted")
		}
	}
	if send(good).Code != 200 || send(good).Code == 200 {
		t.Fatal("create or conflict guard failed")
	}
	var rows []remotePlan
	if json.Unmarshal(send("").Body.Bytes(), &rows) != nil || len(rows) != 1 || rows[0].Silo != "own" || len(loadState().Boxes) != 0 {
		t.Fatal("inventory isolation failed")
	}
	body, _ := json.Marshal(map[string]any{"Plan": rows[0], "Remove": true})
	if send(string(body)).Code != 200 || strings.TrimSpace(send("").Body.String()) != "[]" {
		t.Fatal("remove failed")
	}
}

func TestSiloOptIn(t *testing.T) {
	s := normalizeState(AppState{DesiredApps: []string{"silo"}, Catalog: []CatalogApp{{ID: "silo", DefaultInstall: true, Enabled: true}}})
	if s.Catalog[0].DefaultInstall || !s.Catalog[0].Enabled || len(s.DesiredApps) != 1 {
		t.Fatal("preserve explicit choices only")
	}
}
