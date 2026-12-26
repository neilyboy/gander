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
		return "#FFFFFF"
	}
	return "#F1F2F4"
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
	out, err := a.sh("am", "start", "-n", pkg+"/.settings.backup.ImportActivity", "-a", "android.intent.action.VIEW", "-d", "file://"+remote, "-t", "application/octet-stream")
	if err != nil || strings.Contains(out, "Error") {
		return errors.New("the launcher's import screen did not open")
	}
	time.Sleep(2500 * time.Millisecond)
	uiKey(a, "KEYCODE_DPAD_DOWN", 300*time.Millisecond)
	uiKey(a, "KEYCODE_DPAD_DOWN", 300*time.Millisecond)
	uiKey(a, "KEYCODE_DPAD_CENTER", 1800*time.Millisecond)
	if _, n := uiWait(a, textIs("Replace current setup"), 6); n == nil {
		return errors.New("the launcher did not show the import preview")
	}
	for i := 0; i < 5; i++ {
		uiKey(a, "KEYCODE_DPAD_DOWN", 280*time.Millisecond)
	}
	uiKey(a, "KEYCODE_DPAD_CENTER", 800*time.Millisecond)
	uiKey(a, "KEYCODE_DPAD_DOWN", 350*time.Millisecond)
	uiKey(a, "KEYCODE_DPAD_CENTER", 900*time.Millisecond)
	time.Sleep(7 * time.Second)
	_, _ = a.sh("input", "keyevent", "KEYCODE_HOME")
	log("  + home screen imported")
	return nil
}
