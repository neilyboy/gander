package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestRecipientSyncDeniedBeforeNetwork(t *testing.T) {
	old := dataDir
	dataDir = t.TempDir()
	defer func() { dataDir = old }()
	st := defaultState()
	st.ChanMesh.AutoSync = true
	if err := saveState(st); err != nil {
		t.Fatal(err)
	}
	app := CatalogApp{ConfigProtocol: "tumbletv-config", ConfigActivity: "tv.vanilla.live/.MainActivity"}
	err := syncManagedPlayer(ADB{path: "/missing-test-adb"}, BoxRecord{Serial: "unverified"}, app, "tv.vanilla.live", func(string, ...any) {}, true)
	if err == nil || !strings.Contains(err.Error(), "verified household TV") {
		t.Fatal("unverified sync must stop before network")
	}
}

func TestRecipientIsolation(t *testing.T) {
	old := dataDir
	dataDir = t.TempDir()
	defer func() { dataDir = old }()
	m := http.NewServeMux()
	registerFamily(m)
	req := func(method, path, body string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		m.ServeHTTP(w, httptest.NewRequest(method, "/api/family/"+path, strings.NewReader(body)))
		return w
	}
	for _, bad := range []string{`{"label":"Bad","apps":["tiviate"],"password":"not-allowed"}`, `{"label":"Bad","apps":["custom"]}`, `{"label":"Bad","apps":["silo"],"home":true}`, `{"label":"http://example.org","apps":["silo"]}`} {
		if req("POST", "profile", bad).Code != 400 {
			t.Fatal("unsafe preset accepted")
		}
	}
	if req("POST", "profile", `{"label":"Kit","apps":["tiviate","qlauncher"],"home":true}`).Code != 200 {
		t.Fatal("save failed")
	}
	info := BoxInfo{Serial: "test-serial", SetupDone: true, Target: "192.168.88.55:5555"}
	r := familyRequest{Apps: []string{"tiviate"}, Label: "Spare"}
	if err := recordRecipient(info, r, "Apps verified", 720); err != nil {
		t.Fatal(err)
	}
	if err := upsertBox(BoxRecord{Serial: info.Serial, Address: "192.168.88.20:5555"}); err == nil {
		t.Fatal("enrolled a recipient")
	}
	if err := upsertBox(BoxRecord{Serial: "household", Address: "192.168.88.21:5555"}); err != nil {
		t.Fatal(err)
	}
	info.Serial = "household"
	if recordRecipient(info, r, "Apps verified", 700) == nil {
		t.Fatal("household overlap")
	}
	info.Serial = "another"
	if recordRecipient(info, r, "Apps verified", 700) == nil {
		t.Fatal("duplicate label")
	}
	body := req("GET", "book", "").Body.String()
	if !strings.Contains(body, "Kit") || !strings.Contains(body, "Spare") || strings.Contains(body, "test-serial") || strings.Contains(body, "192.168") || strings.Contains(body, recipientKey("test-serial")) {
		t.Fatal("wrong public record")
	}
	if req("POST", "profile", `{"label":"Kit","delete":true}`).Code != 200 || strings.Contains(req("GET", "book", "").Body.String(), "Kit") {
		t.Fatal("preset delete failed")
	}
	if err := os.WriteFile(bookPath(), []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	if upsertBox(BoxRecord{Serial: "test-serial", Address: "192.168.88.20:5555"}) == nil {
		t.Fatal("unreadable book must block enrollment")
	}
}
