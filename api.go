package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func decodeBody(r *http.Request, v any) error {
	limit := int64(8 << 20)
	if _, ok := v.(*familyRequest); ok {
		limit = 14 << 20
	}
	return json.NewDecoder(http.MaxBytesReader(nil, r.Body, limit)).Decode(v)
}

func encodeRFC5987(value string) string {
	const attrChars = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789!#$&+-.^_`|~"
	var out strings.Builder
	for _, b := range []byte(value) {
		if strings.IndexByte(attrChars, b) >= 0 {
			out.WriteByte(b)
		} else {
			fmt.Fprintf(&out, "%%%02X", b)
		}
	}
	return out.String()
}

func contentDispositionFilename(name string) string {
	fallback := strings.Map(func(r rune) rune {
		if r < 32 || r == 127 || r > 126 {
			return '_'
		}
		return r
	}, name)
	fallback = strings.ReplaceAll(fallback, `\`, `\\`)
	fallback = strings.ReplaceAll(fallback, `"`, `\"`)
	return fmt.Sprintf(`attachment; filename="%s"; filename*=UTF-8''%s`, fallback, encodeRFC5987(name))
}

func opJSON(w http.ResponseWriter, op Operation) {
	if cur, ok := getOperation(op.ID); ok {
		writeJSON(w, cur)
		return
	}
	writeJSON(w, op)
}

func boxTargets() []string {
	state := loadState()
	out := make([]string, 0, len(state.Boxes))
	for _, b := range state.Boxes {
		if b.ID != "" {
			out = append(out, b.ID)
		}
	}
	return out
}

func rememberInspectedBox(info BoxInfo) error {
	if info.Target == "" {
		return errors.New("box target is empty")
	}
	rec := BoxRecord{
		ID: info.Target, Address: info.Target, Name: info.Name, Model: info.Model, Maker: info.Maker,
		Android: info.Android, SDK: info.SDK, Serial: info.Serial, ABI: info.ABI, Family: info.Family,
		UpdatedAt: time.Now().UnixMilli(), LastSeen: time.Now().UnixMilli(),
	}
	for _, existing := range loadState().Boxes {
		if existing.Serial != "" && existing.Serial == info.Serial && existing.Name != "" {
			rec.Name = existing.Name
			break
		}
	}
	return upsertBox(rec)
}

func connectAndRemember(address string, log logger) error {
	a, err := connect(address, func(m string) { log("  %s", m) })
	if err != nil {
		return err
	}
	info, err := inspect(a)
	if err != nil {
		return err
	}
	if err := rememberInspectedBox(info); err != nil {
		return err
	}
	log("  + remembered %s as %s", info.NameOrFallback(), info.Target)
	return nil
}

func (b BoxInfo) NameOrFallback() string {
	if b.Name != "" {
		return b.Name
	}
	if b.Model != "" {
		return b.Model
	}
	return b.Target
}

func registerAPI(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/boxes/reconnect", func(w http.ResponseWriter, r *http.Request) {
		var q struct{ Box, Address string }
		if decodeBody(r, &q) != nil || q.Box == "" || q.Address == "" {
			writeErr(w, errors.New("choose a saved TV and its current connect address"))
			return
		}
		opJSON(w, startOperation("reconnect-box", func(log logger) error { return reconnectSaved(q.Box, q.Address, log) }))
	})
	registerStudio(mux)
	registerFamily(mux)
	registerSetup(mux)
	registerPlanner(mux)
	mux.HandleFunc("GET /api/state", func(w http.ResponseWriter, r *http.Request) {
		s := loadState()
		s.ChanMesh.Password = ""
		s.VPN.Password = ""
		for key, cred := range s.DeviceCredentials {
			cred.Password = ""
			s.DeviceCredentials[key] = cred
		}
		writeJSON(w, s)
	})
	mux.HandleFunc("GET /api/bloat", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, bloatList()) })
	mux.HandleFunc("GET /api/boxes/debloat", func(w http.ResponseWriter, r *http.Request) {
		box := r.URL.Query().Get("box")
		if box == "" {
			writeErr(w, errors.New("box is required"))
			return
		}
		a, err := connect(box, func(string) {})
		if err != nil {
			writeErr(w, err)
			return
		}
		info, err := inspect(a)
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, info.Debloat)
	})
	mux.HandleFunc("GET /api/adb/discovered", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, discoverADB("")) })
	mux.HandleFunc("GET /api/operations", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, listOperations()) })
	mux.HandleFunc("GET /api/operation", func(w http.ResponseWriter, r *http.Request) {
		op, ok := getOperation(r.URL.Query().Get("id"))
		if !ok {
			writeErr(w, errors.New("operation not found"))
			return
		}
		writeJSON(w, op)
	})

	mux.HandleFunc("POST /api/boxes/pair", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		var body struct {
			Pair string `json:"pair"`
			Code string `json:"code"`
		}
		if err := decodeBody(r, &body); err != nil {
			writeErr(w, err)
			return
		}
		addr, err := familyAddress(body.Pair, nil)
		if err != nil || !strings.Contains(body.Pair, ":") || len(body.Code) != 6 || strings.Trim(body.Code, "0123456789") != "" {
			writeErr(w, errors.New("use the private pairing IP, port and six digits shown on the TV"))
			return
		}
		if !bench.TryLock() {
			writeErr(w, errAuditBusy)
			return
		}
		defer bench.Unlock()
		if _, err := pair(addr, body.Code); err != nil {
			writeErr(w, errors.New("pairing failed; reopen the TV pairing screen and try again"))
			return
		}
		writeJSON(w, map[string]string{"result": "Paired"})
	})

	mux.HandleFunc("POST /api/boxes/connect", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Address string `json:"address"`
		}
		if err := decodeBody(r, &body); err != nil {
			writeErr(w, err)
			return
		}
		op := startOperation("connect-box", func(log logger) error { return connectAndRemember(body.Address, log) })
		opJSON(w, op)
	})

	mux.HandleFunc("POST /api/boxes/inspect", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Box string `json:"box"`
		}
		if err := decodeBody(r, &body); err != nil {
			writeErr(w, err)
			return
		}
		op := startOperation("inspect-box", func(log logger) error { return connectAndRemember(body.Box, log) })
		opJSON(w, op)
	})

	mux.HandleFunc("POST /api/boxes/update", func(w http.ResponseWriter, r *http.Request) {
		var rec struct {
			ID           string   `json:"id"`
			Name         string   `json:"name"`
			Group        string   `json:"group"`
			Notes        string   `json:"notes"`
			DesiredApps  []string `json:"desiredApps"`
			ChanMeshUser *string  `json:"chanmeshUser"`
		}
		if err := decodeBody(r, &rec); err != nil {
			writeErr(w, err)
			return
		}
		if rec.ID == "" {
			writeErr(w, errors.New("box id required"))
			return
		}
		err := mutateState(func(s *AppState) error {
			for i := range s.Boxes {
				if s.Boxes[i].ID == rec.ID {
					s.Boxes[i].Name = rec.Name
					s.Boxes[i].Group = rec.Group
					s.Boxes[i].Notes = rec.Notes
					s.Boxes[i].DesiredApps = rec.DesiredApps
					if rec.ChanMeshUser != nil {
						s.Boxes[i].ChanMeshUser = *rec.ChanMeshUser
					}
					s.Boxes[i].UpdatedAt = time.Now().UnixMilli()
					return nil
				}
			}
			return errors.New("box not found")
		})
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, map[string]bool{"ok": true})
	})

	mux.HandleFunc("POST /api/boxes/forget", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Box string `json:"box"`
		}
		if err := decodeBody(r, &body); err != nil {
			writeErr(w, err)
			return
		}
		_ = mutateState(func(s *AppState) error {
			out := s.Boxes[:0]
			for _, b := range s.Boxes {
				if b.ID != body.Box && b.Address != body.Box {
					out = append(out, b)
				}
			}
			s.Boxes = out
			return nil
		})
		writeJSON(w, map[string]bool{"ok": true})
	})

	mux.HandleFunc("GET /api/boxes/details", func(w http.ResponseWriter, r *http.Request) {
		targets := boxTargets()
		if r.URL.Query().Get("cached") == "1" {
			writeJSON(w, map[string]any{"boxes": lastFleetDetails(targets), "cached": true})
			return
		}
		rows := fleetDetails(targets)
		rememberFleetDetails(rows)
		writeJSON(w, map[string]any{"boxes": rows})
	})
	mux.HandleFunc("GET /api/workspace", workspaceLinks)

	mux.HandleFunc("GET /api/boxes/screenshot", func(w http.ResponseWriter, r *http.Request) {
		box := r.URL.Query().Get("box")
		png, err := fleetScreenshot(box)
		if err != nil {
			writeErr(w, err)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(png)
	})

	mux.HandleFunc("POST /api/boxes/control", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Box    string   `json:"box"`
			Boxes  []string `json:"boxes,omitempty"`
			Action string   `json:"action"`
			Value  string   `json:"value,omitempty"`
		}
		if err := decodeBody(r, &body); err != nil {
			writeErr(w, err)
			return
		}
		targets := body.Boxes
		if len(targets) == 0 && body.Box != "" {
			targets = []string{body.Box}
		}
		if len(targets) == 0 {
			writeErr(w, errors.New("box required"))
			return
		}
		if body.Action == "tumble-tab" && (len(targets) != 1 || !playerTab(body.Value)) {
			writeErr(w, errors.New("choose one TV and a supported section"))
			return
		}
		op := startOperation("remote-control", func(log logger) error {
			for _, box := range targets {
				if err := fleetControl(box, body.Action, body.Value, log); err != nil {
					return err
				}
			}
			return nil
		})
		opJSON(w, op)
	})

	mux.HandleFunc("POST /api/provision", func(w http.ResponseWriter, r *http.Request) {
		var opts ProvisionOpts
		if err := decodeBody(r, &opts); err != nil {
			writeErr(w, err)
			return
		}
		if _, ok := boxByID(opts.IP); !ok {
			writeErr(w, errors.New("select a saved box or use Family setup"))
			return
		}
		op := startOperation("provision-box", func(log logger) error { return provision(opts, log) })
		opJSON(w, op)
	})

	mux.HandleFunc("POST /api/restore", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Box    string `json:"box"`
			Latest bool   `json:"latest"`
		}
		if err := decodeBody(r, &body); err != nil {
			writeErr(w, err)
			return
		}
		op := startOperation("restore-packages", func(log logger) error { return restore(body.Box, body.Latest, log) })
		opJSON(w, op)
	})

	mux.HandleFunc("GET /api/catalog", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, loadState().Catalog) })
	mux.HandleFunc("GET /api/catalog/status", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, catalogStatuses()) })
	mux.HandleFunc("POST /api/catalog/save", func(w http.ResponseWriter, r *http.Request) {
		var app CatalogApp
		if err := decodeBody(r, &app); err != nil {
			writeErr(w, err)
			return
		}
		app.Name = strings.TrimSpace(app.Name)
		if app.Name == "" {
			writeErr(w, errors.New("name required"))
			return
		}
		if app.ID == "" {
			app.ID = cleanID(app.Name)
		}
		app.ID = cleanID(app.ID)
		if app.HomeTile && homePackages[app.ID] == "" {
			check := app
			check.Enabled = true
			if tilePackage(app.ID, []CatalogApp{check}) == "" {
				writeErr(w, errors.New("use a unique non-launcher app ID and a valid Android package for Home"))
				return
			}
		}
		if app.Repo == "" && app.DirectURL == "" {
			writeErr(w, errors.New("GitHub repository or direct APK URL required"))
			return
		}
		app.ConfigProtocol = strings.TrimSpace(app.ConfigProtocol)
		app.ConfigActivity = strings.TrimSpace(app.ConfigActivity)
		if app.ConfigProtocol != "" && app.ConfigProtocol != "tumbletv-config" {
			writeErr(w, errors.New("unsupported config protocol"))
			return
		}
		if app.ConfigProtocol == "" {
			app.ConfigActivity = ""
		}
		if app.ConfigProtocol != "" && !strings.Contains(app.ConfigActivity, "/") {
			writeErr(w, errors.New("config protocol requires a full Android component such as package/.MainActivity"))
			return
		}
		app.SetupAutomation = strings.TrimSpace(app.SetupAutomation)
		if app.SetupAutomation != "" && app.SetupAutomation != "qlauncher" {
			writeErr(w, errors.New("unsupported setup automation"))
			return
		}
		err := mutateState(func(s *AppState) error {
			for i := range s.Catalog {
				if s.Catalog[i].ID == app.ID {
					s.Catalog[i] = app
					return nil
				}
			}
			s.Catalog = append(s.Catalog, app)
			return nil
		})
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, map[string]bool{"ok": true})
	})
	mux.HandleFunc("POST /api/catalog/delete", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			ID string `json:"id"`
		}
		if err := decodeBody(r, &body); err != nil {
			writeErr(w, err)
			return
		}
		for _, seed := range seedCatalog() {
			if seed.ID == body.ID {
				writeErr(w, errors.New("built-in entries can be disabled but not deleted"))
				return
			}
		}
		_ = mutateState(func(s *AppState) error {
			out := s.Catalog[:0]
			for _, app := range s.Catalog {
				if app.ID != body.ID {
					out = append(out, app)
				}
			}
			s.Catalog = out
			return nil
		})
		writeJSON(w, map[string]bool{"ok": true})
	})

	mux.HandleFunc("GET /api/config-adapters", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, loadState().ConfigAdapters) })
	mux.HandleFunc("POST /api/config-adapters/save", func(w http.ResponseWriter, r *http.Request) {
		var adapter ConfigAdapter
		if err := decodeBody(r, &adapter); err != nil {
			writeErr(w, err)
			return
		}
		if err := validateConfigAdapter(&adapter); err != nil {
			writeErr(w, err)
			return
		}
		err := mutateState(func(s *AppState) error {
			editIndex := -1
			for i := range s.ConfigAdapters {
				if s.ConfigAdapters[i].ID == adapter.ID {
					editIndex = i
					continue
				}
				if s.ConfigAdapters[i].AppID == adapter.AppID {
					return fmt.Errorf("app/folder %q already has adapter %q; edit that adapter and add the extension there", adapter.AppID, s.ConfigAdapters[i].ID)
				}
				if adapter.Enabled && s.ConfigAdapters[i].Enabled {
					for _, ext := range adapter.Extensions {
						for _, other := range s.ConfigAdapters[i].Extensions {
							if ext == other {
								return fmt.Errorf("extension %s is already claimed by adapter %q", ext, s.ConfigAdapters[i].ID)
							}
						}
					}
				}
			}
			if editIndex >= 0 {
				s.ConfigAdapters[editIndex] = adapter
			} else {
				s.ConfigAdapters = append(s.ConfigAdapters, adapter)
			}
			return nil
		})
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, map[string]bool{"ok": true})
	})
	mux.HandleFunc("POST /api/config-adapters/delete", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			ID string `json:"id"`
		}
		if err := decodeBody(r, &body); err != nil {
			writeErr(w, err)
			return
		}
		_ = mutateState(func(s *AppState) error {
			out := s.ConfigAdapters[:0]
			for _, adapter := range s.ConfigAdapters {
				if adapter.ID != body.ID {
					out = append(out, adapter)
				}
			}
			s.ConfigAdapters = out
			return nil
		})
		writeJSON(w, map[string]bool{"ok": true})
	})

	mux.HandleFunc("POST /api/catalog/install", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Box    string   `json:"box"`
			Apps   []string `json:"apps"`
			DryRun bool     `json:"dryRun,omitempty"`
		}
		if err := decodeBody(r, &body); err != nil {
			writeErr(w, err)
			return
		}
		op := startOperation("install-apps", func(log logger) error {
			a, err := connect(body.Box, func(m string) { log("  %s", m) })
			if err != nil {
				return err
			}
			installed, installErr := installCatalogApps(a, body.Apps, body.DryRun, true, log)
			if body.DryRun {
				return installErr
			}
			configErr := configureInstalledPlayers(a, body.Box, installed, log)
			if installErr != nil && configErr != nil {
				return fmt.Errorf("%v; %v", installErr, configErr)
			}
			if installErr != nil {
				return installErr
			}
			return configErr
		})
		opJSON(w, op)
	})

	registerRollouts(mux)

	mux.HandleFunc("GET /api/configs", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, listConfigArtifacts()) })
	mux.HandleFunc("POST /api/configs/upload", func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseMultipartForm(128 << 20); err != nil {
			writeErr(w, err)
			return
		}
		app := r.FormValue("app")
		file, header, err := r.FormFile("file")
		if err != nil {
			writeErr(w, err)
			return
		}
		defer file.Close()
		if err := saveArtifact(app, header.Filename, file); err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, map[string]bool{"ok": true})
	})
	mux.HandleFunc("GET /api/configs/download", func(w http.ResponseWriter, r *http.Request) {
		path, err := artifactPath(r.URL.Query().Get("app"), r.URL.Query().Get("name"))
		if err != nil {
			writeErr(w, err)
			return
		}
		filename := filepath.Base(path)
		w.Header().Set("Content-Disposition", contentDispositionFilename(filename))
		http.ServeFile(w, r, path)
	})
	mux.HandleFunc("POST /api/configs/delete", func(w http.ResponseWriter, r *http.Request) {
		var body struct{ App, Name string }
		if err := decodeBody(r, &body); err != nil {
			writeErr(w, err)
			return
		}
		path, err := artifactPath(body.App, body.Name)
		if err != nil {
			writeErr(w, err)
			return
		}
		if err := removeArtifact(path); err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, map[string]bool{"ok": true})
	})
	mux.HandleFunc("POST /api/configs/pull", func(w http.ResponseWriter, r *http.Request) {
		var body struct{ Box string }
		if err := decodeBody(r, &body); err != nil {
			writeErr(w, err)
			return
		}
		op := startOperation("pull-configs", func(log logger) error { return pullConfigArtifacts(body.Box, log) })
		opJSON(w, op)
	})
	mux.HandleFunc("POST /api/configs/push", func(w http.ResponseWriter, r *http.Request) {
		var body struct{ Box, App, Name string }
		if err := decodeBody(r, &body); err != nil {
			writeErr(w, err)
			return
		}
		op := startOperation("push-config", func(log logger) error { return pushConfigArtifact(body.Box, body.App, body.Name, log) })
		opJSON(w, op)
	})
	mux.HandleFunc("POST /api/configs/qlauncher/capture", func(w http.ResponseWriter, r *http.Request) {
		var body struct{ Box string }
		if err := decodeBody(r, &body); err != nil {
			writeErr(w, err)
			return
		}
		op := startOperation("capture-qlauncher", func(log logger) error { return qlauncherCapture(body.Box, log) })
		opJSON(w, op)
	})

	mux.HandleFunc("GET /api/settings/chanmesh", func(w http.ResponseWriter, r *http.Request) {
		cm := loadState().ChanMesh
		cm.Password = ""
		writeJSON(w, cm)
	})
	mux.HandleFunc("POST /api/settings/chanmesh", func(w http.ResponseWriter, r *http.Request) {
		var incoming ChanMeshSettings
		if err := decodeBody(r, &incoming); err != nil {
			writeErr(w, err)
			return
		}
		err := mutateState(func(s *AppState) error {
			if incoming.Password == "" {
				incoming.Password = s.ChanMesh.Password
			}
			s.ChanMesh = incoming
			return nil
		})
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, map[string]bool{"ok": true})
	})
	mux.HandleFunc("POST /api/chanmesh/test", func(w http.ResponseWriter, r *http.Request) {
		cm := loadState().ChanMesh
		if strings.TrimSpace(cm.URL) == "" {
			writeErr(w, errors.New("ChanMesh URL is not configured"))
			return
		}
		url := strings.TrimRight(cm.URL, "/") + "/"
		req, _ := http.NewRequest("GET", url, nil)
		if cm.Username != "" || cm.Password != "" {
			req.SetBasicAuth(cm.Username, cm.Password)
		}
		resp, err := httpc.Do(req)
		if err != nil {
			writeErr(w, err)
			return
		}
		defer resp.Body.Close()
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		writeJSON(w, map[string]any{"ok": resp.StatusCode < 500, "status": resp.Status, "url": url})
	})

	mux.HandleFunc("POST /api/fleet/desired/enforce", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Box  string   `json:"box"`
			Apps []string `json:"apps"`
		}
		if err := decodeBody(r, &body); err != nil {
			writeErr(w, err)
			return
		}
		apps := body.Apps
		if len(apps) == 0 {
			apps = loadState().DesiredApps
		}
		op := startOperation("enforce-desired-state", func(log logger) error { return enforceDesiredState(body.Box, apps, log) })
		opJSON(w, op)
	})

	mux.HandleFunc("POST /api/state/desired", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Apps []string `json:"apps"`
		}
		if err := decodeBody(r, &body); err != nil {
			writeErr(w, err)
			return
		}
		_ = mutateState(func(s *AppState) error {
			s.DesiredApps = body.Apps
			return nil
		})
		writeJSON(w, map[string]bool{"ok": true})
	})
}

func removeArtifact(path string) error {
	if path == "" || !strings.HasPrefix(path, dataDir) {
		return fmt.Errorf("invalid artifact path")
	}
	if err := os.Remove(artifactMetaPath(path)); err != nil && !os.IsNotExist(err) {
		return err
	}
	return os.Remove(path)
}
