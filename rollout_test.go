package main

import (
	"bytes"
	"errors"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestRolloutSelection(t *testing.T) {
	if _, err := (rollout{Mode: "apk", Token: "x", Boxes: []string{"a"}}).validate(AppState{Boxes: []BoxRecord{{ID: "a", Serial: "one"}}, UpdatedAt: 42}); err == nil {
		t.Fatal("stale fleet accepted")
	}
	s := AppState{Boxes: []BoxRecord{{ID: "a", Serial: "s1"}, {ID: "b", Serial: "s2"}, {ID: "c"}, {ID: "d", Serial: "s1"}}}
	for _, ids := range [][]string{nil, {"a", "a"}, {"unknown"}, {"c"}, {"a", "d"}} {
		if _, err := (rollout{Mode: "apk", Token: "x", Boxes: ids}).validate(s); err == nil {
			t.Fatal(ids)
		}
	}
	boxes, err := (rollout{Mode: "apk", Token: "x", Boxes: []string{"b", "a"}}).validate(s)
	if err != nil || boxes[0].ID != "b" {
		t.Fatal(err)
	}
	for _, stop := range []bool{true, false} {
		calls := 0
		err = runTargets(boxes, stop, func(string, ...any) {}, func(b BoxRecord) error {
			calls++
			if b.ID == "b" {
				return errors.New("offline")
			}
			return nil
		})
		if err == nil || (stop && calls != 1) || (!stop && calls != 2) {
			t.Fatal(err, calls)
		}
	}
}

func TestRolloutFakeTV(t *testing.T) {
	old := dataDir
	dataDir = t.TempDir()
	defer func() { dataDir = old }()
	box := BoxRecord{ID: "192.0.2.30:5555", Address: "192.0.2.30:5555", Serial: "fixture-tv"}
	if err := saveState(AppState{Boxes: []BoxRecord{box}}); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dataDir)
	t.Setenv("MARK", dataDir+"/marker")
	fake := `#!/bin/sh
while [ "$1" = "-P" ] || [ "$1" = "-s" ]; do shift 2; done
case "$*" in
 start-server*) exit 0;;
 connect*) echo connected;;
 get-state*) echo device;;
 shell*adb_enabled*) echo 1;;
 shell*ro.serialno*) echo fixture-tv;;
 shell*service.adb.tcp.port*) echo 5555;;
 shell*dumpsys*) if [ -f "$MARK" ]; then echo versionCode=25; else echo versionCode=20; fi;;
 install*) echo yes > "$MARK"; echo Success;;
 *) exit 1;;
esac`
	if err := os.WriteFile(dataDir+"/adb", []byte(fake), 0700); err != nil {
		t.Fatal(err)
	}
	b := stagedBuild{Package: "example.test", Version: 25, path: "sample.apk"}
	if err := applyRollout(rollout{Mode: "apk"}, box, b, func(string, ...any) {}); err != nil {
		t.Fatal(err)
	}
	b.Version = 24
	if err := applyRollout(rollout{Mode: "apk"}, box, b, func(string, ...any) {}); err == nil || !strings.Contains(err.Error(), "downgrade") {
		t.Fatal(err)
	}
}

func TestUploadLifetime(t *testing.T) {
	for _, valid := range []bool{false, true} {
		raw := []byte("invalid")
		if valid {
			path := os.Getenv("GANDER_TEST_APK")
			if path == "" {
				t.Log("set GANDER_TEST_APK for valid APK fixture")
				continue
			}
			var err error
			raw, err = os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
		}
		var body bytes.Buffer
		m := multipart.NewWriter(&body)
		file, _ := m.CreateFormFile("file", "sample.apk")
		file.Write(raw)
		m.Close()
		r := httptest.NewRequest("POST", "/api/rollout/stage", &body)
		r.Header.Set("Content-Type", m.FormDataContentType())
		b, err := stageBuild(httptest.NewRecorder(), r)
		r.Body.Close()
		if !valid {
			if err == nil {
				t.Fatal("invalid APK accepted")
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		defer os.Remove(b.path)
		if fileSHA256(b.path) != b.Digest {
			t.Fatal("upload disappeared after closing request")
		}
		if _, ok := takeBuild(b.Token); !ok {
			t.Fatal("missing build")
		}
		if _, ok := takeBuild(b.Token); ok {
			t.Fatal("replayed build")
		}
	}
}

func TestExistingLoginNeverReset(t *testing.T) {
	old := dataDir
	dataDir = t.TempDir()
	defer func() { dataDir = old }()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			t.Errorf("unexpected write %s", r.URL.Path)
		}
		fmt.Fprint(w, `{"devices":[{"Username":"room"}]}`)
	}))
	defer server.Close()
	if err := saveState(AppState{ChanMesh: ChanMeshSettings{URL: server.URL, Username: "admin", Password: "fixture"}}); err != nil {
		t.Fatal(err)
	}
	_, err := ensureChanmeshCredential(BoxRecord{ID: "room", ChanMeshUser: "room"}, func(string, ...any) {})
	if err == nil || !strings.Contains(err.Error(), "No password was changed") {
		t.Fatal(err)
	}
}
