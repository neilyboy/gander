package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func homeComponent(a ADB, pkg string) string {
	out, _ := a.sh("cmd", "package", "query-activities", "--brief", "-a", "android.intent.action.MAIN", "-c", "android.intent.category.HOME")
	for _, l := range strings.Split(out, "\n") {
		l = strings.TrimSpace(l)
		if strings.HasPrefix(l, pkg+"/") && !strings.Contains(l, " ") {
			return l
		}
	}
	return ""
}

func resolvedHomePackage(a ADB) string {
	out, _ := a.sh("cmd", "package", "resolve-activity", "--brief", "-a", "android.intent.action.MAIN", "-c", "android.intent.category.HOME")
	home := ""
	for _, l := range strings.Split(out, "\n") {
		l = strings.TrimSpace(l)
		if i := strings.Index(l, "/"); i > 0 && !strings.Contains(l, " ") {
			home = l[:i]
		}
	}
	return home
}

func enablePackage(a ADB, pkg string) {
	_, _ = a.sh("pm", "enable", pkg)
	_, _ = a.sh("cmd", "package", "install-existing", "--user", "0", pkg)
}

func foregroundPackage(a ADB) string {
	out, _ := a.sh("dumpsys", "activity", "activities")
	for _, line := range strings.Split(out, "\n") {
		if !strings.Contains(line, "topResumedActivity") && !strings.Contains(line, "ResumedActivity:") {
			continue
		}
		for _, part := range strings.Fields(line) {
			if strings.Contains(part, "/.") || strings.Contains(part, "/") {
				return strings.Split(part, "/")[0]
			}
		}
	}
	return ""
}

func enableQLauncherAccessibility(a ADB, pkg string, do func(string, ...string) error) error {
	component := pkg + "/" + pkg + ".system.QLAccessibilityService"
	current, _ := a.sh("settings", "get", "secure", "enabled_accessibility_services")
	if current == "null" {
		current = ""
	}
	if !strings.Contains(current, component) {
		if current != "" {
			component = current + ":" + component
		}
		if err := do("enable QLauncher accessibility service", "settings", "put", "secure", "enabled_accessibility_services", component); err != nil {
			return err
		}
	}
	return do("turn on accessibility services", "settings", "put", "secure", "accessibility_enabled", "1")
}

// forceHome selects a launcher. For QLauncher it prefers the app's accessibility
// override, which avoids disabling stock setup/Home packages and avoids the Wi-Fi
// ownership loss seen on some Google TV boxes. The reversible stock-Home fallback
// is only used after explicit consent.
func forceHome(a ADB, pkg string, do func(string, ...string) error, allowWiFiReset bool, log logger) error {
	comp := homeComponent(a, pkg)
	if comp == "" {
		return fmt.Errorf("%s does not advertise an Android TV HOME activity", pkg)
	}
	set := func() error {
		if err := do("set home activity "+comp, "cmd", "package", "set-home-activity", comp); err != nil {
			return err
		}
		_ = do("set HOME role", "cmd", "role", "add-role-holder", "--user", "0", "android.app.role.HOME", pkg)
		return nil
	}
	if err := set(); err != nil {
		return err
	}
	if resolvedHomePackage(a) == pkg {
		return nil
	}

	if pkg == "org.cygnusx1.qlauncher" {
		log("  package resolution still prefers stock Home; trying QLauncher's accessibility override first")
		if err := enableQLauncherAccessibility(a, pkg, do); err == nil {
			verified := false
			for attempt := 0; attempt < 2 && !verified; attempt++ {
				_, _ = a.sh("am", "start", "-a", "android.settings.SETTINGS")
				time.Sleep(1500 * time.Millisecond)
				_, _ = a.sh("input", "keyevent", "KEYCODE_HOME")
				time.Sleep(5 * time.Second)
				verified = foregroundPackage(a) == pkg
			}
			if verified {
				log("  + QLauncher accessibility override verified; stock Home/setup remain enabled and Wi-Fi ownership is untouched")
				return nil
			}
			log("  ! accessibility override did not take focus; falling back to reversible stock Home disable")
		} else {
			log("  ! could not enable QLauncher accessibility service: %v", err)
		}
	}

	present, _ := packages(a, "")
	setupwraith := "com.google.android.tungsten.setupwraith"
	launcherx := "com.google.android.apps.tv.launcherx"
	if !present[launcherx] {
		return fmt.Errorf("Android still resolves Home to %s instead of %s", resolvedHomePackage(a), pkg)
	}
	wifi, _ := a.sh("dumpsys", "wifi")
	if present[setupwraith] && strings.Contains(wifi, "cname="+setupwraith) {
		if !allowWiFiReset {
			return errors.New("stock setup package owns the saved Wi-Fi network; forcing a launcher can delete that network once, so Android must be reconnected manually before remote access returns (enable explicit Wi-Fi reset consent to proceed)")
		}
		log("  ! Wi-Fi is owned by the stock setup package; expect the saved network to disappear once. Reconnect Wi-Fi manually when the launcher appears.")
	}
	if present[setupwraith] {
		if err := do("disable Google setup recovery fallback", "pm", "disable-user", "--user", "0", setupwraith); err != nil {
			return err
		}
	}
	if err := do("disable stock Google TV home (reversible)", "pm", "disable-user", "--user", "0", launcherx); err != nil {
		enablePackage(a, setupwraith)
		return err
	}
	if err := set(); err != nil {
		enablePackage(a, launcherx)
		enablePackage(a, setupwraith)
		return err
	}
	if resolvedHomePackage(a) != pkg {
		enablePackage(a, launcherx)
		enablePackage(a, setupwraith)
		return fmt.Errorf("Android still resolves Home to %s instead of %s; stock Home was restored", resolvedHomePackage(a), pkg)
	}
	return nil
}

func installUploadedAPK(boxID, filename string, src io.Reader, log logger) error {
	clean := filepath.Base(strings.ReplaceAll(filename, "\\", "/"))
	if clean == "" || clean == "." || !strings.HasSuffix(strings.ToLower(clean), ".apk") {
		return fmt.Errorf("choose an .apk file")
	}
	a, err := connect(boxID, func(m string) { log("  %s", m) })
	if err != nil {
		return err
	}
	dir := filepath.Join(dataDir, "uploaded-apks")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	path := filepath.Join(dir, fmt.Sprintf("%d-%s", time.Now().UnixNano(), clean))
	f, err := os.OpenFile(path, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(f, src)
	closeErr := f.Close()
	if copyErr != nil {
		return copyErr
	}
	if closeErr != nil {
		return closeErr
	}
	defer os.Remove(path)
	pkg := apkPackageName(path)
	log("==> Installing uploaded APK %s", clean)
	if pkg != "" {
		log("  package: %s", pkg)
	}
	out, err := a.run(10*time.Minute, "install", "-r", path)
	if err != nil {
		return fmt.Errorf("installing %s failed: %v\n%s", clean, err, strings.TrimSpace(out))
	}
	log("  + installed")
	return nil
}
