package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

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
