package main

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// Deliberately not a setupRequest. A profile cannot contain a device, peer,
// service address or login. Applying it only fills a form, never runs a job.
type boxTemplate struct {
	Reclaim   []string          `json:"reclaim,omitempty"`
	Extras    []string          `json:"extras,omitempty"`
	Household bool              `json:"household,omitempty"`
	Cleanup   bool              `json:"cleanup,omitempty"`
	Name      string            `json:"name"`
	Theme     *slateTheme       `json:"theme,omitempty"`
	Tiles     []string          `json:"tiles,omitempty"`
	Names     map[string]string `json:"names,omitempty"`
	VPN       *setupVPN         `json:"vpn,omitempty"`
	Live      bool              `json:"live"`
	Preview   bool              `json:"preview"`
	Silo      bool              `json:"silo"`
	Reboot    bool              `json:"reboot"`
}

var templateMu sync.Mutex

func (p boxTemplate) valid() error {
	if len(p.Reclaim) > 0 && (!p.Cleanup || p.Theme == nil || !validReclaim(p.Reclaim)) {
		return errors.New("review profile storage cleanup choices")
	}
	if p.Silo && oneOf("silo", p.Extras...) {
		return errors.New("choose Silo pairing or install only")
	}
	if p.Household && (p.Preview || p.Theme == nil && !p.Live) {
		return errors.New("household builds require Home or Live TV without preview updates")
	}
	if p.Name == "" || len(p.Name) > 64 || strings.ContainsAny(p.Name, "\r\n\t") {
		return errors.New("choose a short profile name")
	}
	if p.Theme == nil && (len(p.Tiles) > 0 || len(p.Names) > 0) {
		return errors.New("home row needs a theme")
	}
	if p.Theme == nil && !p.Live && p.VPN == nil && !p.Silo {
		return errors.New("select at least one service or theme")
	}
	seen := map[string]bool{}
	for _, id := range p.Tiles {
		if seen[id] {
			return errors.New("duplicate home app")
		}
		seen[id] = true
	}
	return (setupRequest{Address: "template", Theme: p.Theme, Tiles: p.Tiles, Names: p.Names, VPN: p.VPN, Extras: p.Extras}).check()
}

func registerTemplates(m *http.ServeMux) {
	handler := func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		templateMu.Lock()
		defer templateMu.Unlock()
		path := filepath.Join(dataDir, "box-profiles.json")
		list := []boxTemplate{}
		raw, err := os.ReadFile(path)
		if err == nil {
			err = json.Unmarshal(raw, &list)
		}
		if err != nil && !os.IsNotExist(err) {
			writeErr(w, errors.New("profiles could not be read; file left untouched"))
			return
		}
		if r.Method == "POST" {
			var req struct {
				Action  string      `json:"action"`
				Profile boxTemplate `json:"profile"`
			}
			d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10))
			d.DisallowUnknownFields()
			if d.Decode(&req) != nil || d.Decode(new(any)) != io.EOF {
				writeErr(w, errors.New("invalid profile fields"))
				return
			}
			p := req.Profile
			p.Name = strings.TrimSpace(p.Name)
			pos := -1
			for i, old := range list {
				if strings.EqualFold(old.Name, p.Name) {
					pos = i
					break
				}
			}
			if req.Action == "remove" && pos >= 0 {
				list = append(list[:pos], list[pos+1:]...)
			} else {
				if err := p.valid(); err != nil {
					writeErr(w, err)
					return
				}
				switch {
				case req.Action == "create" && pos < 0 && len(list) < 100:
					list = append(list, p)
				case req.Action == "replace" && pos >= 0:
					list[pos] = p
				default:
					writeErr(w, errors.New("profile list changed or full; refresh before saving"))
					return
				}
			}
			b, err := json.MarshalIndent(list, "", "  ")
			if err == nil {
				err = os.WriteFile(path+".tmp", b, 0600)
			}
			if err == nil {
				err = os.Rename(path+".tmp", path)
			}
			if err != nil {
				writeErr(w, errors.New("could not save profiles"))
				return
			}
		}
		writeJSON(w, list)
	}
	m.HandleFunc("GET /api/setup/profiles", handler)
	m.HandleFunc("POST /api/setup/profiles", handler)
}
