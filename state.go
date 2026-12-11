package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type BoxRecord struct {
	ID           string   `json:"id"`
	Address      string   `json:"address"`
	Name         string   `json:"name,omitempty"`
	Group        string   `json:"group,omitempty"`
	Notes        string   `json:"notes,omitempty"`
	Model        string   `json:"model,omitempty"`
	Maker        string   `json:"maker,omitempty"`
	Android      string   `json:"android,omitempty"`
	SDK          string   `json:"sdk,omitempty"`
	Serial       string   `json:"serial,omitempty"`
	ABI          string   `json:"abi,omitempty"`
	Family       string   `json:"family,omitempty"`
	DesiredApps  []string `json:"desiredApps,omitempty"`
	ChanMeshUser string   `json:"chanmeshUser,omitempty"`
	AddedAt      int64    `json:"addedAt"`
	UpdatedAt    int64    `json:"updatedAt,omitempty"`
	LastSeen     int64    `json:"lastSeen,omitempty"`
}

type CatalogApp struct {
	ID             string   `json:"id"`
	Name           string   `json:"name"`
	Kind           string   `json:"kind"`
	Repo           string   `json:"repo,omitempty"`
	DirectURL      string   `json:"directUrl,omitempty"`
	PackageName    string   `json:"packageName,omitempty"`
	AssetMatch     string   `json:"assetMatch,omitempty"`
	License        string   `json:"license,omitempty"`
	Homepage       string   `json:"homepage,omitempty"`
	Notes          string   `json:"notes,omitempty"`
	Enabled        bool     `json:"enabled"`
	DefaultInstall bool     `json:"defaultInstall,omitempty"`
	DependsOn      []string `json:"dependsOn,omitempty"`
	Prerelease     bool     `json:"prerelease,omitempty"`
}

type ChanMeshSettings struct {
	URL              string `json:"url,omitempty"`
	Username         string `json:"username,omitempty"`
	Password         string `json:"password,omitempty"`
	SharedDeviceName string `json:"sharedDeviceName,omitempty"`
	AutoSync         bool   `json:"autoSync,omitempty"`
}

type DeviceCredential struct {
	Username  string `json:"username"`
	Server    string `json:"server,omitempty"`
	Password  string `json:"password,omitempty"`
	UpdatedAt int64  `json:"updatedAt,omitempty"`
}

type AppState struct {
	Boxes             []BoxRecord                 `json:"boxes"`
	Catalog           []CatalogApp                `json:"catalog"`
	DesiredApps       []string                    `json:"desiredApps,omitempty"`
	ChanMesh          ChanMeshSettings            `json:"chanmesh,omitempty"`
	DeviceCredentials map[string]DeviceCredential `json:"deviceCredentials,omitempty"`
	UpdatedAt         int64                       `json:"updatedAt,omitempty"`
	StateVersion      int                         `json:"stateVersion"`
}

func seedCatalog() []CatalogApp {
	return []CatalogApp{
		{ID: "qlauncher", Name: "QLauncher", Kind: "launcher", Repo: "cygnusx-1-org/qlauncher", PackageName: "org.cygnusx1.qlauncher", License: "GPL-3.0", Enabled: true, Notes: "Validated safe Home override path; accessibility service avoids disabling stock setup/Home packages."},
		{ID: "ltvlauncher", Name: "LTvLauncher", Kind: "launcher", Repo: "leanbitlab-org/LtvLauncher", AssetMatch: "universal", License: "GPL-3.0", Enabled: true, Notes: "Minimal privacy-focused FLauncher fork with architecture-specific and universal APKs."},
		{ID: "arclauncher", Name: "Arc Launcher", Kind: "launcher", Repo: "meddouribadis/arclauncher", AssetMatch: "universal", License: "GPL-3.0", Enabled: true, Notes: "LTvLauncher fork with a modern grid, video/slideshow wallpapers, and OLED screensaver care."},
		{ID: "lounge", Name: "Lounge", Kind: "launcher", Repo: "Gingerbreadfork/lounge", License: "MIT", Enabled: true, Notes: "Newer FOSS Android TV home screen focused on continue-watching, plugins, and local control."},
		{ID: "tumbletv", Name: "TumbleTV", Kind: "iptv", Repo: "neilyboy/tumbletv", PackageName: "tv.vanilla.live", License: "MIT", Enabled: true, DefaultInstall: true, Notes: "Your own player; signed public releases are published by GitHub automation."},
		{ID: "silo", Name: "Silo TV", Kind: "media", Repo: "Silo-Server/silo-android", PackageName: "org.siloserver.silo", AssetMatch: "tv", License: "AGPL-3.0", Enabled: true, DefaultInstall: true, Prerelease: true, Notes: "Native Android TV client for a self-hosted Silo media server; tracks the current public tester build because stable releases lag behind it."},
		{ID: "electriceel", Name: "Electric Eel", Kind: "media", Repo: "cygnusx-1-org/electriceel", PackageName: "org.cygnusx1.electriceel.stable", License: "MIT", Enabled: true, DefaultInstall: true, Notes: "Ad-free YouTube client for Android TV, forked from SmartTube."},
		{ID: "owntv", Name: "OwnTV", Kind: "iptv", Repo: "ahXN00/OwnTV", PackageName: "tv.own.owntv", License: "GPL-3.0", Enabled: true, Notes: "Native Android TV IPTV player with Xtream, M3U, Stalker, EPG, catch-up, ExoPlayer, and mpv."},
		{ID: "opentv", Name: "OpenTV", Kind: "iptv", Repo: "opentvproject/opentv", PackageName: "app.opentv", License: "GPL-3.0", Enabled: true, Notes: "Free open-source IPTV player for TV, Fire TV, phones, and tablets."},
		{ID: "tiviate", Name: "Tiviate", Kind: "iptv", Repo: "Amitk2108/tiviate", License: "GPL-3.0", Enabled: true, Notes: "Free TiviMate-style alternative; evaluate before making it a fleet default."},
		{ID: "tellybox", Name: "Tellybox", Kind: "iptv", Repo: "Jonesyj83/tellybox", License: "Apache-2.0", Enabled: true, Notes: "Small FOSS Android TV IPTV player candidate with M3U/Xtream, XMLTV, recording, and multiview."},
		{ID: "jellyfin", Name: "Jellyfin for Android TV", Kind: "media", Repo: "jellyfin/jellyfin-androidtv", PackageName: "org.jellyfin.androidtv", License: "GPL-2.0", Enabled: true, Notes: "Official open-source Jellyfin Android TV client."},
		{ID: "tv-file-picker", Name: "TV File Picker", Kind: "utility", Repo: "mcalago/tv-file-picker", PackageName: "com.mcanalagoz.tvpicker", License: "GPL-3.0", Enabled: true, Notes: "Useful on boxes whose stock DocumentsUI/file picker is missing or broken."},
	}
}

func defaultState() AppState {
	return AppState{Boxes: []BoxRecord{}, Catalog: seedCatalog(), StateVersion: 1}
}

var stateMu sync.Mutex

func statePath() string { return filepath.Join(dataDir, "state.json") }

func cleanID(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	for _, r := range s {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' || r == '_' {
			b.WriteRune(r)
		} else if r == ' ' || r == '.' {
			b.WriteByte('-')
		}
	}
	return b.String()
}

func mergeCatalogSeeds(in []CatalogApp) []CatalogApp {
	seen := map[string]bool{}
	out := make([]CatalogApp, 0, len(in)+len(seedCatalog()))
	for _, app := range in {
		app.ID = cleanID(app.ID)
		if app.ID == "opentv" && app.PackageName == "org.cygnusx1.electriceel.stable" && app.Repo == "opentvproject/opentv" && app.DirectURL == "" {
			app.PackageName = "app.opentv"
		}
		if app.ID == "" || seen[app.ID] {
			continue
		}
		seen[app.ID] = true
		out = append(out, app)
	}
	for _, app := range seedCatalog() {
		if !seen[app.ID] {
			out = append(out, app)
		}
	}
	return out
}

func normalizeState(s AppState) AppState {
	if s.Boxes == nil {
		s.Boxes = []BoxRecord{}
	}
	s.Catalog = mergeCatalogSeeds(s.Catalog)
	if s.ChanMesh.SharedDeviceName == "" {
		s.ChanMesh.SharedDeviceName = "gander-shared"
	}
	if s.StateVersion == 0 {
		s.StateVersion = 1
	}
	return s
}

func loadState() AppState {
	stateMu.Lock()
	defer stateMu.Unlock()
	return loadStateLocked()
}

func loadStateLocked() AppState {
	s := defaultState()
	if b, err := os.ReadFile(statePath()); err == nil {
		_ = json.Unmarshal(b, &s)
	}
	s = normalizeState(s)
	s.ChanMesh.Password = decryptSecret(s.ChanMesh.Password)
	for key, cred := range s.DeviceCredentials {
		cred.Password = decryptSecret(cred.Password)
		s.DeviceCredentials[key] = cred
	}
	return s
}

func saveState(s AppState) error {
	stateMu.Lock()
	defer stateMu.Unlock()
	return saveStateLocked(s)
}

func saveStateLocked(s AppState) error {
	s = normalizeState(s)
	s.UpdatedAt = time.Now().UnixMilli()
	s.ChanMesh.Password = encryptSecret(s.ChanMesh.Password)
	for key, cred := range s.DeviceCredentials {
		cred.Password = encryptSecret(cred.Password)
		s.DeviceCredentials[key] = cred
	}
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	tmp := statePath() + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, statePath())
}

func mutateState(fn func(*AppState) error) error {
	stateMu.Lock()
	defer stateMu.Unlock()
	s := loadStateLocked()
	if err := fn(&s); err != nil {
		return err
	}
	return saveStateLocked(s)
}

func boxByID(id string) (BoxRecord, bool) {
	for _, b := range loadState().Boxes {
		if b.ID == id || b.Address == id {
			return b, true
		}
	}
	return BoxRecord{}, false
}

func upsertBox(rec BoxRecord) error {
	return mutateState(func(s *AppState) error {
		if rec.ID == "" {
			rec.ID = rec.Address
		}
		for i := range s.Boxes {
			if s.Boxes[i].ID == rec.ID || s.Boxes[i].Address == rec.Address {
				if rec.Name == "" {
					rec.Name = s.Boxes[i].Name
				}
				if rec.Group == "" {
					rec.Group = s.Boxes[i].Group
				}
				if len(rec.DesiredApps) == 0 {
					rec.DesiredApps = s.Boxes[i].DesiredApps
				}
				if rec.ChanMeshUser == "" {
					rec.ChanMeshUser = s.Boxes[i].ChanMeshUser
				}
				if rec.Notes == "" {
					rec.Notes = s.Boxes[i].Notes
				}
				if rec.AddedAt == 0 {
					rec.AddedAt = s.Boxes[i].AddedAt
				}
				s.Boxes[i] = rec
				return nil
			}
		}
		if rec.AddedAt == 0 {
			rec.AddedAt = time.Now().UnixMilli()
		}
		s.Boxes = append(s.Boxes, rec)
		return nil
	})
}
