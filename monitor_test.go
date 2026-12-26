package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestMonitorHistory(t *testing.T) {
	old := dataDir
	dataDir = t.TempDir()
	defer func() { dataDir = old }()
	if err := editLedger(func(p *planState) error { p.Golden = &goldenSpec{Key: "first"}; return nil }); err != nil {
		t.Fatal(err)
	}
	if dueMonitor() != "" {
		t.Fatal("must opt in")
	}
	m := http.NewServeMux()
	registerMonitor(m)
	post := func(body string) {
		w := httptest.NewRecorder()
		m.ServeHTTP(w, httptest.NewRequest("POST", "/api/monitor", strings.NewReader(body)))
	}
	post(`{"Key":"other","Enabled":true}`)
	if dueMonitor() != "" {
		t.Fatal("accepted stale baseline")
	}
	post(`{"Key":"first","Enabled":true}`)
	if dueMonitor() != "first" {
		t.Fatal("not due")
	}
	s, _ := currentMonitor()
	now := time.Now().UnixMilli()
	for i := int64(0); i < 31; i++ {
		s.record(monitorRun{At: now + i, Rooms: map[string]*baselineReport{"private-key": nil}})
	}
	if err := saveMonitor(s); err != nil {
		t.Fatal(err)
	}
	s, err := currentMonitor()
	if err != nil || len(s.Runs) != 28 || s.Runs[27].At != now+3 || s.Next != now+30+43200000 || dueMonitor() != "" {
		t.Fatal("schedule or retention")
	}
	info, err := os.Stat(monitorPath())
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatal("private history required")
	}
	w := httptest.NewRecorder()
	m.ServeHTTP(w, httptest.NewRequest("GET", "/api/monitor", nil))
	if w.Code != 200 || strings.Contains(w.Body.String(), "private-key") {
		t.Fatal("unexpected history response")
	}
	if err := editLedger(func(p *planState) error { p.Golden.Key = "second"; return nil }); err != nil {
		t.Fatal(err)
	}
	s, _ = currentMonitor()
	if len(s.Runs) != 0 || dueMonitor() != "second" {
		t.Fatal("mixed baselines")
	}
	post(`{"Key":"second","Enabled":false}`)
	if dueMonitor() != "" {
		t.Fatal("pause failed")
	}
}
