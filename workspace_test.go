package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestLoginRelayWire(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/player/status" || r.Method != "GET" {
			t.Error("unexpected media request")
		}
		fmt.Fprint(w, `{"Protocol":1,"Checks":{},"Version":1,"Watching":true,"Streams":1,"Relay":{"PacketMS":126,"Issue":"gap","IssueSec":10,"Resumed":true}}`)
	}))
	defer ts.Close()
	s := AppState{ChanMesh: ChanMeshSettings{URL: ts.URL}, Boxes: []BoxRecord{{ChanMeshUser: "demo"}}, DeviceCredentials: map[string]DeviceCredential{"demo": {Username: "demo", Password: "example", Server: ts.URL}}}
	f := frameSample{pid: 3, last: 20, fps: 30}
	r := playbackResult(f, f, "events 1 0\nage 7")
	r.compareRelay(roomChecks(s)["demo"])
	if r.Relay == nil || *r.Relay.PacketMS != 126 || r.EventAge == nil || *r.EventAge != 7 || r.Note != "A TV error and relay interruption occurred within 15 seconds of each other. Packets have resumed." {
		t.Fatal(r)
	}
}

func TestWorkspaceStatus(t *testing.T) {
	for _, row := range []struct {
		body string
		want bool
	}{
		{`{"Protocol":1,"Checks":{},"Version":3,"Streams":1,"Watching":false}`, true},
		{`{"Protocol":1,"Checks":{},"Version":3,"Streams":0}`, false},
		{`{"Protocol":1,"Checks":{},"Version":3,"Streams":-1,"Watching":false}`, false},
	} {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			u, p, _ := r.BasicAuth()
			if u != "demo" || p != "example" || r.URL.String() != "/player/status" {
				t.Error("unexpected request")
			}
			fmt.Fprint(w, row.body)
		}))
		s := AppState{ChanMesh: ChanMeshSettings{URL: ts.URL}, Boxes: []BoxRecord{{ChanMeshUser: "demo"}}, DeviceCredentials: map[string]DeviceCredential{"demo": {Username: "demo", Password: "example", Server: ts.URL}}}
		m, ok := roomChecks(s)["demo"]
		if ok != row.want || ok && (!m.Scoped || !m.Watching) {
			t.Error("incorrect status")
		}
		ts.Close()
	}
	if !playerTab("Guide") || playerTab("invalid") || playerTab("") {
		t.Error("invalid tab selection")
	}
}
