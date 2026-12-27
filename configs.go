package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type configArtifact struct {
	App      string    `json:"app"`
	Name     string    `json:"name"`
	Size     int64     `json:"size"`
	Modified time.Time `json:"modified"`
}

func configsDir(app string) string { return filepath.Join(dataDir, "configs", cleanID(app)) }

func cleanList(values []string, normalize func(string) string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, value := range values {
		value = normalize(value)
		if value != "" && !seen[value] {
			seen[value] = true
			out = append(out, value)
		}
	}
	return out
}

func validateConfigAdapter(adapter *ConfigAdapter) error {
	adapter.Name = strings.TrimSpace(adapter.Name)
	if adapter.Name == "" {
		return errors.New("adapter name required")
	}
	if adapter.ID == "" {
		adapter.ID = cleanID(adapter.Name)
	}
	adapter.ID = cleanID(adapter.ID)
	adapter.AppID = cleanID(adapter.AppID)
	if adapter.ID == "" || adapter.AppID == "" {
		return errors.New("adapter and app IDs are required")
	}
	adapter.Extensions = cleanList(adapter.Extensions, func(ext string) string {
		ext = strings.ToLower(strings.TrimSpace(ext))
		if ext != "" && !strings.HasPrefix(ext, ".") {
			ext = "." + ext
		}
		return ext
	})
	if len(adapter.Extensions) == 0 {
		return errors.New("at least one file extension is required")
	}
	cleanDir := func(dir string) string { return strings.TrimRight(strings.TrimSpace(dir), "/") }
	adapter.SearchDirs = cleanList(adapter.SearchDirs, cleanDir)
	adapter.CaptureDir = cleanDir(adapter.CaptureDir)
	adapter.RemoteDir = cleanDir(adapter.RemoteDir)
	for _, dir := range append(append([]string{}, adapter.SearchDirs...), adapter.CaptureDir, adapter.RemoteDir) {
		if dir != "" && (path.Clean(dir) != dir || !strings.HasPrefix(dir, "/sdcard/")) {
			return errors.New("adapter directories must be canonical paths under /sdcard/")
		}
	}
	adapter.PackageMatch = strings.TrimSpace(adapter.PackageMatch)
	adapter.ImportActivity = strings.TrimSpace(adapter.ImportActivity)
	adapter.Automation = strings.TrimSpace(adapter.Automation)
	if adapter.Automation != "" && adapter.Automation != "qlauncher" {
		return errors.New("unsupported adapter automation")
	}
	if adapter.Automation == "qlauncher" && (adapter.PackageMatch == "" || adapter.CaptureDir == "") {
		return errors.New("QLauncher automation requires a package match and capture directory")
	}
	if adapter.ImportActivity != "" {
		if adapter.PackageMatch == "" {
			return errors.New("package match is required when an import activity is configured")
		}
		if !strings.HasPrefix(adapter.ImportActivity, ".") && !strings.Contains(adapter.ImportActivity, "/") {
			return errors.New("import activity must be a component or a relative activity such as .settings.ImportActivity")
		}
	}
	return nil
}

func cleanArtifactName(name string) string {
	name = filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	name = strings.TrimSpace(name)
	if name == "" || name == "." || name == ".." || strings.Contains(name, "\x00") {
		return ""
	}
	return name
}

func adapterHasExtension(adapter ConfigAdapter, lowerName string) (int, bool) {
	best := 0
	for _, ext := range adapter.Extensions {
		ext = strings.ToLower(strings.TrimSpace(ext))
		if ext != "" && strings.HasSuffix(lowerName, ext) && len(ext) > best {
			best = len(ext)
		}
	}
	return best, best > 0
}

func configAdapterForFile(name string) (ConfigAdapter, bool) {
	lower := strings.ToLower(name)
	var best ConfigAdapter
	bestLen := 0
	for _, adapter := range loadState().ConfigAdapters {
		if !adapter.Enabled {
			continue
		}
		if n, ok := adapterHasExtension(adapter, lower); ok && n > bestLen {
			best = adapter
			bestLen = n
		}
	}
	return best, bestLen > 0
}

func configAdapterSearchesDir(adapter ConfigAdapter, dir string) bool {
	dir = strings.TrimRight(strings.TrimSpace(dir), "/")
	for _, candidate := range adapter.SearchDirs {
		if strings.TrimRight(strings.TrimSpace(candidate), "/") == dir {
			return true
		}
	}
	return false
}

func configAdapterForFileInDir(name, dir string) (ConfigAdapter, bool) {
	lower := strings.ToLower(name)
	var best ConfigAdapter
	bestLen := 0
	for _, adapter := range loadState().ConfigAdapters {
		if !adapter.Enabled || !configAdapterSearchesDir(adapter, dir) {
			continue
		}
		if n, ok := adapterHasExtension(adapter, lower); ok && n > bestLen {
			best = adapter
			bestLen = n
		}
	}
	return best, bestLen > 0
}

func configAdapterForAutomation(automation string) (ConfigAdapter, bool) {
	for _, adapter := range loadState().ConfigAdapters {
		if adapter.Enabled && adapter.Automation == automation {
			return adapter, true
		}
	}
	return ConfigAdapter{}, false
}

func configAdapterForApp(appID string) (ConfigAdapter, bool) {
	for _, adapter := range loadState().ConfigAdapters {
		if adapter.Enabled && adapter.AppID == cleanID(appID) {
			return adapter, true
		}
	}
	return ConfigAdapter{}, false
}

func configSearchDirs() []string {
	seen := map[string]bool{}
	out := []string{}
	for _, adapter := range loadState().ConfigAdapters {
		if !adapter.Enabled {
			continue
		}
		for _, dir := range adapter.SearchDirs {
			dir = strings.TrimRight(strings.TrimSpace(dir), "/")
			if dir != "" && !seen[dir] {
				seen[dir] = true
				out = append(out, dir)
			}
		}
	}
	return out
}

func artifactPath(appID, name string) (string, error) {
	appID = cleanID(appID)
	if appID == "" {
		return "", errors.New("app is required")
	}
	name = cleanArtifactName(name)
	if name == "" || strings.HasSuffix(name, ".meta.json") {
		return "", errors.New("backup/config file name is required")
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
			if err != nil {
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
	f, err := os.CreateTemp(filepath.Dir(path), ".tmp-"+filepath.Base(path)+"-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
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
	for _, dir := range configSearchDirs() {
		for _, name := range adbLs(a, dir) {
			adapter, ok := configAdapterForFileInDir(name, dir)
			if !ok {
				continue
			}
			remote := strings.TrimRight(dir, "/") + "/" + name
			if seenRemote[remote] {
				continue
			}
			seenRemote[remote] = true
			appID := adapter.AppID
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
	return pushConnectedConfig(a, appID, path, log)
}

func pushConnectedConfig(a ADB, appID, path string, log logger) error {
	adapter, hasAdapter := configAdapterForApp(appID)
	remoteDir := "/sdcard/Download/Gander"
	if hasAdapter && adapter.RemoteDir != "" {
		remoteDir = adapter.RemoteDir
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

	if hasAdapter && adapter.ImportActivity != "" {
		pkg := packageContaining(a, adapter.PackageMatch)
		if pkg == "" {
			return fmt.Errorf("%s is not installed", adapter.Name)
		}
		if adapter.Automation == "qlauncher" {
			_, _ = a.sh("appops", "set", pkg, "MANAGE_EXTERNAL_STORAGE", "allow")
		}
		component := adapter.ImportActivity
		if !strings.Contains(component, "/") {
			component = pkg + "/" + component
		}
		log("==> Opening the %s import screen", adapter.Name)
		out, err := a.sh("am", "start", "-n", component, "-a", "android.intent.action.VIEW", "-d", "file://"+remote)
		if err != nil || strings.Contains(out, "Error") {
			return fmt.Errorf("backup is staged, but the import screen did not open: %v %s", err, strings.TrimSpace(out))
		}
		if adapter.Automation == "qlauncher" {
			if password := readArtifactPassword(path); password != "" {
				log("==> Completing QLauncher import with the stored managed password")
				if err := qlauncherFinishImport(a, password, log); err != nil {
					return fmt.Errorf("backup is staged, but automated import did not finish: %v", err)
				}
			} else {
				log("Import screen opened. Finish the password/confirmation on the TV.")
			}
		} else {
			log("Import screen opened. Finish the app's confirmation on the TV.")
		}
		return nil
	}

	log("No direct import trigger is configured for this app. The file is staged in %s for the app's own restore flow.", remoteDir)
	return nil
}
