package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

func roomChecks(s AppState) map[string]meshStatus {
	base := strings.TrimRight(strings.TrimSpace(s.ChanMesh.URL), "/")
	u, err := url.Parse(base)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Scheme != "http" && u.Scheme != "https") {
		return nil
	}
	out := map[string]meshStatus{}
	seen := map[string]bool{}
	client := &http.Client{Transport: &http.Transport{Proxy: nil}, Timeout: 3 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	defer client.CloseIdleConnections()
	for _, box := range s.Boxes {
		user := chanmeshUsernameForBox(box, s.ChanMesh)
		cred := s.DeviceCredentials[user]
		if user == "" || user == "admin" || seen[user] || cred.Username != user || cred.Password == "" || cred.Server != base {
			continue
		}
		seen[user] = true
		req, e := http.NewRequest("GET", base+"/player/status", nil)
		if e != nil {
			continue
		}
		req.SetBasicAuth(user, cred.Password)
		resp, e := client.Do(req)
		if e != nil {
			continue
		}
		var v struct {
			meshStatus
			Relay    *relayReading
			Protocol int
			Watching *bool
			Streams  *int
			Version  *uint64
		}
		e = json.NewDecoder(io.LimitReader(resp.Body, 16384)).Decode(&v)
		resp.Body.Close()
		if resp.StatusCode != 200 || e != nil || v.Protocol != 1 || v.Watching == nil || v.Streams == nil || *v.Streams < 0 || v.Version == nil || v.Checks == nil {
			continue
		}
		out[user] = meshStatus{Scoped: true, Clock: v.Clock, Streams: *v.Streams, Watching: *v.Watching || *v.Streams > 0, Version: *v.Version, Checks: v.Checks, relay: v.Relay}
	}
	return out
}

func playerTab(value string) bool {
	switch value {
	case "Guide", "Favorites", "Sports", "Movies", "Series", "Search", "Settings":
		return true
	}
	return false
}
