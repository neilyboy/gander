package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPlayerFacingChanmeshURLRejectsLoopback(t *testing.T) {
	if _, err := playerFacingChanmeshURL("http://127.0.0.1:9393"); err == nil {
		t.Fatal("expected loopback URL to be rejected")
	}
	if got, err := playerFacingChanmeshURL("http://192.168.1.176:9393/"); err != nil || got != "http://192.168.1.176:9393" {
		t.Fatalf("unexpected LAN URL result %q %v", got, err)
	}
}

func TestEnsureChanmeshCredentialRotatesAndPersistsEncrypted(t *testing.T) {
	old := dataDir
	dataDir = t.TempDir()
	defer func() { dataDir = old }()

	resetPassword := ""
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			user, pass, ok := r.BasicAuth()
			if !ok || user != "admin" || pass != "secret" {
				http.Error(w, `{"error":"unauthorized"}`, 401)
				return
			}
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/api/state":
			_, _ = w.Write([]byte(`{"devices":[{"Username":"living-room"}]}`))
		case r.URL.Path == "/api/devices/living-room/reset-password":
			var body struct {
				Password string
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			resetPassword = body.Password
			_, _ = w.Write([]byte(`{"username":"living-room","password":"` + body.Password + `"}`))
		case r.URL.Path == "/player_api.php":
			if r.URL.Query().Get("username") == "living-room" && r.URL.Query().Get("password") == resetPassword {
				_, _ = w.Write([]byte(`{"user_info":{"auth":1}}`))
			} else {
				_, _ = w.Write([]byte(`{"user_info":{"auth":0}}`))
			}
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	if err := saveState(AppState{ChanMesh: ChanMeshSettings{URL: server.URL, Username: "admin", Password: "secret", AutoSync: true}}); err != nil {
		t.Fatal(err)
	}
	cred, err := ensureChanmeshCredential(BoxRecord{ID: "box", Name: "Living Room TV", ChanMeshUser: "living-room"}, func(string, ...any) {})
	if err != nil {
		t.Fatal(err)
	}
	if cred.Username != "living-room" || cred.Password == "" || cred.Password != resetPassword {
		t.Fatalf("unexpected credential %#v", cred)
	}
	raw, err := os.ReadFile(filepath.Join(dataDir, "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), resetPassword) {
		t.Fatal("device password was stored in plaintext")
	}
	loaded := loadState()
	if loaded.DeviceCredentials["living-room"].Password != resetPassword {
		t.Fatal("device password did not decrypt after reloading state")
	}
}

func TestSelectPackageAPKPath(t *testing.T) {
	out := "package:/data/app/example-split.apk\npackage:/data/app/base.apk\n"
	if got := selectPackageAPKPath(out); got != "/data/app/base.apk" {
		t.Fatalf("expected base APK, got %q", got)
	}
	if got := selectPackageAPKPath("package:/data/app/only.apk\n"); got != "/data/app/only.apk" {
		t.Fatalf("expected only APK, got %q", got)
	}
}
