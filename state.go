package main

import (
	"encoding/json"
	"errors"
	"fmt"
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
	HomeTile        bool     `json:"homeTile,omitempty"`
	ID              string   `json:"id"`
	Name            string   `json:"name"`
	Kind            string   `json:"kind"`
	Repo            string   `json:"repo,omitempty"`
	DirectURL       string   `json:"directUrl,omitempty"`
	PackageName     string   `json:"packageName,omitempty"`
	AssetMatch      string   `json:"assetMatch,omitempty"`
	License         string   `json:"license,omitempty"`
	Homepage        string   `json:"homepage,omitempty"`
	Notes           string   `json:"notes,omitempty"`
	Enabled         bool     `json:"enabled"`
	DefaultInstall  bool     `json:"defaultInstall,omitempty"`
	DependsOn       []string `json:"dependsOn,omitempty"`
	Prerelease      bool     `json:"prerelease,omitempty"`
	ReplaceMismatch bool     `json:"replaceMismatch,omitempty"`
	ConfigProtocol  string   `json:"configProtocol,omitempty"`
	ConfigActivity  string   `json:"configActivity,omitempty"`
	SetupAutomation string   `json:"setupAutomation,omitempty"`
}

type ConfigAdapter struct {
	ID             string   `json:"id"`
	Name           string   `json:"name"`
	AppID          string   `json:"appId"`
	Enabled        bool     `json:"enabled"`
	Extensions     []string `json:"extensions"`
	SearchDirs     []string `json:"searchDirs"`
	CaptureDir     string   `json:"captureDir,omitempty"`
	RemoteDir      string   `json:"remoteDir,omitempty"`
	PackageMatch   string   `json:"packageMatch,omitempty"`
	ImportActivity string   `json:"importActivity,omitempty"`
	Automation     string   `json:"automation,omitempty"`
}

type ChanMeshSettings struct {
	URL              string `json:"url,omitempty"`
	Username         string `json:"username,omitempty"`
	Password         string `json:"password,omitempty"`
	SharedDeviceName string `json:"sharedDeviceName,omitempty"`
	AutoSync         bool   `json:"autoSync,omitempty"`
}

// VPNSettings points Gander at a wg-easy server so it can create one
// revocable WireGuard peer per box. The password is encrypted at rest.
type VPNSettings struct {
	URL       string `json:"url,omitempty"`
	Password  string `json:"password,omitempty"`
	HomeHosts string `json:"homeHosts,omitempty"`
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
	VPN               VPNSettings                 `json:"vpn,omitempty"`
	DeviceCredentials map[string]DeviceCredential `json:"deviceCredentials,omitempty"`
	ConfigAdapters    []ConfigAdapter             `json:"configAdapters"`
	UpdatedAt         int64                       `json:"updatedAt,omitempty"`
	StateVersion      int                         `json:"stateVersion"`
}

func seedCatalog() []CatalogApp {
	return []CatalogApp{
		{ID: "cannoli", Name: "Cannoli", Kind: "games", Repo: "CannoliHQ/cannoli", PackageName: "dev.cannoli.scorza", AssetMatch: "cannoli-", License: "GPL-3.0", Enabled: true, Notes: "Optional game frontend. Android 9+, ARM, 1.5 GiB free. Pair your controller and select a game folder on TV. No games included."},
		{ID: "gander-launcher", Name: "QLauncher (Gander build)", Kind: "launcher", Repo: "neilyboy/qlauncher", PackageName: "org.cygnusx1.qlauncher", License: "GPL-3.0", Enabled: true, SetupAutomation: "qlauncher", Notes: "QLauncher with one added setting that moves the clock to the left. Box setup prefers it. Signed with its own key, so it cannot replace an upstream build in place. Rebuild with tools/launcher/build.sh."},
		{ID: "qlauncher", Name: "QLauncher", Kind: "launcher", Repo: "cygnusx-1-org/qlauncher", PackageName: "org.cygnusx1.qlauncher", License: "GPL-3.0", Enabled: true, SetupAutomation: "qlauncher", Notes: "Validated safe Home override path; accessibility service avoids disabling stock setup/Home packages."},
		{ID: "ltvlauncher", Name: "LTvLauncher", Kind: "launcher", Repo: "leanbitlab-org/LtvLauncher", AssetMatch: "universal", License: "GPL-3.0", Enabled: true, Notes: "Minimal privacy-focused FLauncher fork with architecture-specific and universal APKs."},
		{ID: "arclauncher", Name: "Arc Launcher", Kind: "launcher", Repo: "meddouribadis/arclauncher", AssetMatch: "universal", License: "GPL-3.0", Enabled: true, Notes: "LTvLauncher fork with a modern grid, video/slideshow wallpapers, and OLED screensaver care."},
		{ID: "lounge", Name: "Lounge", Kind: "launcher", Repo: "Gingerbreadfork/lounge", License: "MIT", Enabled: true, Notes: "Newer FOSS Android TV home screen focused on continue-watching, plugins, and local control."},
		{ID: "tumbletv", Name: "TumbleTV", Kind: "iptv", Repo: "neilyboy/tumbletv", PackageName: "tv.vanilla.live", License: "MIT", Enabled: true, DefaultInstall: true, ReplaceMismatch: true, ConfigProtocol: "tumbletv-config", ConfigActivity: "tv.vanilla.live/.MainActivity", Notes: "Your own player; signed public releases are published by GitHub automation."},
		{ID: "silo", Name: "Silo TV", Kind: "media", Repo: "Silo-Server/silo-android", PackageName: "org.siloserver.silo", AssetMatch: "tv", License: "AGPL-3.0", Enabled: true, Prerelease: true, Notes: "Native Android TV client for a self-hosted Silo media server; tracks the current public tester build because stable releases lag behind it."},
		{ID: "electriceel", Name: "Electric Eel", Kind: "media", Repo: "cygnusx-1-org/electriceel", PackageName: "org.cygnusx1.electriceel.stable", License: "MIT", Enabled: true, DefaultInstall: true, Notes: "Ad-free YouTube client for Android TV, forked from SmartTube."},
		{ID: "owntv", Name: "OwnTV", Kind: "iptv", Repo: "ahXN00/OwnTV", PackageName: "tv.own.owntv", License: "GPL-3.0", Enabled: true, Notes: "Native Android TV IPTV player with Xtream, M3U, Stalker, EPG, catch-up, ExoPlayer, and mpv."},
		{ID: "opentv", Name: "OpenTV", Kind: "iptv", Repo: "opentvproject/opentv", PackageName: "app.opentv", License: "GPL-3.0", Enabled: true, Notes: "Free open-source IPTV player for TV, Fire TV, phones, and tablets."},
		{ID: "tiviate", Name: "Tiviate", Kind: "iptv", Repo: "Amitk2108/tiviate", PackageName: "app.tiviate", License: "GPL-3.0", Enabled: true, AssetMatch: "Tiviate-", Notes: "Family setup player. Recipients add their own playlists on the TV or by phone. No automatic ChanMesh setup."},
		{ID: "tellybox", Name: "Tellybox", Kind: "iptv", Repo: "Jonesyj83/tellybox", License: "Apache-2.0", Enabled: true, Notes: "Small FOSS Android TV IPTV player candidate with M3U/Xtream, XMLTV, recording, and multiview."},
		{ID: "jellyfin", Name: "Jellyfin for Android TV", Kind: "media", Repo: "jellyfin/jellyfin-androidtv", PackageName: "org.jellyfin.androidtv", License: "GPL-2.0", Enabled: true, Notes: "Official open-source Jellyfin Android TV client."},
		{ID: "tv-file-picker", Name: "TV File Picker", Kind: "utility", Repo: "mcalago/tv-file-picker", PackageName: "com.mcanalagoz.tvpicker", License: "GPL-3.0", Enabled: true, Notes: "Useful on boxes whose stock DocumentsUI/file picker is missing or broken."},
		{ID: "wireguard", Name: "WireGuard", Kind: "utility", DirectURL: "https://download.wireguard.com/android-client/com.wireguard.android-1.0.20260315.apk", PackageName: "com.wireguard.android", License: "Apache-2.0", Homepage: "https://www.wireguard.com/install/", Enabled: true, Notes: "Official WireGuard client. Box setup imports a home tunnel into it and keeps it always on."},
	}
}

func defaultConfigAdapters() []ConfigAdapter {
	broad := []string{"/sdcard/Documents", "/sdcard/Download", "/sdcard/Download/Gander"}
	qlauncherDirs := []string{"/sdcard/Documents", "/sdcard/Download", "/sdcard/Download/Gander", "/sdcard/Documents/QLauncher", "/sdcard/Download/QLauncher"}
	return []ConfigAdapter{
		{ID: "qlauncher", Name: "QLauncher backup import", AppID: "qlauncher", Enabled: true, Extensions: []string{".qlbackup", ".qltheme"}, SearchDirs: qlauncherDirs, CaptureDir: "/sdcard/Documents/QLauncher", RemoteDir: "/sdcard/Documents/QLauncher", PackageMatch: "qlauncher", ImportActivity: ".settings.backup.ImportActivity", Automation: "qlauncher"},
		{ID: "owntv", Name: "OwnTV backup files", AppID: "owntv", Enabled: true, Extensions: []string{".own"}, SearchDirs: broad, RemoteDir: "/sdcard/Download/Gander"},
		{ID: "nuvio", Name: "Nuvio backup files", AppID: "nuvio", Enabled: true, Extensions: []string{".nptv"}, SearchDirs: broad, RemoteDir: "/sdcard/Download/Gander"},
		{ID: "misc", Name: "Generic config files", AppID: "misc", Enabled: true, Extensions: []string{".plbackup", ".pltheme", ".json", ".zip", ".backup", ".bak", ".xml", ".ini", ".cfg"}, SearchDirs: broad, RemoteDir: "/sdcard/Download/Gander"},
	}
}

func defaultState() AppState {
	return AppState{Boxes: []BoxRecord{}, Catalog: seedCatalog(), ConfigAdapters: defaultConfigAdapters(), StateVersion: 1}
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
		if app.ID == "tiviate" && app.Repo == "Amitk2108/tiviate" && app.DirectURL == "" {
			if app.PackageName == "" {
				app.PackageName = "app.tiviate"
			}
			if app.AssetMatch == "" {
				app.AssetMatch = "Tiviate-"
			}
		}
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

func normalizedSerial(serial string) string {
	serial = strings.TrimSpace(strings.ReplaceAll(serial, "\r", ""))
	if serial == "" || strings.EqualFold(serial, "unknown") {
		return ""
	}
	return serial
}

func normalizeState(s AppState) AppState {
	if s.Boxes == nil {
		s.Boxes = []BoxRecord{}
	}
	for i := range s.Boxes {
		s.Boxes[i].Serial = normalizedSerial(s.Boxes[i].Serial)
	}
	s.Catalog = mergeCatalogSeeds(s.Catalog)
	for i := range s.Catalog {
		if s.Catalog[i].ID == "silo" {
			s.Catalog[i].DefaultInstall = false
		}
	}
	if s.StateVersion < 2 {
		for i, app := range s.Catalog {
			if app.ID == "tumbletv" && app.ConfigProtocol == "" && app.ConfigActivity == "" {
				s.Catalog[i].ReplaceMismatch = true
				s.Catalog[i].ConfigProtocol = "tumbletv-config"
				s.Catalog[i].ConfigActivity = "tv.vanilla.live/.MainActivity"
			}
			if app.ID == "qlauncher" && app.SetupAutomation == "" {
				s.Catalog[i].SetupAutomation = "qlauncher"
			}
		}
	}
	if s.ConfigAdapters == nil {
		s.ConfigAdapters = defaultConfigAdapters()
	}
	if s.ChanMesh.SharedDeviceName == "" {
		s.ChanMesh.SharedDeviceName = "gander-shared"
	}
	s.StateVersion = 2
	return s
}

func loadState() AppState {
	stateMu.Lock()
	defer stateMu.Unlock()
	return loadStateLocked()
}

func loadStateLocked() AppState {
	s := AppState{}
	if b, err := os.ReadFile(statePath()); err == nil {
		_ = json.Unmarshal(b, &s)
	}
	s = normalizeState(s)
	s.ChanMesh.Password = decryptSecret(s.ChanMesh.Password)
	s.VPN.Password = decryptSecret(s.VPN.Password)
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
	s.VPN.Password = encryptSecret(s.VPN.Password)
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

func sameBoxRecord(existing, rec BoxRecord) bool {
	if rec.ID != "" && (existing.ID == rec.ID || existing.Address == rec.ID) {
		return true
	}
	if rec.Address != "" && (existing.Address == rec.Address || existing.ID == rec.Address) {
		return true
	}
	return existing.Serial != "" && rec.Serial != "" && existing.Serial == rec.Serial
}

func mergeBoxRecordMetadata(dst *BoxRecord, src BoxRecord) {
	if dst.Name == "" {
		dst.Name = src.Name
	}
	if dst.Group == "" {
		dst.Group = src.Group
	}
	if len(dst.DesiredApps) == 0 {
		dst.DesiredApps = src.DesiredApps
	}
	if dst.ChanMeshUser == "" {
		dst.ChanMeshUser = src.ChanMeshUser
	}
	if dst.Notes == "" {
		dst.Notes = src.Notes
	}
	if dst.Model == "" {
		dst.Model = src.Model
	}
	if dst.Maker == "" {
		dst.Maker = src.Maker
	}
	if dst.Android == "" {
		dst.Android = src.Android
	}
	if dst.SDK == "" {
		dst.SDK = src.SDK
	}
	if dst.Serial == "" {
		dst.Serial = src.Serial
	}
	if dst.ABI == "" {
		dst.ABI = src.ABI
	}
	if dst.Family == "" {
		dst.Family = src.Family
	}
	if dst.AddedAt == 0 || (src.AddedAt != 0 && src.AddedAt < dst.AddedAt) {
		dst.AddedAt = src.AddedAt
	}
	if dst.LastSeen < src.LastSeen {
		dst.LastSeen = src.LastSeen
	}
}

func boxRecordMatchesTarget(box BoxRecord, target string) bool {
	return target != "" && (box.ID == target || box.Address == target)
}

// retargetBoxRecord updates the exact record whose endpoint moved. Unlike an
// upsert keyed only by the destination, it will not overwrite an unrelated box
// that happens to share a forwarded host. Exact duplicate records are merged
// only when their serials prove they are the same device.
func retargetBoxRecord(original, actual string) error {
	return retargetVerifiedBox(original, actual, "")
}

func retargetVerifiedBox(original, actual, serial string) error {
	if original == actual || original == "" || actual == "" {
		return nil
	}
	stateMu.Lock()
	defer stateMu.Unlock()
	s := loadStateLocked()
	source := -1
	matched := map[int]bool{}
	for i, box := range s.Boxes {
		if boxRecordMatchesTarget(box, original) {
			if source == -1 {
				source = i
			} else {
				matched[i] = true
			}
		}
	}
	if source == -1 {
		if serial != "" {
			return errors.New("saved TV no longer available")
		}
		return nil
	}
	for i, box := range s.Boxes {
		if i != source && boxRecordMatchesTarget(box, actual) {
			matched[i] = true
		}
	}
	canonical := s.Boxes[source]
	if serial != "" && canonical.Serial != serial {
		return errors.New("saved identity changed")
	}
	for i, box := range s.Boxes {
		if !matched[i] {
			continue
		}
		if canonical.Serial == "" || box.Serial == "" || canonical.Serial != box.Serial {
			return fmt.Errorf("cannot retarget %s to %s because a conflicting box record cannot be verified as the same device", original, actual)
		}
		mergeBoxRecordMetadata(&canonical, box)
	}
	canonical.ID = actual
	canonical.Address = actual
	canonical.UpdatedAt = time.Now().UnixMilli()
	out := make([]BoxRecord, 0, len(s.Boxes))
	for i, box := range s.Boxes {
		if matched[i] {
			continue
		}
		if i == source {
			box = canonical
		}
		out = append(out, box)
	}
	s.Boxes = out
	return saveStateLocked(s)
}

func upsertBox(rec BoxRecord) error {
	return mutateState(func(s *AppState) error {
		if rec.ID == "" {
			rec.ID = rec.Address
		}
		rec.Serial = normalizedSerial(rec.Serial)
		book, err := readBook()
		if err != nil {
			return err
		}
		if _, ok := book.Devices[recipientKey(rec.Serial)]; ok || (len(book.Devices) > 0 && rec.Serial == "") {
			return fmt.Errorf("verified household identity required; recipient TVs cannot join the fleet")
		}
		for _, existing := range s.Boxes {
			exactTarget := (rec.ID != "" && (existing.ID == rec.ID || existing.Address == rec.ID)) ||
				(rec.Address != "" && (existing.Address == rec.Address || existing.ID == rec.Address))
			if exactTarget && existing.Serial != "" && rec.Serial == "" {
				return fmt.Errorf("%s is already saved with a serial, but this device did not report one; refusing to replace identity information", rec.Address)
			}
			if exactTarget && existing.Serial != "" && rec.Serial != "" && existing.Serial != rec.Serial {
				return fmt.Errorf("%s is already saved for a different box; forgetting or rediscovering that conflicting record is required before saving this one", rec.Address)
			}
		}
		matched := map[int]bool{}
		for i := range s.Boxes {
			if sameBoxRecord(s.Boxes[i], rec) {
				matched[i] = true
				mergeBoxRecordMetadata(&rec, s.Boxes[i])
			}
		}
		if len(matched) > 0 {
			out := make([]BoxRecord, 0, len(s.Boxes)-len(matched)+1)
			inserted := false
			for i, box := range s.Boxes {
				if matched[i] {
					if !inserted {
						out = append(out, rec)
						inserted = true
					}
					continue
				}
				out = append(out, box)
			}
			s.Boxes = out
			return nil
		}
		if rec.AddedAt == 0 {
			rec.AddedAt = time.Now().UnixMilli()
		}
		s.Boxes = append(s.Boxes, rec)
		return nil
	})
}
