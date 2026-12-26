package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// Plans are never ADB targets or evidence of an enforced entitlement.
type remotePlan struct {
	ID, Device, Assigned, Peer          string
	Loaner                              bool
	Label, Profile, Lineup, Silo, Until string
	Streams                             int
	Revision                            int64
}

var peerRef = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._ -]{0,63}$`)

func bindPlan(rows []remotePlan, p *remotePlan, device string, remove bool) (int, error) {
	idx := -1
	p.Label = strings.TrimSpace(p.Label)
	p.Peer = strings.TrimSpace(p.Peer)
	p.Assigned = strings.TrimSpace(p.Assigned)
	if p.Assigned != "" && !labelOK.MatchString(p.Assigned) || p.Peer != "" && !peerRef.MatchString(p.Peer) {
		return -1, errors.New("enter a nickname and a peer name or ID, never a key")
	}
	for i, r := range rows {
		if (p.ID != "" && r.ID == p.ID) || (p.ID == "" && r.ID == "" && strings.EqualFold(p.Label, r.Label)) {
			idx = i
			continue
		}
		if strings.EqualFold(r.Label, p.Label) {
			return -1, errors.New("box name already in use")
		}
		if p.Peer != "" && strings.EqualFold(p.Peer, r.Peer) {
			return -1, errors.New("peer already assigned to another box")
		}
		if device != "" && device == r.Device {
			return -1, errors.New("this TV already has a remote plan")
		}
	}
	if idx < 0 && (remove || p.Revision != 0 || p.ID != "" || p.Device != "" || len(rows) >= 500) || idx >= 0 && (rows[idx].Revision != p.Revision || rows[idx].Device != p.Device) {
		return -1, errors.New("record changed; reload before editing")
	}
	if idx >= 0 && rows[idx].Peer != "" && (remove || p.Peer != rows[idx].Peer) {
		return -1, errors.New("confirm the old peer was revoked before unlinking")
	}
	if device != "" {
		if p.Device != "" && p.Device != device {
			return -1, errors.New("different TV; create a separate record")
		}
		p.Device = device
	}
	if p.Peer != "" && p.Device == "" {
		return -1, errors.New("verify a paired TV before recording a peer")
	}
	if p.ID == "" {
		var id [12]byte
		if _, err := rand.Read(id[:]); err != nil {
			return -1, err
		}
		p.ID = hex.EncodeToString(id[:])
	}
	return idx, nil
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
		var req struct {
			Plan                   remotePlan
			Address                string
			Remove, ConfirmRevoked bool
		}
		var verified BoxInfo
		if r.Method == "POST" {
			dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
			dec.DisallowUnknownFields()
			if dec.Decode(&req) != nil || dec.Decode(new(any)) != io.EOF || !req.Plan.valid() {
				writeErr(w, errors.New("check profile, labels, date and stream limit"))
				return
			}
			if req.Address != "" {
				bench.Lock()
				defer bench.Unlock()
				a, info, err := familyConnect(req.Address)
				if err != nil {
					writeErr(w, err)
					return
				}
				defer familyDisconnect(a)
				if info.Serial == "" || adbDeviceSerial(a) != normalizedSerial(info.Serial) {
					writeErr(w, errors.New("could not verify the TV"))
					return
				}
				verified = info
			}
		}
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
			p := req.Plan
			device := ""
			if verified.Serial != "" {
				if _, err := familyIdentity(verified, loadStateLocked().Boxes); err != nil {
					writeErr(w, err)
					return
				}
				book, err := readBook()
				_, known := book.Devices[recipientKey(verified.Serial)]
				if err != nil || known {
					writeErr(w, errors.New("check independent device membership"))
					return
				}
				device = recipientKey("remote:" + normalizedSerial(verified.Serial))[:24]
			}
			if req.ConfirmRevoked && p.ID != "" && p.Peer == "" && !req.Remove {
				for i := range plans {
					if plans[i].ID == p.ID {
						plans[i].Peer = ""
					}
				}
			}
			idx, err := bindPlan(plans, &p, device, req.Remove)
			if err != nil {
				writeErr(w, err)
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
