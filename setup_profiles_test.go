package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestTemplateLifecycleAndIsolation(t *testing.T) {
	old := dataDir
	dataDir = t.TempDir()
	defer func() { dataDir = old }()
	mux := http.NewServeMux()
	registerTemplates(mux)
	post := func(body string, ok bool) string {
		t.Helper()
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("POST", "/api/setup/profiles", strings.NewReader(body)))
		if (w.Code == 200) != ok {
			t.Fatalf("status %d: %s", w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	const create = `{"action":"create","profile":{"name":"Sample","live":true,"silo":true,"vpn":{"route":"home"}}}`
	post(create, true)
	post(create, false)
	for _, field := range []string{"address", "serial", "password", "peerId", "siloUrl", "user", "chanmesh"} {
		post(strings.Replace(create, `"live":true`, `"live":true,"`+field+`":"forbidden"`, 1), false)
	}
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("GET", "/api/setup/profiles", nil))
	if !strings.Contains(w.Body.String(), "Sample") || strings.Contains(w.Body.String(), "forbidden") {
		t.Fatal("profile isolation failed")
	}
	if strings.Contains(post(`{"action":"replace","profile":{"name":"Sample","live":true}}`, true), "route") {
		t.Fatal("old preferences retained")
	}
	if strings.TrimSpace(post(`{"action":"remove","profile":{"name":"Sample"}}`, true)) != "[]" {
		t.Fatal("remove failed")
	}
}

func TestPlayerSceneContract(t *testing.T) {
	theme := defaultSlate()
	if theme.sceneCommand() != "ridge:dark:circle:s:left" {
		t.Fatal("scene protocol changed")
	}
	req := setupRequest{Address: "example.test", PlayerOnly: &sceneUpdate{Theme: theme}}
	if req.check() != nil {
		t.Fatal("player only rejected")
	}
	req.Reboot = true
	if req.check() == nil {
		t.Fatal("player update allowed reboot")
	}
	req.Reboot = false
	req.Silo = &setupSilo{URL: "https://media.example.test"}
	if req.check() == nil {
		t.Fatal("player update mixed with provisioning")
	}
	for _, scene := range slateScenes {
		theme.Scene = scene
		theme.Tone = "color"
		if !accentPattern.MatchString(theme.playerAccent()) {
			t.Fatal(scene)
		}
	}
}
