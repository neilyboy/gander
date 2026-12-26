package main

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestHomeTVBootstrap(t *testing.T) {
	old := dataDir
	dataDir = t.TempDir()
	defer func() { dataDir = old }()
	v := map[string]string{"LAN": "192.168.50.5", "Console": randHex(20), "Mesh": randHex(20), "VPN": randHex(20)}
	run := func() error { raw, _ := json.Marshal(v); return initHomeTV(strings.NewReader(string(raw))) }
	if err := run(); err != nil {
		t.Fatal(err)
	}
	if run() == nil || !newAuth(dataDir).check(v["Console"]) {
		t.Fatal("bootstrap overwrite or login failed")
	}
	raw, _ := os.ReadFile(statePath())
	for _, k := range []string{"Console", "Mesh", "VPN"} {
		if strings.Contains(string(raw), v[k]) {
			t.Fatal("plaintext in state")
		}
	}
	t.Setenv("GANDER_SUITE", "1")
	n := 0
	for _, app := range loadState().Catalog {
		if _, ok := suitePin(app); ok {
			n++
			app.Prerelease = true
			if _, ok := suitePin(app); ok {
				t.Fatal("preview overridden")
			}
		}
	}
	if n != 2 {
		t.Fatal("unexpected suite pins")
	}
}
