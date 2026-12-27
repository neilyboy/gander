package main

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// slateTheme is one choice from the Slate scene studio.
type slateTheme struct {
	Scene string `json:"scene"`
	Tone  string `json:"tone"`
	Shape string `json:"shape"`
	Size  string `json:"size"`
	Names bool   `json:"names"`
	Clock string `json:"clock"`
}

var slateScenes = []string{"ridge", "valley", "shore", "boreal", "sienna", "orbit"}

// Wallpapers are large, so they are published once as release files and
// kept in the data folder after the first use.
const slateWallpaperBase = "https://github.com/neilyboy/gander/releases/download/slate-wallpapers-1/"

func defaultSlate() slateTheme {
	return slateTheme{Scene: "ridge", Tone: "dark", Shape: "circle", Size: "s", Names: true, Clock: "left"}
}

func oneOf(v string, options ...string) bool {
	for _, o := range options {
		if v == o {
			return true
		}
	}
	return false
}

func (t slateTheme) valid() bool {
	return oneOf(t.Scene, slateScenes...) && oneOf(t.Tone, "dark", "light", "color") && oneOf(t.Shape, "circle", "tile") &&
		oneOf(t.Size, "s", "m", "l") && oneOf(t.Clock, "left", "right")
}

// playerAccent is the TumbleTV highlight that matches each tone.
func (t slateTheme) playerAccent() string {
	if t.Tone == "color" {
		if tint := map[string]string{"ridge": "#B5D6F2", "shore": "#88DED8", "valley": "#BEDDA2", "sienna": "#FFBC91", "orbit": "#CABBFF", "boreal": "#91E5BC"}[t.Scene]; tint != "" {
			return tint
		}
	}
	if t.Tone == "light" {
		return "#DAE4F1"
	}
	return "#F1F2F4"
}

func (t slateTheme) sceneCommand() string {
	if !t.valid() {
		return ""
	}
	return strings.Join([]string{t.Scene, t.Tone, t.Shape, t.Size, t.Clock}, ":")
}

type sceneUpdate struct {
	Theme   slateTheme `json:"theme"`
	Preview bool       `json:"preview"`
}

// Never provision accounts, replace the launcher, or reboot for a player update.
func updateScenePlayer(address string, req sceneUpdate, log logger) error {
	box, ok := boxByID(normalizeTarget(address))
	if !ok || normalizedSerial(box.Serial) == "" || !req.Theme.valid() {
		return errors.New("choose a verified household TV and a valid scene")
	}
	app, ok := catalogAppByID("tumbletv")
	if !ok || !app.Enabled || app.PackageName != "tv.vanilla.live" || !strings.EqualFold(app.Repo, "neilyboy/tumbletv") || app.DirectURL != "" {
		return errors.New("check the managed TumbleTV catalog entry")
	}
	a, err := connect(box.Address, func(string) {})
	if err != nil || adbDeviceSerial(a) != box.Serial {
		return errors.New("TV identity not confirmed")
	}
	if hold := localHold(a, app.PackageName); hold != "" {
		return errors.New(hold)
	}
	if hold := roomHold(loadState(), box); hold != "" {
		return errors.New(hold)
	}
	if req.Preview {
		rel, e := latestGitHubRelease(app.Repo, true)
		if e != nil {
			return e
		}
		abi, _ := a.sh("getprop", "ro.product.cpu.abi")
		asset := chooseAPKAsset(rel.Assets, abi, app.AssetMatch)
		if asset == nil {
			return errors.New("preview has no compatible APK")
		}
		path, e := downloadFile(asset.URL, filepath.Join(dataDir, "downloads", app.ID+"-"+rel.Tag))
		if e != nil {
			return e
		}
		build, e := inspectBuild(path)
		if e != nil || build.Package != app.PackageName {
			return errors.New("preview package did not match")
		}
		log("  TumbleTV %s: checking current APK, backup and idle state", rel.Tag)
		outcome, msg := independentUpdate(box, build, "")
		if outcome != "done" {
			return errors.New(msg)
		}
		log("  + %s", msg)
	}
	if adbDeviceSerial(a) != box.Serial {
		return errors.New("TV identity changed")
	}
	if !syncScene(a, req.Theme, log) {
		return warningErr("full scene not acknowledged by player")
	}
	return nil
}

func syncScene(a ADB, t slateTheme, log logger) bool {
	code := t.sceneCommand()
	if code == "" {
		log("  ! Invalid saved scene; player left alone")
		return false
	}
	out, err := a.sh("am", "broadcast", "--user", "0", "-a", "tv.vanilla.live.HOME_STYLE", "-n", "tv.vanilla.live/.HomeStyleReceiver", "--es", "palette", "slate", "--es", "rgb", t.playerAccent()[1:], "--es", "sceneStyle", code)
	switch {
	case err == nil && strings.Contains(out, `result=1, data="GANDER_SCENE_OK"`):
		log("  + Live TV matched %s, %s, %s, %s, clock %s", t.Scene, t.Tone, t.Shape, t.Size, t.Clock)
		return true
	case err == nil && strings.Contains(out, `result=1, data="GANDER_STYLE_OK"`):
		log("  + Live TV matched the palette only. Use the scene-compatible preview for the full look.")
	default:
		log("  ! Player style not confirmed. Check the installed TumbleTV version.")
	}
	return false
}

func slateDir() (string, error) {
	candidates := []string{os.Getenv("GANDER_THEMES"), "/usr/local/share/gander/themes", "themes"}
	if exe, err := os.Executable(); err == nil {
		candidates = append(candidates, filepath.Join(filepath.Dir(exe), "themes"))
	}
	for _, c := range candidates {
		if c != "" && fileExists(filepath.Join(c, "slate", "slate.py")) {
			return filepath.Join(c, "slate"), nil
		}
	}
	return "", errors.New("the Slate theme builder is not part of this install")
}

func slateWallpaper(t slateTheme, log logger) (string, error) {
	name := t.Scene + "-" + t.Tone + ".mp4"
	dir := filepath.Join(dataDir, "themes", "slate")
	path := filepath.Join(dir, name)
	if st, err := os.Stat(path); err == nil && st.Size() > 1<<20 {
		return path, nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	log("  downloading the %s %s wallpaper (first use only)", t.Scene, t.Tone)
	resp, err := (&http.Client{Timeout: 10 * time.Minute}).Get(slateWallpaperBase + name)
	if err != nil {
		return "", errors.New("could not download the wallpaper")
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("wallpaper download answered %d", resp.StatusCode)
	}
	tmp := path + ".part"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return "", err
	}
	n, err := io.Copy(f, io.LimitReader(resp.Body, 200<<20))
	f.Close()
	if err != nil || n < 1<<20 {
		os.Remove(tmp)
		return "", errors.New("the wallpaper download was incomplete")
	}
	return path, os.Rename(tmp, path)
}

var slateTileID = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,31}$`)

// slateTile describes one app on the home row.
type slateTile struct{ ID, Name, Component string }

// buildSlate writes a launcher backup for the chosen look and row of apps.
func buildSlate(t slateTheme, tiles []slateTile, log logger) (string, error) {
	if !t.valid() {
		return "", errors.New("pick a scene, tone, shape, size and clock side")
	}
	if len(tiles) == 0 {
		return "", errors.New("pick at least one app for the home row")
	}
	dir, err := slateDir()
	if err != nil {
		return "", err
	}
	video, err := slateWallpaper(t, log)
	if err != nil {
		return "", err
	}
	work, err := os.MkdirTemp(dataDir, "slate-")
	if err != nil {
		return "", err
	}
	names := "off"
	if t.Names {
		names = "on"
	}
	ids := make([]string, 0, len(tiles))
	args := []string{filepath.Join(dir, "slate.py"), "--scene", t.Scene, "--tone", t.Tone, "--shape", t.Shape, "--size", t.Size,
		"--names", names, "--clock", t.Clock, "--video", video, "--out", filepath.Join(work, "Slate.qlbackup")}
	for _, tile := range tiles {
		if !slateTileID.MatchString(tile.ID) || strings.ContainsAny(tile.Name+tile.Component, "|\n") || !strings.Contains(tile.Component, "/") {
			os.RemoveAll(work)
			return "", fmt.Errorf("cannot place %s on the home row", tile.ID)
		}
		ids = append(ids, tile.ID)
		args = append(args, "--extra", tile.ID+"|"+tile.Name+"|"+tile.Component)
	}
	args = append(args, "--apps", strings.Join(ids, ","))
	out, err := exec.Command("python3", args...).CombinedOutput()
	if err != nil {
		os.RemoveAll(work)
		return "", fmt.Errorf("building the home screen failed: %s", strings.TrimSpace(string(out)))
	}
	return filepath.Join(work, "Slate.qlbackup"), nil
}

// importSlate loads a Slate backup into QLauncher. These backups carry no
// password, so the import screen is confirmed with the remote alone.
func importSlate(a ADB, pkg, backup string, log logger) error {
	remote := "/sdcard/Download/Slate.qlbackup"
	_, _ = a.sh("appops", "set", pkg, "MANAGE_EXTERNAL_STORAGE", "allow")
	defer a.sh("appops", "set", pkg, "MANAGE_EXTERNAL_STORAGE", "default")
	defer a.sh("rm", "-f", remote)
	if out, err := a.run(10*time.Minute, "push", backup, remote); err != nil {
		return fmt.Errorf("copying the home screen: %v %s", err, strings.TrimSpace(out))
	}
	_, _ = a.sh("input", "keyevent", "KEYCODE_WAKEUP")
	out, err := a.sh("am", "start", "-W", "-n", pkg+"/.settings.backup.ImportActivity", "-a", "android.intent.action.VIEW", "-d", "file://"+remote, "-t", "application/octet-stream")
	if err != nil || strings.Contains(out, "Error") {
		return errors.New("the launcher's import screen did not open")
	}
	for _, step := range []struct {
		label string
		down  int
	}{{"Import", 2}, {"Replace current setup", 5}, {"OK", 1}} {
		if !slateConfirm(a, pkg, step.label, step.down) {
			return errors.New("Launcher step: " + step.label)
		}
	}
	if _, n := uiWait(a, func(n uiNode) bool {
		return n.Package == pkg && strings.EqualFold(n.Description, "settings") || n.Package == pkg && n.Text == "settings"
	}, 8); n == nil {
		return errors.New("Launcher step: verify home after import")
	}
	log("  + home screen imported")
	return nil
}

// The title and action can have identical text. Only a focused launcher
// control containing the requested label may receive CENTER.
func slateControl(nodes []uiNode, pkg, label string) (visible, focused bool) {
	for _, n := range nodes {
		if n.Package != pkg || !strings.EqualFold(n.Text, label) {
			continue
		}
		x, y, ok := boundsCenter(n.Bounds)
		if !ok {
			continue
		}
		for _, c := range nodes {
			if c.Package == pkg && c.Focusable && c.Clickable && boundsContain(c.Bounds, x, y) {
				visible = true
				if c.Focused {
					return true, true
				}
			}
		}
	}
	return
}
func slateConfirm(a ADB, pkg, label string, down int) bool {
	for i := 0; i < 10; i++ {
		nodes, err := dumpUINodes(a)
		if err != nil {
			time.Sleep(450 * time.Millisecond)
			continue
		}
		visible, focused := slateControl(nodes, pkg, label)
		if !visible {
			time.Sleep(500 * time.Millisecond)
			continue
		}
		if foregroundPackage(a) != pkg {
			return false
		}
		if focused {
			uiKey(a, "DPAD_CENTER", 1000*time.Millisecond)
			return true
		}
		if down > 0 {
			for k := 0; k < down; k++ {
				uiKey(a, "DPAD_DOWN", 320*time.Millisecond)
			}
			down = 0
		} else {
			uiKey(a, "DPAD_DOWN", 320*time.Millisecond)
		}
	}
	return false
}
