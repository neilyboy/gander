package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

var configExtensions = []string{".qlbackup", ".qltheme", ".plbackup", ".pltheme", ".own", ".json", ".zip", ".backup", ".bak", ".nptv", ".xml", ".ini", ".cfg"}
var configSearchDirs = []string{"/sdcard/Documents", "/sdcard/Download", "/sdcard/Download/Gander", "/sdcard/Documents/QLauncher", "/sdcard/Download/QLauncher"}

type configArtifact struct {
	App      string    `json:"app"`
	Name     string    `json:"name"`
	Size     int64     `json:"size"`
	Modified time.Time `json:"modified"`
}

func configsDir(app string) string { return filepath.Join(dataDir, "configs", cleanID(app)) }

func cleanArtifactName(name string) string {
	name = filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	name = strings.TrimSpace(name)
	if name == "" || name == "." || name == ".." || strings.Contains(name, "\x00") {
		return ""
	}
	return name
}

func validArtifactExt(name string) bool {
	lower := strings.ToLower(name)
	for _, ext := range configExtensions {
		if strings.HasSuffix(lower, ext) {
			return true
		}
	}
	return false
}

func artifactPath(appID, name string) (string, error) {
	appID = cleanID(appID)
	if appID == "" {
		return "", errors.New("app is required")
	}
	name = cleanArtifactName(name)
	if name == "" || !validArtifactExt(name) {
		return "", errors.New("unsupported backup/config file type")
	}
	return filepath.Join(configsDir(appID), name), nil
}

func listConfigArtifacts() []configArtifact {
	out := []configArtifact{}
	root := filepath.Join(dataDir, "configs")
	apps, _ := os.ReadDir(root)
	for _, appDir := range apps {
		if !appDir.IsDir() {
			continue
		}
		entries, _ := os.ReadDir(filepath.Join(root, appDir.Name()))
		for _, e := range entries {
			if e.IsDir() || strings.HasSuffix(e.Name(), ".meta.json") {
				continue
			}
			st, err := e.Info()
			if err != nil || !validArtifactExt(e.Name()) {
				continue
			}
			out = append(out, configArtifact{App: appDir.Name(), Name: e.Name(), Size: st.Size(), Modified: st.ModTime()})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].App == out[j].App {
			return out[i].Modified.After(out[j].Modified)
		}
		return out[i].App < out[j].App
	})
	return out
}

func saveArtifact(appID, name string, r io.Reader) error {
	path, err := artifactPath(appID, name)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp := path + ".tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(f, io.LimitReader(r, 128<<20))
	closeErr := f.Close()
	if copyErr != nil || closeErr != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("saving backup: %v %v", copyErr, closeErr)
	}
	return os.Rename(tmp, path)
}

func adbLs(a ADB, dir string) []string {
	out, _ := a.sh("ls", "-1", dir)
	var files []string
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line != "" && !strings.HasSuffix(line, "/") && !strings.Contains(line, "No such file") {
			files = append(files, line)
		}
	}
	return files
}

func configAppForFile(name string) string {
	lower := strings.ToLower(name)
	switch {
	case strings.HasSuffix(lower, ".qlbackup") || strings.HasSuffix(lower, ".qltheme"):
		return "qlauncher"
	case strings.HasSuffix(lower, ".own"):
		return "owntv"
	case strings.HasSuffix(lower, ".nptv"):
		return "nuvio"
	default:
		return "misc"
	}
}

func pullConfigArtifacts(boxID string, log logger) error {
	a, err := connect(boxID, func(m string) { log("  %s", m) })
	if err != nil {
		return err
	}
	found := 0
	seenRemote := map[string]bool{}
	source := cleanID(strings.NewReplacer(":", "-", ".", "-", "/", "-", "\\", "-").Replace(boxID))
	if source == "" {
		source = "box"
	}
	for _, dir := range configSearchDirs {
		for _, name := range adbLs(a, dir) {
			if !validArtifactExt(name) {
				continue
			}
			remote := strings.TrimRight(dir, "/") + "/" + name
			if seenRemote[remote] {
				continue
			}
			seenRemote[remote] = true
			appID := configAppForFile(name)
			if err := os.MkdirAll(configsDir(appID), 0o700); err != nil {
				return err
			}
			versionedName := fmt.Sprintf("%s-%s-%s", time.Now().UTC().Format("20060102-150405"), source, cleanArtifactName(name))
			local := filepath.Join(configsDir(appID), versionedName)
			log("  pulling %s → %s/%s", remote, appID, filepath.Base(local))
			if out, err := a.run(5*time.Minute, "pull", remote, local); err != nil {
				log("  ! pull failed: %v %s", err, strings.TrimSpace(out))
				continue
			}
			_ = os.Chmod(local, 0o600)
			original := filepath.Join(configsDir(appID), cleanArtifactName(name))
			if password := readArtifactPassword(original); password != "" {
				if err := saveArtifactPassword(local, password); err != nil {
					log("  ! could not carry the stored import password forward: %v", err)
				} else {
					log("  + carried the stored import password forward")
				}
			}
			found++
		}
	}
	if found == 0 {
		log("No supported export files found in the known app folders.")
	} else {
		log("Pulled %d export file(s) into the config library.", found)
	}
	return nil
}

func packageContaining(a ADB, part string) string {
	pkgs, _ := packages(a, "")
	for p := range pkgs {
		if strings.Contains(strings.ToLower(p), strings.ToLower(part)) {
			return p
		}
	}
	return ""
}

func pushConfigArtifact(boxID, appID, name string, log logger) error {
	path, err := artifactPath(appID, name)
	if err != nil {
		return err
	}
	a, err := connect(boxID, func(m string) { log("  %s", m) })
	if err != nil {
		return err
	}
	remoteDir := "/sdcard/Download/Gander"
	if appID == "qlauncher" {
		remoteDir = "/sdcard/Documents/QLauncher"
	}
	remote := strings.TrimRight(remoteDir, "/") + "/" + filepath.Base(path)
	log("==> Staging %s on the box", filepath.Base(path))
	if out, err := a.sh("mkdir", "-p", remoteDir); err != nil {
		return fmt.Errorf("creating %s: %v %s", remoteDir, err, out)
	}
	if out, err := a.run(10*time.Minute, "push", path, remote); err != nil {
		return fmt.Errorf("pushing backup: %v %s", err, strings.TrimSpace(out))
	}
	log("  staged at %s", remote)

	if appID == "qlauncher" {
		pkg := packageContaining(a, "qlauncher")
		if pkg == "" {
			return errors.New("QLauncher is not installed")
		}
		_, _ = a.sh("appops", "set", pkg, "MANAGE_EXTERNAL_STORAGE", "allow")
		log("==> Opening QLauncher's import screen")
		out, err := a.sh("am", "start", "-n", pkg+"/.settings.backup.ImportActivity", "-a", "android.intent.action.VIEW", "-d", "file://"+remote)
		if err != nil || strings.Contains(out, "Error") {
			return fmt.Errorf("backup is staged, but the import screen did not open: %v %s", err, strings.TrimSpace(out))
		}
		if password := readArtifactPassword(path); password != "" {
			log("==> Completing QLauncher import with the stored managed password")
			if err := qlauncherFinishImport(a, password, log); err != nil {
				return fmt.Errorf("backup is staged, but automated import did not finish: %v", err)
			}
		} else {
			log("Import screen opened. Finish the password/confirmation on the TV.")
		}
		return nil
	}

	log("No direct import trigger is confirmed for this app yet. The file is staged in Download/Gander for the app's own restore flow.")
	return nil
}
