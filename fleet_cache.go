package main

import (
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// The last "Check TVs" result is kept on disk so the overview can show when each
// TV was last seen after a page reload or a restart, without contacting any TV.
var fleetCacheLock sync.Mutex

func fleetCachePath() string { return filepath.Join(dataDir, "fleet-status.json") }

func rememberFleetDetails(rows []fleetBoxDetails) {
	if dataDir == "" || len(rows) == 0 {
		return
	}
	data, err := json.Marshal(rows)
	if err != nil {
		return
	}
	fleetCacheLock.Lock()
	defer fleetCacheLock.Unlock()
	path := fleetCachePath()
	if os.WriteFile(path+".new", data, 0o600) == nil {
		_ = os.Rename(path+".new", path)
	}
}

// lastFleetDetails returns the saved rows for TVs that are still registered.
func lastFleetDetails(targets []string) []fleetBoxDetails {
	fleetCacheLock.Lock()
	data, err := os.ReadFile(fleetCachePath())
	fleetCacheLock.Unlock()
	out := []fleetBoxDetails{}
	var rows []fleetBoxDetails
	if err != nil || json.Unmarshal(data, &rows) != nil {
		return out
	}
	known := map[string]bool{}
	for _, id := range targets {
		known[id] = true
	}
	for _, row := range rows {
		if known[row.IP] && row.CheckedAt > 0 {
			out = append(out, row)
		}
	}
	return out
}

type suiteLink struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}

// suiteLinks reads optional sibling apps from SUITE_LINKS, written as
// "Dashboard=http://server.lan/,Renewals=http://server.lan:8010/".
func suiteLinks(raw string) []suiteLink {
	out := []suiteLink{}
	for _, item := range strings.Split(raw, ",") {
		name, address, ok := strings.Cut(item, "=")
		name, address = strings.TrimSpace(name), strings.TrimSpace(address)
		u, err := url.Parse(address)
		if !ok || name == "" || len(name) > 40 || len(address) > 300 || err != nil || u.Host == "" || u.User != nil || (u.Scheme != "http" && u.Scheme != "https") {
			continue
		}
		out = append(out, suiteLink{name, u.String()})
		if len(out) == 12 {
			break
		}
	}
	return out
}

func workspaceLinks(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, map[string]any{"links": suiteLinks(os.Getenv("SUITE_LINKS"))})
}
