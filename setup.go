package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

// A box setup is everything picked on the Box setup screen. Deploy applies
// it in one run: apps, tunnel, live TV sign-in, home screen,
// restart, Silo phone pairing. Each part is optional and a nil part leaves the box as it is.
type setupRequest struct {
	Reclaim    []string          `json:"reclaim,omitempty"`
	Inspected  string            `json:"inspected,omitempty"`
	Extras     []string          `json:"extras,omitempty"`
	Baseline   string            `json:"baseline,omitempty"`
	Reviewed   []string          `json:"reviewed,omitempty"`
	Cleanup    bool              `json:"cleanup,omitempty"`
	PlayerOnly *sceneUpdate      `json:"playerOnly,omitempty"`
	Address    string            `json:"address"`
	Theme      *slateTheme       `json:"theme,omitempty"`
	Tiles      []string          `json:"tiles,omitempty"` // catalog ids, or "pkg:<package>" for an app already on the box
	Names      map[string]string `json:"names,omitempty"` // optional home row names, by tile
	VPN        *setupVPN         `json:"vpn,omitempty"`
	ChanMesh   *setupLiveTV      `json:"chanmesh,omitempty"`
	Silo       *setupSilo        `json:"silo,omitempty"`
	Reboot     bool              `json:"reboot"`
}

type setupVPN struct {
	Route    string `json:"route"` // "home": only home addresses use the tunnel. "all": everything does.
	Lockdown bool   `json:"lockdown"`
}

type setupLiveTV struct {
	User    string `json:"user"`    // ChanMesh device login; blank uses the shared one
	Preview bool   `json:"preview"` // use the newest TumbleTV preview build
}

type setupSilo struct {
	URL      string `json:"url"`
	Username string `json:"username"`
	Password string `json:"password,omitempty"` // legacy request: reject rather than type
}

// savedSetup is what Gander remembers per box, keyed by a hash of its serial.
type savedSetup struct {
	Review      *finishReview     `json:"review,omitempty"`
	SiloPending bool              `json:"siloPending,omitempty"`
	Extras      []string          `json:"extras,omitempty"`
	Name        string            `json:"name"`
	Address     string            `json:"address"`
	Theme       *slateTheme       `json:"theme,omitempty"`
	Tiles       []string          `json:"tiles,omitempty"`
	Names       map[string]string `json:"names,omitempty"`
	VPN         *setupVPN         `json:"vpn,omitempty"`
	PeerID      string            `json:"peerId,omitempty"`
	PeerName    string            `json:"peerName,omitempty"`
	ChanMesh    *setupLiveTV      `json:"chanmesh,omitempty"`
	SiloURL     string            `json:"siloUrl,omitempty"`
	SiloUser    string            `json:"siloUser,omitempty"`
	SiloPass    string            `json:"siloPass,omitempty"` // encrypted; never sent to the browser
	UpdatedAt   int64             `json:"updatedAt"`
}

var setupMu sync.Mutex

func setupsPath() string { return filepath.Join(dataDir, "setups.json") }

func readSetups() map[string]savedSetup {
	all, _ := loadSetups()
	return all
}

func loadSetups() (map[string]savedSetup, error) {
	out := map[string]savedSetup{}
	raw, err := os.ReadFile(setupsPath())
	if os.IsNotExist(err) {
		return out, nil
	}
	if err != nil || json.Unmarshal(raw, &out) != nil || out == nil {
		return nil, errors.New("saved setups unavailable; restore the local file before changing TVs")
	}
	return out, nil
}

func writeSetups(all map[string]savedSetup) error {
	raw, err := json.MarshalIndent(all, "", "  ")
	if err != nil {
		return err
	}
	tmp := setupsPath() + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, setupsPath())
}

func setupKey(serial string) string { return recipientKey("setup:" + serial)[:24] }

func updateSetup(serial string, fn func(*savedSetup)) error {
	setupMu.Lock()
	defer setupMu.Unlock()
	all, err := loadSetups()
	if err != nil {
		return err
	}
	rec := all[setupKey(serial)]
	fn(&rec)
	rec.UpdatedAt = time.Now().UnixMilli()
	all[setupKey(serial)] = rec
	return writeSetups(all)
}

func (r setupRequest) check() error {
	if len(r.Reclaim) > 0 {
		if !r.Cleanup || !validReclaim(r.Reclaim) || r.Theme == nil && (r.Silo != nil || r.ChanMesh != nil || r.VPN != nil || r.Reboot || r.Inspected != "") {
			return errors.New("review storage cleanup choices")
		}
	}
	if len(r.Extras) > 0 {
		if r.Theme == nil || len(r.Extras) > 12 {
			return errors.New("select Home and up to twelve install-only apps")
		}
		seen := map[string]bool{}
		for _, id := range r.Tiles {
			if pkg, ok := strings.CutPrefix(id, "pkg:"); ok {
				seen[pkg] = true
			} else if app, ok := catalogAppByID(id); ok {
				seen[app.PackageName] = true
			}
		}
		for _, id := range r.Extras {
			app, ok := catalogAppByID(id)
			if !ok || !app.Enabled || app.Kind == "launcher" || app.Kind == "utility" || !packageName.MatchString(app.PackageName) || seen[app.PackageName] || oneOf(id, r.Tiles...) || oneOf(id, "tumbletv", "qlauncher", "gander-launcher", "wireguard") || id == "silo" && r.Silo != nil {
				return errors.New("review duplicate or unavailable install-only app")
			}
			seen[app.PackageName] = true
		}
	}
	if r.Baseline != "" && (r.PlayerOnly != nil || (r.Theme == nil && r.ChanMesh == nil) || (r.ChanMesh != nil && r.ChanMesh.Preview)) {
		return errors.New("use household builds with Home or Live TV, without preview updates")
	}
	if r.Cleanup && r.PlayerOnly != nil {
		return errors.New("keep player updates separate from cleanup")
	}
	if strings.TrimSpace(r.Address) == "" {
		return errors.New("pick a box")
	}
	if r.PlayerOnly != nil && (!r.PlayerOnly.Theme.valid() || r.Theme != nil || len(r.Tiles) > 0 || len(r.Names) > 0 || r.VPN != nil || r.ChanMesh != nil || r.Silo != nil || r.Reboot) {
		return errors.New("player-only updates must be separate from box setup")
	}
	if r.Theme != nil {
		if !r.Theme.valid() {
			return errors.New("pick a scene, tone, shape, size and clock side")
		}
		if len(r.Tiles) == 0 || len(r.Tiles) > 12 {
			return errors.New("pick between one and twelve apps for the home row")
		}
	}
	for _, id := range r.Tiles {
		if pkg, own := strings.CutPrefix(id, "pkg:"); own {
			if !packageName.MatchString(pkg) {
				return fmt.Errorf("%q is not an app Gander can place on the home row", id)
			}
		} else if app, ok := catalogAppByID(id); !ok || !app.Enabled || app.PackageName == "" {
			return fmt.Errorf("%q is not an app Gander can place on the home row", id)
		}
	}
	for id, name := range r.Names {
		if !oneOf(id, r.Tiles...) || strings.TrimSpace(name) == "" || len(name) > 24 || strings.ContainsAny(name, "|\n\r") {
			return errors.New("home row names can be up to 24 characters")
		}
	}
	if r.VPN != nil {
		if r.VPN.Route != "home" && r.VPN.Route != "all" {
			return errors.New("pick what the tunnel should carry")
		}
		if r.VPN.Lockdown && r.VPN.Route != "all" {
			return errors.New("blocking traffic outside the tunnel only works when everything uses the tunnel")
		}
	}
	if r.ChanMesh != nil && r.ChanMesh.User != "" && cleanID(r.ChanMesh.User) != r.ChanMesh.User {
		return errors.New("use lowercase letters, digits and dashes for the live TV login")
	}
	if r.Silo != nil {
		if err := r.Silo.valid(); err != nil {
			return err
		}
	}
	return nil
}

var tileNames = map[string]string{"tumbletv": "Live TV", "tiviate": "Live TV", "electriceel": "YouTube", "silo": "Silo", "wireguard": "VPN"}

var packageName = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]*(\.[A-Za-z0-9_]+){1,8}$`)

// Names of common TV apps, so a box's own apps read well on the home row.
var knownApps = map[string]string{
	"com.netflix.ninja": "Netflix", "com.amazon.amazonvideo.livingroom": "Prime Video", "com.disney.disneyplus": "Disney+",
	"com.hulu.livingroomplus": "Hulu", "com.google.android.youtube.tvunplugged": "YouTube TV", "com.google.android.youtube.tv": "YouTube",
	"com.tubitv": "Tubi", "com.wbd.stream": "Max", "com.peacocktv.peacockandroid": "Peacock", "com.cbs.ott": "Paramount+",
	"com.apple.atve.androidtv.appletv": "Apple TV", "com.plexapp.android": "Plex", "com.haystack.android": "Haystack", "tv.pluto.android": "Pluto TV",
	"com.espn.gtv": "ESPN", "com.spotify.tv.android": "Spotify", "com.sling": "Sling TV", "com.roku.web.trc": "Roku Channel",
	"com.instagram.android": "Instagram", "com.instagram.tv": "Instagram", "com.fubotv.android": "Fubo", "com.philo.philo": "Philo", "com.discovery.discoveryplus.androidtv": "discovery+",
}

func appLabel(pkg string) string {
	if n := knownApps[pkg]; n != "" {
		return n
	}
	skip := map[string]bool{"android": true, "androidtv": true, "tv": true, "app": true, "stable": true, "livingroom": true, "leanback": true}
	parts := strings.Split(pkg, ".")
	for i := len(parts) - 1; i > 0; i-- {
		if !skip[strings.ToLower(parts[i])] {
			return strings.ToUpper(parts[i][:1]) + parts[i][1:]
		}
	}
	return pkg
}

type boxApp struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Off  bool   `json:"off,omitempty"`
}

// switchedOff reports the third-party apps a person has turned off on the box.
// They stay installed, so the home row can offer them and turn them back on.
func switchedOff(a ADB) map[string]bool {
	out, _ := a.sh("pm", "list", "packages", "-d", "-3", "--user", "0")
	off := map[string]bool{}
	for _, line := range strings.Split(out, "\n") {
		if pkg := strings.TrimPrefix(strings.TrimSpace(line), "package:"); packageName.MatchString(pkg) {
			off[pkg] = true
		}
	}
	return off
}

// declaresTVLauncher is true when a switched-off app would appear on a TV home
// row once it is on again.
func declaresTVLauncher(a ADB, pkg string) bool {
	out, _ := a.sh("dumpsys", "package", pkg)
	return strings.Contains(out, "android.intent.category.LEANBACK_LAUNCHER")
}

// boxOwnApps lists the TV apps already on a box that are not Gander's own.
func boxOwnApps(a ADB) ([]boxApp, error) {
	third, err := a.sh("pm", "list", "packages", "-3")
	if err != nil {
		return nil, err
	}
	managed := map[string]bool{wireguardPackage: true, pickerPackage: true}
	for _, app := range loadState().Catalog {
		if app.PackageName != "" {
			managed[app.PackageName] = true
		}
	}
	off := switchedOff(a)
	out := []boxApp{}
	for _, line := range strings.Split(third, "\n") {
		pkg := strings.TrimPrefix(strings.TrimSpace(line), "package:")
		if !packageName.MatchString(pkg) || managed[pkg] {
			continue
		}
		if off[pkg] {
			if declaresTVLauncher(a, pkg) {
				out = append(out, boxApp{ID: "pkg:" + pkg, Name: appLabel(pkg), Off: true})
			}
			continue
		}
		if launchComponent(a, pkg) == "" {
			continue
		}
		out = append(out, boxApp{ID: "pkg:" + pkg, Name: appLabel(pkg)})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

func launchComponent(a ADB, pkg string) string {
	out, _ := a.sh("cmd", "package", "resolve-activity", "--brief", "-c", "android.intent.category.LEANBACK_LAUNCHER", pkg)
	lines := strings.Split(strings.TrimSpace(out), "\n")
	last := strings.TrimSpace(lines[len(lines)-1])
	if strings.HasPrefix(last, pkg+"/") {
		return last
	}
	return ""
}

// installBuild puts one specific catalog build on the box unless that exact
// file is already installed.
func installBuild(a ADB, app CatalogApp, log logger) error {
	abi, _ := a.sh("getprop", "ro.product.cpu.abi")
	rel, err := latestReleaseForApp(app)
	if err != nil {
		return err
	}
	asset := chooseAPKAsset(rel.Assets, abi, app.AssetMatch)
	if asset == nil {
		return fmt.Errorf("%s %s has no installable file", app.Name, rel.Tag)
	}
	path, err := downloadFile(asset.URL, filepath.Join(dataDir, "downloads", app.ID+"-"+rel.Tag))
	if err != nil {
		return err
	}
	if apkPackageName(path) != app.PackageName {
		return fmt.Errorf("%s %s is not the expected app", app.Name, rel.Tag)
	}
	if present, _ := packageInstalledForUser(a, app.PackageName); present {
		if hash, err := installedPackageAPKHash(a, app.PackageName); err == nil && hash == fileSHA256(path) {
			log("  + %s %s is already installed", app.Name, rel.Tag)
			return nil
		}
	}
	out, err := a.run(8*time.Minute, "install", "-r", "-g", path)
	if err != nil || !strings.Contains(out, "Success") {
		return fmt.Errorf("installing %s %s failed: %s", app.Name, rel.Tag, strings.TrimSpace(out))
	}
	log("  + %s %s installed", app.Name, rel.Tag)
	return nil
}

func runSetup(r setupRequest, log logger) error {
	if err := r.check(); err != nil {
		return err
	}
	bench.Lock()
	defer bench.Unlock()
	if r.PlayerOnly != nil {
		return updateScenePlayer(r.Address, *r.PlayerOnly, log)
	}
	setupMu.Lock()
	_, readErr := loadSetups()
	setupMu.Unlock()
	if readErr != nil {
		return readErr
	}
	if r.Cleanup && r.Theme == nil {
		b, e := householdRecord(r.Address)
		if e != nil {
			return e
		}
		if r.Theme == nil && r.VPN == nil && r.Silo == nil && r.ChanMesh == nil && !r.Reboot {
			a, e := connect(b.Address, func(string) {})
			if e != nil {
				return errors.New("TV unavailable")
			}
			if len(r.Reclaim) > 0 {
				return reclaimStorage(a, b, r.Tiles, r.Reclaim, log)
			}
			if r.Reviewed == nil {
				return errors.New("compare the box before cleanup")
			}
			return cleanupSetup(a, b, r.Tiles, r.Reviewed, log)
		}
	}
	log("==> Connecting to selected TV")
	var a ADB
	var info BoxInfo
	var err error
	if _, saved := boxByID(normalizeTarget(r.Address)); !saved || r.Inspected != "" {
		if r.Inspected == "" {
			return errors.New("inspect the new TV before deploying")
		}
		a, info, err = familyConnect(r.Address)
		if err == nil {
			var proof string
			proof, _, err = newBoxCheck(a, info, r.Theme != nil)
			if err != nil || proof != r.Inspected {
				familyDisconnect(a)
				return errors.New("new TV or readiness changed; inspect again")
			}
		}
	} else {
		a, err = connect(r.Address, func(m string) { log("  %s", m) })
		if err == nil {
			info, err = inspect(a)
		}
	}
	if err != nil {
		return err
	}
	if info.Serial == "" || adbDeviceSerial(a) != normalizedSerial(info.Serial) {
		return errors.New("could not verify which box this is")
	}
	if !info.SetupDone {
		return errors.New("finish the box's on-screen setup first")
	}
	if r.Inspected != "" {
		if r.Baseline != "" {
			if err := applySetupPins(a, r, info.Serial, true, func(string, ...any) {}); err != nil {
				return err
			}
		}
		a = preferPersistentADBTarget(a, func(m string) { log("  %s", m) })
	}
	r.Address = a.target
	info.Target = a.target
	if media, e := a.sh("dumpsys", "media_session"); e != nil || strings.TrimSpace(media) == "" || strings.Contains(media, "Permission Denial") {
		return errors.New("cannot confirm this box is idle; setup was not started")
	} else if activeMedia.MatchString(media) {
		return errors.New("media is playing or loading; stop playback before deploying")
	}
	if hold := audioHold(a.sh("dumpsys", "audio")); hold != "" {
		return errors.New(hold + "; setup was not started")
	}
	stateMu.Lock()
	book, bookErr := readBook()
	stateMu.Unlock()
	if _, blocked := book.Devices[recipientKey(normalizedSerial(info.Serial))]; blocked || bookErr != nil {
		return errors.New("verify household membership before setup")
	}
	{
		if known, ok := boxByID(info.Target); ok && normalizedSerial(known.Serial) != normalizedSerial(info.Serial) {
			return errors.New("saved TV identity changed; verify it before deployment")
		}
	}
	if adbDeviceSerial(a) != info.Serial {
		return errors.New("TV identity changed before enrollment")
	}
	if err := rememberInspectedBox(info); err != nil {
		return err
	}
	if r.Inspected != "" {
		log("  + New household TV enrolled. For retries, choose it from saved TVs.")
	}
	box, _ := boxByID(info.Target)
	if _, e := householdRecord(r.Address); e != nil {
		return e
	}
	if r.Baseline != "" {
		if err := applySetupPins(a, r, normalizedSerial(info.Serial), false, log); err != nil {
			return err
		}
	}
	name := box.Name
	if name == "" {
		name = info.NameOrFallback()
	}
	log("  + %s (%s, Android %s)", name, info.Model, info.Android)
	if err := updateSetup(info.Serial, func(s *savedSetup) { s.Name, s.Address = name, info.Target }); err != nil {
		return err
	}
	do := func(desc string, args ...string) error {
		out, err := a.sh(args...)
		if err != nil {
			return fmt.Errorf("%s: %v", desc, err)
		}
		if strings.Contains(out, "Failure") || strings.Contains(out, "Error") {
			return fmt.Errorf("%s: %s", desc, out)
		}
		return nil
	}
	problems := []string{}
	fail := func(step string, err error) {
		problems = append(problems, step+": "+err.Error())
		log("  ! %s: %v", step, err)
	}

	// Apps every chosen part needs.
	if r.Silo != nil && r.Baseline == "" {
		app, ok := catalogAppByID("silo")
		if !ok || !app.Enabled || app.PackageName != siloPackage || app.Repo != "Silo-Server/silo-android" || app.DirectURL != "" {
			return errors.New("check the official Silo TV catalog entry")
		}
		if err := installBuild(a, app, log); err != nil {
			return err
		}
	}
	want := []string{}
	need := func(ids ...string) {
		for _, id := range ids {
			if r.Baseline != "" && (id == "qlauncher" || id == "tumbletv" || portableApps[id] != "") {
				continue
			}
			if !oneOf(id, want...) {
				want = append(want, id)
			}
		}
	}
	if r.Theme != nil {
		need(homeLauncher().ID)
	}
	if r.VPN != nil {
		need("wireguard", "tv-file-picker")
	}
	for _, id := range append(append([]string{}, r.Tiles...), r.Extras...) {
		if id == "silo" && r.Silo != nil {
			continue
		}
		if !strings.HasPrefix(id, "pkg:") && (id != "tumbletv" || r.ChanMesh == nil) {
			need(id)
		}
	}
	if len(want) > 0 {
		log("==> Installing what this setup needs")
		if _, err := installCatalogApps(a, want, false, false, log); err != nil {
			return fmt.Errorf("apps: %w", err)
		}
	}
	for _, id := range r.Extras {
		app, _ := catalogAppByID(id)
		if ok, e := packageInstalledForUser(a, app.PackageName); !ok || e != nil {
			return errors.New("check install-only apps before continuing")
		}
		log("  + Installed off the Home row: %s", app.Name)
	}

	if r.VPN != nil {
		log("==> Home tunnel")
		if err := setupTunnel(a, info, name, *r.VPN, r.Silo, log); err != nil {
			fail("tunnel", err)
		} else {
			if err := updateSetup(info.Serial, func(s *savedSetup) { v := *r.VPN; s.VPN = &v }); err != nil {
				return err
			}
		}
	}

	if r.ChanMesh != nil {
		log("==> Live TV")
		if err := setupLivePlayer(a, info, *r.ChanMesh, r.Baseline, log); err != nil {
			fail("live TV", err)
		} else {
			if err := updateSetup(info.Serial, func(s *savedSetup) { v := *r.ChanMesh; s.ChanMesh = &v }); err != nil {
				return err
			}
			if r.Theme == nil {
				setupMu.Lock()
				previous := readSetups()[setupKey(info.Serial)].Theme
				setupMu.Unlock()
				if previous != nil {
					if !syncScene(a, *previous, log) && os.Getenv("GANDER_SUITE") == "1" {
						fail("scene", errors.New("player did not confirm the saved scene"))
					}
				}
			}
		}
	}

	if r.Theme != nil {
		log("==> Home screen")
		if err := setupHome(a, *r.Theme, r.Tiles, r.Names, do, log); err != nil {
			fail("home screen", err)
		} else {
			if err := updateSetup(info.Serial, func(s *savedSetup) {
				t := *r.Theme
				s.Theme, s.Tiles, s.Names, s.Extras, s.Review = &t, r.Tiles, r.Names, r.Extras, nil
			}); err != nil {
				return err
			}
			if ok, _ := packageInstalledForUser(a, "tv.vanilla.live"); ok {
				if !syncScene(a, *r.Theme, log) && (r.Baseline != "" || os.Getenv("GANDER_SUITE") == "1") {
					fail("scene", errors.New("player did not confirm matching scene"))
				}
			} else if r.ChanMesh != nil && os.Getenv("GANDER_SUITE") == "1" {
				fail("scene", errors.New("could not verify the configured player"))
			}
		}
	}

	if r.Cleanup {
		if len(problems) > 0 {
			return errors.New("earlier setup steps failed; cleanup and restart skipped")
		}
		ids := append(append([]string{}, r.Tiles...), r.Extras...)
		if len(r.Reclaim) > 0 {
			if err := reclaimStorage(a, box, ids, r.Reclaim, log); err != nil {
				return err
			}
		} else if err := cleanupSetup(a, box, ids, nil, log); err != nil {
			return fmt.Errorf("factory cleanup: %w", err)
		}
	}
	if len(problems) > 0 {
		return warningErr("setup paused before restart: " + strings.Join(problems, "; "))
	}
	verifyHome := r.Baseline != "" && r.Theme != nil
	before := 0
	if verifyHome {
		review := &finishReview{Tunnel: r.Reboot && r.VPN != nil, Silo: r.Silo != nil, Restart: r.Reboot}
		if r.Reboot {
			before = bootCount(a)
			review.Before = before
		}
		if err := updateSetup(info.Serial, func(s *savedSetup) { s.Review = review }); err != nil {
			return err
		}
	}
	if r.Reboot {
		log("==> Restarting the box")
		time.Sleep(8 * time.Second)
		if adbDeviceSerial(a) != box.Serial {
			return errors.New("TV identity changed before restart")
		}
		if out, err := a.run(20*time.Second, "reboot"); err != nil {
			fail("restart", fmt.Errorf("%v %s", err, strings.TrimSpace(out)))
		} else if err := waitForBox(a, log); err != nil {
			fail("restart", err)
		} else if adbDeviceSerial(a) != box.Serial {
			return errors.New("verify TV identity after restart")
		} else if before > 0 && bootCount(a) <= before {
			return warningErr("restart not confirmed; use Verify saved Home after Android finishes starting")
		} else if r.VPN != nil {
			up := false
			for i := 0; i < 20 && !up; i++ {
				time.Sleep(3 * time.Second)
				up = tunnelUp(a)
			}
			if up {
				log("  + tunnel came back on by itself after the restart")
			} else {
				fail("tunnel", errors.New("the tunnel did not come back after the restart"))
			}
		}
	}
	if len(problems) > 0 {
		return warningErr(strings.Join(problems, "; "))
	}
	if verifyHome {
		if err := verifySetupHome(a, box, r, log); err != nil {
			return err
		}
		if err := updateSetup(info.Serial, finishHomeReview); err != nil {
			return err
		}
	}
	if r.Silo != nil {
		log("==> Silo")
		err := func() error {
			if adbDeviceSerial(a) != normalizedSerial(info.Serial) {
				return errors.New("box identity changed before Silo sign-in")
			}
			setupMu.Lock()
			previous := readSetups()[setupKey(info.Serial)].SiloURL
			setupMu.Unlock()
			pending := false
			if err := prepareSilo(a, *r.Silo, previous, &pending, log); err != nil {
				return err
			}
			if adbDeviceSerial(a) != info.Serial {
				return errors.New("TV identity changed during Silo setup")
			}
			return updateSetup(info.Serial, func(rec *savedSetup) {
				rec.SiloURL, rec.SiloPending = r.Silo.URL, pending
				if rec.Review != nil {
					rec.Review.Silo = false
					if rec.Review.HomeChecked {
						rec.Review = nil
					}
				}
			})
		}()
		if err != nil {
			fail("Silo", err)
		}
	}

	if len(problems) > 0 {
		return warningErr("setup finished with problems: " + strings.Join(problems, "; "))
	}
	log("Done.")
	return nil
}

func waitForBox(a ADB, log logger) error {
	time.Sleep(20 * time.Second)
	for i := 0; i < 40; i++ {
		_, _ = adbConnect(ADB{path: a.path}, a.target)
		if out, err := a.sh("getprop", "sys.boot_completed"); err == nil && strings.TrimSpace(out) == "1" {
			log("  + the box is back")
			time.Sleep(6 * time.Second)
			return nil
		}
		time.Sleep(5 * time.Second)
	}
	return errors.New("the box did not come back within four minutes")
}

func setupTunnel(a ADB, info BoxInfo, name string, v setupVPN, silo *setupSilo, log logger) error {
	state := loadState()
	wg, err := newWGEasy(state.VPN)
	if err != nil {
		return err
	}
	setupMu.Lock()
	saved := readSetups()[setupKey(info.Serial)]
	setupMu.Unlock()
	var peer wgPeer
	found := false
	if saved.PeerID != "" {
		if peer, found, err = wg.peer(saved.PeerID); err != nil {
			return err
		}
		if found {
			log("  reusing this box's existing peer %q", peer.Name)
		}
	}
	if !found {
		peerName := "Gander " + name
		if peer, err = wg.create(peerName); err != nil {
			return err
		}
		log("  + created peer %q", peer.Name)
		if err := updateSetup(info.Serial, func(s *savedSetup) { s.PeerID, s.PeerName = peer.ID, peer.Name }); err != nil {
			return err
		}
	}
	if !peer.Enabled {
		return errors.New("enable this TV's existing peer in the VPN manager before setup")
	}
	conf, err := wg.config(peer.ID)
	if err != nil {
		return err
	}
	probe := privateHost(state.ChanMesh.URL)
	if v.Route == "home" {
		extra := []string{probe, state.VPN.HomeHosts}
		if silo != nil {
			extra = append(extra, privateHost(silo.URL))
		}
		routes, err := homeRoutes(extra...)
		if err != nil {
			return err
		}
		if conf, err = splitTunnel(conf, routes); err != nil {
			return err
		}
		log("  only home addresses use the tunnel: %s", strings.Join(routes, ", "))
	} else {
		log("  everything on this box uses the tunnel")
	}
	lockdown := v.Lockdown
	if adbDeviceSerial(a) != info.Serial {
		return errors.New("TV changed before VPN setup")
	}
	started := time.Now()
	if err := installTunnel(a, conf, false, log); err != nil {
		return err
	}
	// Prove the tunnel carries traffic before anything depends on it.
	connected := false
	for i := 0; i < 8 && !connected; i++ {
		time.Sleep(2 * time.Second)
		if probe != "" {
			_, _ = a.sh("ping", "-c", "1", "-W", "2", probe)
		}
		if p, ok, err := wg.peer(peer.ID); err == nil && ok && freshTunnelHandshake(peer, p, started, time.Now()) && adbDeviceSerial(a) == info.Serial && tunnelUp(a) {
			connected = true
		}
	}
	if !connected {
		if lockdown {
			log("  ! traffic outside the tunnel was left allowed, because the tunnel is not proven yet")
		}
		return warningErr("the tunnel is installed and always on, but the home server has not seen it connect yet. From inside the home network this depends on the router; test it from another network")
	}
	log("  + the home server sees this box through the tunnel")
	if lockdown {
		if adbDeviceSerial(a) != info.Serial {
			return errors.New("TV changed before VPN lockdown")
		}
		if _, err := a.sh("settings", "put", "secure", "always_on_vpn_lockdown", "1"); err != nil {
			return warningErr("could not enable VPN lockdown")
		}
		if got, err := a.sh("settings", "get", "secure", "always_on_vpn_lockdown"); err != nil || got != "1" {
			return warningErr("check VPN lockdown on the TV")
		}
		log("  + traffic outside the tunnel is blocked")
	}
	return nil
}

func setupLivePlayer(a ADB, info BoxInfo, v setupLiveTV, baseline string, log logger) error {
	app, ok := catalogAppByID("tumbletv")
	if !ok || !app.Enabled || app.PackageName == "" {
		return errors.New("TumbleTV is not in the app catalog")
	}
	if v.Preview {
		app.Prerelease = true
	}
	if baseline == "" {
		if err := installBuild(a, app, log); err != nil {
			return err
		}
	}
	user := cleanID(v.User)
	if err := mutateState(func(s *AppState) error {
		for i := range s.Boxes {
			if s.Boxes[i].ID == info.Target {
				s.Boxes[i].ChanMeshUser = user
				return nil
			}
		}
		return errors.New("this box is not in the inventory")
	}); err != nil {
		return err
	}
	box, _ := boxByID(info.Target)
	if !loadState().ChanMesh.AutoSync {
		return errors.New("switch on ChanMesh sign-in under Integrations first")
	}
	return syncPlayerWithPolicy(a, box, app, app.PackageName, log, false, baseline)
}

// homeLauncher is the launcher Box setup installs: the Gander build when the
// catalog offers it, otherwise standard QLauncher.
func homeLauncher() CatalogApp {
	for _, id := range []string{"gander-launcher", "qlauncher"} {
		if app, ok := catalogAppByID(id); ok && app.Enabled && app.PackageName != "" {
			return app
		}
	}
	return CatalogApp{}
}

func setupHome(a ADB, t slateTheme, ids []string, names map[string]string, do func(string, ...string) error, log logger) error {
	launcher := homeLauncher()
	if launcher.PackageName == "" {
		return errors.New("QLauncher is not in the app catalog")
	}
	pkg := launcher.PackageName
	if present, _ := packageInstalledForUser(a, pkg); !present {
		return errors.New("QLauncher is not installed")
	}
	if managedHomeRoute(a, resolvedHomePackage(a), pkg) {
		if foregroundPackage(a) != pkg {
			_, _ = a.sh("input", "keyevent", "KEYCODE_WAKEUP")
			_, _ = a.sh("input", "keyevent", "KEYCODE_HOME")
			for i := 0; i < 10 && foregroundPackage(a) != pkg; i++ {
				time.Sleep(650 * time.Millisecond)
			}
			if foregroundPackage(a) != pkg {
				return errors.New("Launcher step: managed Home did not answer")
			}
		}
	} else if foregroundHome(a) != pkg {
		if err := prepareQLauncher(a, pkg, do, log); err != nil {
			return fmt.Errorf("launcher first run: %v", err)
		}
		if err := forceHome(a, pkg, do, false, launcher.SetupAutomation, log); err != nil {
			return err
		}
		log("  + QLauncher is the home screen")
	}
	if nodes, e := dumpUINodes(a); e == nil && firstRunTitle(nodes, pkg) != "" {
		log("  + Resuming launcher setup")
		if err := completeQLauncherFirstRun(a, pkg, log); err != nil {
			return err
		}
	}
	if version, _ := a.sh("dumpsys", "package", pkg); t.Clock == "left" && !strings.Contains(version, "-gander.") {
		log("  ! this box has the standard QLauncher, which always shows the clock on the right. Uninstall it and deploy again to get the Gander build")
	}
	tiles := []slateTile{}
	for _, id := range ids {
		tile, pkg, title := id, "", ""
		if own, ok := strings.CutPrefix(id, "pkg:"); ok {
			pkg, title = own, appLabel(own)
			tile = "p" + recipientKey("tile:" + own)[:12]
		} else {
			app, _ := catalogAppByID(id)
			pkg, title = app.PackageName, app.Name
			if tileNames[id] != "" {
				title = tileNames[id]
			}
		}
		if strings.TrimSpace(names[id]) != "" {
			title = strings.TrimSpace(names[id])
		}
		component := launchComponent(a, pkg)
		if component == "" && packageName.MatchString(pkg) && switchedOff(a)[pkg] {
			// Picking a switched-off app for the home row is the request to use it.
			if out, err := a.sh("pm", "enable", "--user", "0", pkg); err == nil && strings.Contains(out, "new state: enabled") {
				log("  + %s was switched off on this box and is on again", title)
				component = launchComponent(a, pkg)
			}
		}
		if component == "" {
			return fmt.Errorf("cannot place %s on Home; verify installation before importing", title)
		}
		tiles = append(tiles, slateTile{ID: tile, Name: title, Component: component})
	}
	backup, err := buildSlate(t, tiles, log)
	if err != nil {
		return err
	}
	defer os.RemoveAll(filepath.Dir(backup))
	return importSlate(a, pkg, backup, log)
}

// foregroundHome reports which app answers the Home button right now.
func foregroundHome(a ADB) string {
	_, _ = a.sh("input", "keyevent", "KEYCODE_WAKEUP")
	_, _ = a.sh("input", "keyevent", "KEYCODE_HOME")
	time.Sleep(2500 * time.Millisecond)
	return foregroundPackage(a)
}

// revokeSetupTunnel deletes a box's peer on the VPN manager and, when the
// box is reachable, takes the tunnel off it.
func revokeSetupTunnel(address string, log logger) error {
	bench.Lock()
	defer bench.Unlock()
	box, err := householdRecord(address)
	if err != nil {
		return err
	}
	setupMu.Lock()
	all, err := loadSetups()
	setupMu.Unlock()
	if err != nil {
		return err
	}
	key := setupKey(box.Serial)
	if all[key].PeerID == "" {
		return errors.New("Gander has not created a tunnel for this box")
	}
	peerID := all[key].PeerID
	wg, err := newWGEasy(loadState().VPN)
	if err != nil {
		return err
	}
	if _, found, err := wg.peer(all[key].PeerID); err != nil {
		return err
	} else if found {
		if err := wg.remove(all[key].PeerID); err != nil {
			return err
		}
		log("  + peer %q deleted on the VPN manager", all[key].PeerName)
	} else {
		log("  the peer was already gone on the VPN manager")
	}
	setupMu.Lock()
	all, err = loadSetups()
	if err != nil {
		setupMu.Unlock()
		return err
	}
	rec := all[key]
	if rec.PeerID != peerID {
		setupMu.Unlock()
		return errors.New("saved tunnel changed; review before removing it")
	}
	rec.PeerID, rec.PeerName, rec.VPN = "", "", nil
	all[key] = rec
	err = writeSetups(all)
	setupMu.Unlock()
	if err != nil {
		return err
	}
	if a, err := connect(address, func(string) {}); err == nil && adbDeviceSerial(a) == box.Serial {
		removeTunnel(a)
		log("  + tunnel removed from the box")
	} else {
		log("  the box is not reachable; its tunnel profile no longer works and can be removed next time it is home")
	}
	return nil
}

func registerSetup(m *http.ServeMux) {
	registerLauncher(m)
	m.HandleFunc("POST /api/setup/finish-check", checkSavedHome)
	registerPinCheck(m)
	registerAudit(m)
	registerTemplates(m)
	m.HandleFunc("POST /api/setup/silo-status", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		var req struct{ Address string }
		if decodeBody(r, &req) != nil || strings.TrimSpace(req.Address) == "" {
			writeErr(w, errors.New("pick a saved box"))
			return
		}
		box, lookupErr := householdRecord(req.Address)
		if lookupErr != nil {
			writeErr(w, errors.New("pick a verified box"))
			return
		}
		if !bench.TryLock() {
			writeJSON(w, map[string]string{"screen": "busy"})
			return
		}
		defer bench.Unlock()
		a, err := connect(box.Address, func(string) {})
		if err != nil || adbDeviceSerial(a) != normalizedSerial(box.Serial) {
			writeErr(w, errors.New("could not verify this box"))
			return
		}
		nodes, err := dumpUINodes(a)
		if err != nil {
			writeErr(w, errors.New("could not read Silo screen"))
			return
		}
		screen := siloScreen(nodes)
		if adbDeviceSerial(a) != box.Serial {
			writeErr(w, errors.New("TV changed during sign-in check"))
			return
		}
		if screen == "picker" {
			if err := confirmSiloPicker(box.Serial); err != nil {
				writeErr(w, err)
				return
			}
		}
		writeJSON(w, map[string]string{"screen": screen})
	})
	m.HandleFunc("GET /api/setup", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		state := loadState()
		setupMu.Lock()
		all, loadErr := loadSetups()
		setupMu.Unlock()
		if loadErr != nil {
			writeErr(w, loadErr)
			return
		}
		saved := map[string]any{}
		for _, box := range state.Boxes {
			if normalizedSerial(box.Serial) == "" || box.Address == "" {
				continue
			}
			s, ok := all[setupKey(box.Serial)]
			if !ok {
				continue
			}
			saved[box.Address] = map[string]any{"name": s.Name, "theme": s.Theme, "tiles": s.Tiles, "names": s.Names, "vpn": s.VPN, "peerName": s.PeerName, "extras": s.Extras, "review": s.Review, "siloPending": s.SiloPending,
				"chanmesh": s.ChanMesh, "siloUrl": s.SiloURL, "siloUser": s.SiloUser, "siloSaved": s.SiloPass != "", "updatedAt": s.UpdatedAt}
		}
		_, themeErr := slateDir()
		writeJSON(w, map[string]any{
			"scenes": slateScenes, "defaults": defaultSlate(), "themes": themeErr == nil,
			"vpnReady":      strings.TrimSpace(state.VPN.URL) != "" && state.VPN.Password != "",
			"chanmeshReady": strings.TrimSpace(state.ChanMesh.URL) != "" && state.ChanMesh.Password != "" && state.ChanMesh.AutoSync,
			"saved":         saved,
		})
	})
	m.HandleFunc("POST /api/setup/apps", func(w http.ResponseWriter, r *http.Request) {
		var req struct{ Address string }
		if err := decodeBody(r, &req); err != nil || strings.TrimSpace(req.Address) == "" {
			writeErr(w, errors.New("pick a box"))
			return
		}
		if !bench.TryLock() {
			writeErr(w, errors.New("Gander is busy with another box job; try again when it finishes"))
			return
		}
		defer bench.Unlock()
		a, err := connect(req.Address, func(string) {})
		if err != nil {
			writeErr(w, err)
			return
		}
		apps, err := boxOwnApps(a)
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, map[string]any{"apps": apps})
	})
	m.HandleFunc("POST /api/setup/deploy", func(w http.ResponseWriter, r *http.Request) {
		var req setupRequest
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10))
		if dec.Decode(&req) != nil || dec.Decode(new(any)) != io.EOF {
			writeErr(w, errors.New("could not read the setup"))
			return
		}
		if err := req.check(); err != nil {
			writeErr(w, err)
			return
		}
		opJSON(w, startOperation("box-setup", func(log logger) error { return runSetup(req, log) }))
	})
	m.HandleFunc("POST /api/setup/revoke", func(w http.ResponseWriter, r *http.Request) {
		var req struct{ Address string }
		if err := decodeBody(r, &req); err != nil || strings.TrimSpace(req.Address) == "" {
			writeErr(w, errors.New("pick a box"))
			return
		}
		opJSON(w, startOperation("tunnel-revoke", func(log logger) error { return revokeSetupTunnel(req.Address, log) }))
	})
	m.HandleFunc("GET /api/settings/vpn", func(w http.ResponseWriter, r *http.Request) {
		v := loadState().VPN
		writeJSON(w, map[string]any{"url": v.URL, "homeHosts": v.HomeHosts, "saved": v.Password != ""})
	})
	m.HandleFunc("POST /api/settings/vpn", func(w http.ResponseWriter, r *http.Request) {
		var in VPNSettings
		if err := decodeBody(r, &in); err != nil {
			writeErr(w, err)
			return
		}
		in.URL = strings.TrimRight(strings.TrimSpace(in.URL), "/")
		if _, err := homeRoutes(in.HomeHosts); err != nil {
			writeErr(w, err)
			return
		}
		if err := mutateState(func(s *AppState) error {
			if in.Password == "" && in.URL == s.VPN.URL {
				in.Password = s.VPN.Password
			}
			s.VPN = in
			return nil
		}); err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, map[string]bool{"ok": true})
	})
	m.HandleFunc("POST /api/settings/vpn/test", func(w http.ResponseWriter, r *http.Request) {
		wg, err := newWGEasy(loadState().VPN)
		if err != nil {
			writeErr(w, err)
			return
		}
		peers, err := wg.peers()
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, map[string]any{"ok": true, "peers": len(peers)})
	})
}
