package main

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Plans are never ADB targets or evidence of an enforced entitlement.
type remotePlan struct {
	Loaner                              bool
	Label, Profile, Lineup, Silo, Until string
	Streams                             int
	Revision                            int64
}

func (p remotePlan) valid() bool {
	if p.Loaner && p.Profile != "guest" {
		return false
	}
	if !labelOK.MatchString(p.Label) || !labelOK.MatchString(p.Lineup) || p.Streams < 1 || p.Streams > 32 || p.Revision < 0 {
		return false
	}
	if p.Profile != "travel" && p.Profile != "guest" {
		return false
	}
	if p.Silo != "skip" && p.Silo != "own" && p.Silo != "dedicated" && !(p.Profile == "travel" && p.Silo == "household") {
		return false
	}
	if p.Until != "" {
		if _, err := time.Parse("2006-01-02", p.Until); err != nil {
			return false
		}
	}
	return true
}
func registerRemote(m *http.ServeMux) {
	handler := func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		stateMu.Lock()
		defer stateMu.Unlock()
		path := filepath.Join(dataDir, "remote-plans.json")
		plans := []remotePlan{}
		raw, e := os.ReadFile(path)
		if !os.IsNotExist(e) && (e != nil || json.Unmarshal(raw, &plans) != nil || plans == nil) {
			writeErr(w, errors.New("cannot read remote plans"))
			return
		}
		if r.Method == "POST" {
			var req struct {
				Plan   remotePlan
				Remove bool
			}
			dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
			dec.DisallowUnknownFields()
			if dec.Decode(&req) != nil || dec.Decode(new(any)) != io.EOF || !req.Plan.valid() {
				writeErr(w, errors.New("check profile, labels, date and stream limit"))
				return
			}
			p := req.Plan
			idx := -1
			for i, row := range plans {
				if strings.EqualFold(row.Label, p.Label) {
					idx = i
					break
				}
			}
			if (idx < 0 && (req.Remove || p.Revision != 0 || len(plans) >= 500)) || (idx >= 0 && plans[idx].Revision != p.Revision) {
				writeErr(w, errors.New("name in use or plan changed; reload before editing"))
				return
			}
			p.Revision = time.Now().UnixMilli()
			if p.Revision <= req.Plan.Revision {
				p.Revision = req.Plan.Revision + 1
			}
			if req.Remove {
				plans = append(plans[:idx], plans[idx+1:]...)
			} else if idx < 0 {
				plans = append(plans, p)
			} else {
				plans[idx] = p
			}
			b, err := json.Marshal(plans)
			if err != nil || os.WriteFile(path+".tmp", b, 0600) != nil || os.Rename(path+".tmp", path) != nil {
				writeErr(w, errors.New("cannot save remote plan"))
				return
			}
		}
		writeJSON(w, plans)
	}
	m.HandleFunc("GET /api/remote/plans", handler)
	m.HandleFunc("POST /api/remote/plans", handler)
}
