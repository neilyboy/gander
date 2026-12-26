package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"
)

type BoxInfo struct {
	bundleIDs []string
	Target    string     `json:"target"`
	Name      string     `json:"name,omitempty"`
	Model     string     `json:"model"`
	Maker     string     `json:"maker"`
	Android   string     `json:"android"`
	SDK       string     `json:"sdk"`
	Serial    string     `json:"serial"`
	ABI       string     `json:"abi,omitempty"`
	SetupDone bool       `json:"setupDone"`
	Removable []bloatPkg `json:"removable"`
	Debloat   []bloatPkg `json:"debloat"`
	UserApps  []string   `json:"userApps"`
	HasBackup bool       `json:"hasBackup"`
	PlayStore bool       `json:"playStore"`
	Family    string     `json:"family"`
	Known     bool       `json:"known"`
	Homes     []string   `json:"homes"`
}

func knownDevice(maker, model string) bool {
	return strings.Contains(strings.ToLower(maker+" "+model), "onn")
}

func homeApps(a ADB) []string {
	out, _ := a.sh("cmd", "package", "query-activities", "--brief", "-a", "android.intent.action.MAIN", "-c", "android.intent.category.HOME")
	seen := map[string]bool{}
	var homes []string
	for _, l := range strings.Split(out, "\n") {
		l = strings.TrimSpace(l)
		if i := strings.Index(l, "/"); i > 0 && !strings.Contains(l, " ") {
			if p := l[:i]; !seen[p] {
				seen[p] = true
				homes = append(homes, p)
			}
		}
	}
	return homes
}

func inspect(a ADB) (BoxInfo, error) {
	prop := func(k string) string { v, _ := a.sh("getprop", k); return v }
	info := BoxInfo{Target: a.target, Name: deviceName(a), Model: prop("ro.product.model"), Maker: prop("ro.product.manufacturer"), Android: prop("ro.build.version.release"), SDK: prop("ro.build.version.sdk"), Serial: adbDeviceSerial(a), ABI: prop("ro.product.cpu.abi")}
	sc, _ := a.sh("settings", "get", "secure", "user_setup_complete")
	info.SetupDone = sc == "1"
	pkgs, err := packages(a, "")
	if err != nil {
		return info, err
	}
	for _, b := range bloatList() {
		if pkgs[b.Package] {
			info.Removable = append(info.Removable, b)
		}
	}
	info.PlayStore = pkgs["com.android.vending"]
	for pkg := range bundledMedia {
		if pkgs[pkg] {
			info.bundleIDs = append(info.bundleIDs, pkg)
		}
	}
	switch {
	case pkgs["com.google.android.apps.tv.launcherx"]:
		info.Family = "Google TV"
	case pkgs["com.google.android.tvlauncher"] || pkgs["com.google.android.leanbacklauncher"]:
		info.Family = "Android TV"
	case pkgs["com.amazon.tv.launcher"]:
		info.Family = "Fire TV"
	default:
		info.Family = "Android"
	}
	info.Known = knownDevice(info.Maker, info.Model)
	info.Homes = homeApps(a)
	user, _ := packages(a, "-3")
	for p := range user {
		info.UserApps = append(info.UserApps, p)
	}
	sort.Strings(info.UserApps)
	info.Debloat = debloatCandidateList(pkgs, user, launchablePackages(a), info.Homes)
	info.HasBackup = len(packageBackups(info.Serial)) > 0
	return info, nil
}

func launchablePackages(a ADB) map[string]bool {
	out := map[string]bool{}
	for _, category := range []string{"android.intent.category.LEANBACK_LAUNCHER", "android.intent.category.LAUNCHER"} {
		text, _ := a.sh("cmd", "package", "query-activities", "--brief", "-a", "android.intent.action.MAIN", "-c", category)
		for _, line := range strings.Split(text, "\n") {
			line = strings.TrimSpace(line)
			if i := strings.Index(line, "/"); i > 0 && !strings.Contains(line, " ") {
				out[line[:i]] = true
			}
		}
	}
	return out
}

func displayPackageLabel(pkg string) string {
	for _, b := range bloatList() {
		if b.Package == pkg && b.Label != "" {
			return b.Label
		}
	}
	for _, app := range loadState().Catalog {
		if app.PackageName == pkg && app.Name != "" {
			return app.Name
		}
	}
	part := pkg
	if i := strings.LastIndex(part, "."); i >= 0 {
		part = part[i+1:]
	}
	part = strings.Trim(part, ".")
	if part == "" {
		return pkg
	}
	return strings.ToUpper(part[:1]) + part[1:]
}

func protectedDebloatPackage(pkg string, homes []string) bool {
	if slices.Contains(neverRemove, pkg) || slices.Contains(homes, pkg) {
		return true
	}
	switch pkg {
	case "com.android.vending", "com.google.android.katniss", "com.google.android.gms", "com.google.android.gsf":
		return true
	}
	return false
}

func debloatCandidateList(all, user, launchable map[string]bool, homes []string) []bloatPkg {
	byPackage := map[string]bloatPkg{}
	add := func(pkg, kind string) {
		if !all[pkg] || protectedDebloatPackage(pkg, homes) {
			return
		}
		cur := byPackage[pkg]
		if cur.Package == "" {
			byPackage[pkg] = bloatPkg{Package: pkg, Label: displayPackageLabel(pkg), Kind: kind}
		} else if cur.Kind == "Launchable system app" && kind != "Launchable system app" {
			cur.Kind = kind
			byPackage[pkg] = cur
		}
	}
	for _, b := range bloatList() {
		add(b.Package, "Curated factory bloat")
	}
	for pkg := range user {
		add(pkg, "Installed app")
	}
	for pkg := range launchable {
		add(pkg, "Launchable system app")
	}
	out := make([]bloatPkg, 0, len(byPackage))
	for _, candidate := range byPackage {
		out = append(out, candidate)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Kind != out[j].Kind {
			return out[i].Kind < out[j].Kind
		}
		return strings.ToLower(out[i].Label) < strings.ToLower(out[j].Label)
	})
	return out
}

func packages(a ADB, flag string) (map[string]bool, error) {
	args := []string{"pm", "list", "packages"}
	if flag != "" {
		args = append(args, flag)
	}
	out, err := a.sh(args...)
	if err != nil {
		return nil, err
	}
	m := map[string]bool{}
	for _, l := range strings.Split(out, "\n") {
		if p := strings.TrimPrefix(strings.TrimSpace(l), "package:"); p != "" {
			m[p] = true
		}
	}
	return m, nil
}

type ProvisionOpts struct {
	IP              string   `json:"ip"`
	DryRun          bool     `json:"dryRun"`
	Remove          []string `json:"remove"`
	RemovePlayStore bool     `json:"removePlayStore"`
	Reboot          bool     `json:"reboot"`
	InstallApps     []string `json:"installApps"`
	SetLauncher     string   `json:"setLauncher,omitempty"`
	AllowWiFiReset  bool     `json:"allowWiFiReset"`
}

type logger func(format string, args ...any)

func provision(o ProvisionOpts, log logger) error {
	log("==> Connecting to %s", normalizeTarget(o.IP))
	a, err := connect(o.IP, func(m string) { log("  %s", m) })
	if err != nil {
		return err
	}
	info, err := inspect(a)
	if err != nil {
		return err
	}
	log("  %s %s, Android %s (SDK %s), serial %s", info.Maker, info.Model, info.Android, info.SDK, info.Serial)
	return provisionConnected(a, info, o, false, log)
}

func provisionConnected(a ADB, info BoxInfo, o ProvisionOpts, family bool, log logger) error {
	if !info.SetupDone {
		return errors.New("finish the box's on-screen setup (Wi-Fi + Google sign-in or skip) first")
	}
	do := func(desc string, args ...string) error {
		if o.DryRun {
			log("  [dry run] %s", desc)
			return nil
		}
		out, err := a.sh(args...)
		if err != nil {
			return fmt.Errorf("%s: %v", desc, err)
		}
		if strings.Contains(out, "Failure") || strings.Contains(out, "Error") {
			return fmt.Errorf("%s: %s", desc, out)
		}
		return nil
	}

	b := ""
	if o.DryRun {
		log("==> [dry run] Would back up the package list")
	} else {
		log("==> Backing up the package list")
		var err error
		b, err = backup(a, info.Serial)
		if err != nil {
			return err
		}
		log("  saved %s", b)
		if info.Serial == "" {
			log("  this box did not report a unique serial; that backup is retained for manual recovery but will not be selected automatically")
		}
	}

	log("==> Removing apps (per-user, reversible)")
	remove := append([]string{}, o.Remove...)
	if o.RemovePlayStore {
		remove = append(remove, "com.android.vending")
	}
	allowed := map[string]bool{"com.android.vending": true}
	for _, b := range info.Debloat {
		allowed[b.Package] = true
	}
	userPkgs, _ := packages(a, "-3")
	for p := range userPkgs {
		allowed[p] = true
	}
	for _, p := range append(append([]string{}, neverRemove...), info.Homes...) {
		allowed[p] = false
	}
	present, _ := packages(a, "")
	problems := []string{}
	for _, p := range remove {
		if !allowed[p] || !present[p] {
			continue
		}
		if userPkgs[p] && !o.DryRun {
			count, backupErr := backupPackageAPKs(a, p, backupAPKDir(b))
			if backupErr != nil || count == 0 {
				problem := fmt.Sprintf("could not back up %s before removal: %v", p, backupErr)
				problems = append(problems, problem)
				log("  ! %s; leaving it installed", problem)
				continue
			}
			log("  backed up %d APK file(s) for %s", count, p)
		}
		uninstall := []string{"pm", "uninstall", "-k", "--user", "0", p}
		if userPkgs[p] {
			uninstall = []string{"pm", "uninstall", "-k", p}
		}
		if err := do("remove "+p, uninstall...); err != nil {
			if err2 := do("disable "+p, "pm", "disable-user", "--user", "0", p); err2 != nil {
				log("  ! could not remove %s", p)
				if family {
					problems = append(problems, "factory removal incomplete")
				}
				continue
			}
		}
		log("  - %s", p)
	}

	if len(o.InstallApps) > 0 {
		log("==> Installing optional apps from their latest managed release sources")
		installed, err := installCatalogApps(a, o.InstallApps, o.DryRun, true, log)
		if err != nil {
			problems = append(problems, err.Error())
			log("  ! continuing the rest of provisioning despite app-install errors")
		}
		if !o.DryRun {
			for id, pkg := range installed {
				app, ok := catalogAppByID(id)
				if !ok || app.SetupAutomation != "qlauncher" || pkg == "" {
					continue
				}
				if err := prepareQLauncher(a, pkg, do, log); err != nil {
					if family {
						problems = append(problems, "check launcher setup")
					}
					log("  ! %s first-run preparation did not finish: %v", app.Name, err)
				}
			}
		}
		if !o.DryRun && !family {
			if err := configureInstalledPlayers(a, o.IP, installed, log); err != nil {
				problems = append(problems, err.Error())
				log("  ! player configuration failed: %v", err)
			}
		}
		if o.SetLauncher != "" {
			if o.DryRun {
				log("  [dry run] make %s the home screen", o.SetLauncher)
			} else {
				pkg := installed[o.SetLauncher]
				setupAutomation := ""
				if app, ok := catalogAppByID(o.SetLauncher); ok {
					setupAutomation = app.SetupAutomation
					if pkg == "" {
						pkg = app.PackageName
					}
				}
				if pkg == "" {
					problems = append(problems, fmt.Sprintf("launcher %s is not installed or its package is unknown", o.SetLauncher))
					log("  ! launcher %s is not installed or its package is unknown", o.SetLauncher)
				} else if present, err := packages(a, ""); err != nil {
					return fmt.Errorf("checking whether launcher %s is installed: %v", pkg, err)
				} else if !present[pkg] {
					problems = append(problems, fmt.Sprintf("launcher %s did not install", o.SetLauncher))
					log("  ! not activating %s because package %s is not installed", o.SetLauncher, pkg)
				} else {
					log("==> Making %s the home screen", o.SetLauncher)
					if err := forceHome(a, pkg, do, o.AllowWiFiReset, setupAutomation, log); err != nil {
						problems = append(problems, err.Error())
						log("  ! launcher activation failed: %v", err)
					}
				}
			}
		}
	}

	if o.Reboot && !o.DryRun {
		log("==> Waiting 15 seconds so Android saves package state")
		time.Sleep(15 * time.Second)
		log("==> Rebooting")
		if out, err := a.run(20*time.Second, "reboot"); err != nil {
			problems = append(problems, fmt.Sprintf("reboot command failed: %v %s", err, strings.TrimSpace(out)))
			log("  ! reboot command failed: %v %s", err, strings.TrimSpace(out))
		} else {
			log("  + reboot command accepted; the box may drop offline for about a minute")
		}
	}
	if len(problems) > 0 {
		msg := "provisioning finished with warnings: " + strings.Join(problems, "; ")
		log("Done with warnings: %s", strings.Join(problems, "; "))
		return warningErr(msg)
	}
	log("Done.")
	return nil
}

func backupDir() string { return filepath.Join(dataDir, "backups") }

func backup(a ADB, serial string) (string, error) {
	_ = os.MkdirAll(backupDir(), 0o700)
	if serial == "" {
		serial = strings.NewReplacer(":", "_", ".", "_").Replace(a.target)
	}
	name := fmt.Sprintf("%s-%s.packages.txt", serial, time.Now().Format("20060102-150405"))
	enabled, err := a.sh("pm", "list", "packages", "-e")
	if err != nil {
		return "", err
	}
	disabled, err := a.sh("pm", "list", "packages", "-d")
	if err != nil {
		return "", err
	}
	contents := "# gander-package-backup-v1\n# enabled\n" + enabled + "\n# disabled\n" + disabled + "\n"
	p := filepath.Join(backupDir(), name)
	return p, os.WriteFile(p, []byte(contents), 0o600)
}

func backupAPKDir(packageBackupPath string) string {
	return strings.TrimSuffix(packageBackupPath, ".packages.txt") + ".apks"
}

func packageUserIDs(a ADB) []string {
	out, err := a.sh("pm", "list", "users")
	if err != nil {
		return []string{"0"}
	}
	ids := []string{}
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		start := strings.Index(line, "UserInfo{")
		if start < 0 {
			continue
		}
		rest := line[start+len("UserInfo{"):]
		end := strings.IndexByte(rest, ':')
		if end <= 0 {
			continue
		}
		ids = append(ids, rest[:end])
	}
	if len(ids) == 0 {
		ids = []string{"0"}
	}
	return ids
}

func packageAPKPaths(a ADB, pkg string) ([]string, error) {
	seen := map[string]bool{}
	paths := []string{}
	var lastErr error
	for _, userID := range packageUserIDs(a) {
		out, err := a.sh("pm", "path", "--user", userID, pkg)
		if err != nil {
			lastErr = err
			continue
		}
		for _, line := range strings.Split(out, "\n") {
			line = strings.TrimSpace(line)
			if path := strings.TrimPrefix(line, "package:"); path != line && strings.HasSuffix(strings.ToLower(path), ".apk") && !seen[path] {
				seen[path] = true
				paths = append(paths, path)
			}
		}
		if len(paths) > 0 {
			break
		}
	}
	if len(paths) == 0 && lastErr != nil {
		return nil, lastErr
	}
	return paths, nil
}

func backupPackageAPKs(a ADB, pkg, root string) (int, error) {
	paths, err := packageAPKPaths(a, pkg)
	if err != nil {
		return 0, err
	}
	if len(paths) == 0 {
		return 0, errors.New("package has no APK path")
	}
	dir := filepath.Join(root, pkg)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return 0, err
	}
	for i, remote := range paths {
		local := filepath.Join(dir, fmt.Sprintf("%02d-%s", i, filepath.Base(remote)))
		if out, err := a.run(8*time.Minute, "pull", remote, local); err != nil {
			return 0, fmt.Errorf("pulling %s: %v %s", remote, err, strings.TrimSpace(out))
		}
		_ = os.Chmod(local, 0o600)
	}
	return len(paths), nil
}

func restoreBackedUpPackage(a ADB, packageBackupPath, pkg string) (bool, error) {
	files, _ := filepath.Glob(filepath.Join(backupAPKDir(packageBackupPath), pkg, "*.apk"))
	if len(files) == 0 {
		return false, nil
	}
	sort.Strings(files)
	args := []string{"install", "-r"}
	if len(files) > 1 {
		args = []string{"install-multiple", "-r"}
	}
	args = append(args, files...)
	out, err := a.run(8*time.Minute, args...)
	if err != nil || !strings.Contains(out, "Success") {
		return true, fmt.Errorf("reinstalling backed-up APK failed: %v %s", err, strings.TrimSpace(out))
	}
	return true, nil
}

type packageBackup struct {
	all      map[string]bool
	enabled  map[string]bool
	explicit bool
}

func parsePackageBackup(data string) packageBackup {
	b := packageBackup{all: map[string]bool{}, enabled: map[string]bool{}}
	section := ""
	for _, line := range strings.Split(data, "\n") {
		line = strings.TrimSpace(line)
		switch line {
		case "# enabled":
			section, b.explicit = "enabled", true
			continue
		case "# disabled":
			section, b.explicit = "disabled", true
			continue
		}
		p := strings.TrimPrefix(line, "package:")
		if p == "" || strings.HasPrefix(p, "#") {
			continue
		}
		b.all[p] = true
		if !b.explicit || section == "enabled" {
			b.enabled[p] = true
		}
	}
	return b
}

func packageCommandFailed(out string) bool {
	lower := strings.ToLower(out)
	return strings.Contains(lower, "failure") || strings.Contains(lower, "error") || strings.Contains(lower, "not installed") || strings.Contains(lower, "doesn't exist") || strings.Contains(lower, "unknown package")
}

// packageBackups intentionally uses only a verified serial identity. Placeholder
// serials and endpoint-based fallback filenames are not unique enough to select
// automatically when a box may have been replaced or an address reused.
func packageBackups(serial string) []string {
	serial = normalizedSerial(serial)
	if serial == "" {
		return nil
	}
	m, _ := filepath.Glob(filepath.Join(backupDir(), serial+"-*.packages.txt"))
	sort.Strings(m)
	return m
}

func restore(ip string, latest bool, log logger) error {
	a, err := connect(ip, func(m string) { log("  %s", m) })
	if err != nil {
		return err
	}
	serial := adbDeviceSerial(a)
	backups := packageBackups(serial)
	if len(backups) == 0 {
		return errors.New("no backup found for this box on this computer")
	}
	b := backups[0]
	if latest {
		b = backups[len(backups)-1]
	}
	log("==> Restoring from %s", filepath.Base(b))
	data, _ := os.ReadFile(b)
	backup := parsePackageBackup(string(data))
	now, err := packages(a, "")
	if err != nil {
		return fmt.Errorf("reading current package state: %v", err)
	}
	failures := []string{}
	ordered := make([]string, 0, len(backup.all))
	for p := range backup.all {
		ordered = append(ordered, p)
	}
	sort.Strings(ordered)
	for _, p := range ordered {
		if now[p] {
			continue
		}
		attempted, apkErr := restoreBackedUpPackage(a, b, p)
		if apkErr != nil {
			log("  ! could not restore %s: %v", p, apkErr)
			failures = append(failures, p)
			continue
		}
		if attempted {
			now[p] = true
			log("  + reinstalled %s from the backed-up APK", p)
			continue
		}
		out, err := a.sh("cmd", "package", "install-existing", "--user", "0", p)
		if err != nil || packageCommandFailed(out) {
			log("  ! could not restore %s: %s %v", p, strings.TrimSpace(out), err)
			failures = append(failures, p)
			continue
		}
		now[p] = true
		log("  + %s", p)
	}
	disabled, _ := packages(a, "-d")
	for p := range disabled {
		if backup.all[p] && backup.enabled[p] {
			out, err := a.sh("pm", "enable", p)
			if err != nil || packageCommandFailed(out) {
				log("  ! could not enable %s: %s %v", p, strings.TrimSpace(out), err)
				failures = append(failures, p)
				continue
			}
			log("  enabled %s", p)
		}
	}
	if len(failures) > 0 {
		return fmt.Errorf("restore incomplete; missing or unavailable packages: %s", strings.Join(failures, ", "))
	}
	log("Done. Pick a home screen with the Home button if asked; reboot the box to finish.")
	return nil
}

// Google TV loops on a setup-recovery screen without its stock home or setup-completion components, so these always stay.
var stockHomes = []string{"com.google.android.apps.tv.launcherx", "com.google.android.tvlauncher"}
var neverRemove = append([]string{
	"com.google.android.tungsten.setupwraith",
	"com.google.android.partnersetup",
	"com.onn.tv.setup.customization",
	"com.android.tv.settings",
	"com.android.settings",
}, stockHomes...)
