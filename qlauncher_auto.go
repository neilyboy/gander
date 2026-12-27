package main

import (
	"crypto/rand"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type uiNode struct {
	Description string
	Package     string
	Password    bool
	ID          string
	Text        string
	Class       string
	Bounds      string
	Clickable   bool
	Focusable   bool
	Focused     bool
}

func dumpUINodes(a ADB) ([]uiNode, error) {
	out, err := a.sh("sh", "-c", `f=$(mktemp /data/local/tmp/gander-ui.XXXXXX) || exit 1; trap 'rm -f "$f"' EXIT; uiautomator dump "$f" >/dev/null && cat "$f"`)
	if err != nil {
		return nil, err
	}
	start := strings.Index(out, "<hierarchy")
	if start < 0 {
		return nil, fmt.Errorf("no UI hierarchy returned")
	}
	dec := xml.NewDecoder(strings.NewReader(out[start:]))
	var nodes []uiNode
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		se, ok := tok.(xml.StartElement)
		if !ok || se.Name.Local != "node" {
			continue
		}
		var n uiNode
		for _, at := range se.Attr {
			switch at.Name.Local {
			case "content-desc":
				n.Description = at.Value
			case "package":
				n.Package = at.Value
			case "password":
				n.Password = at.Value == "true"
			case "text":
				n.Text = at.Value
			case "resource-id":
				n.ID = at.Value
			case "class":
				n.Class = at.Value
			case "bounds":
				n.Bounds = at.Value
			case "clickable":
				n.Clickable = at.Value == "true"
			case "focusable":
				n.Focusable = at.Value == "true"
			case "focused":
				n.Focused = at.Value == "true"
			}
		}
		nodes = append(nodes, n)
	}
	return nodes, nil
}

var boundsRe = regexp.MustCompile(`\[(\d+),(\d+)\]\[(\d+),(\d+)\]`)

func boundsCenter(bounds string) (int, int, bool) {
	m := boundsRe.FindStringSubmatch(bounds)
	if len(m) != 5 {
		return 0, 0, false
	}
	x1, _ := strconv.Atoi(m[1])
	y1, _ := strconv.Atoi(m[2])
	x2, _ := strconv.Atoi(m[3])
	y2, _ := strconv.Atoi(m[4])
	return (x1 + x2) / 2, (y1 + y2) / 2, true
}

func uiTapEditText(a ADB) error {
	nodes, err := dumpUINodes(a)
	if err != nil {
		return err
	}
	for _, n := range nodes {
		if strings.Contains(n.Class, "EditText") {
			if x, y, ok := boundsCenter(n.Bounds); ok {
				_, err := a.sh("input", "tap", strconv.Itoa(x), strconv.Itoa(y))
				time.Sleep(650 * time.Millisecond)
				return err
			}
		}
	}
	return fmt.Errorf("password field not found")
}

func uiKey(a ADB, key string, pause time.Duration) {
	_, _ = a.sh("input", "keyevent", key)
	time.Sleep(pause)
}

func uiHasText(a ADB, want string) bool {
	nodes, err := dumpUINodes(a)
	if err != nil {
		return false
	}
	for _, n := range nodes {
		if n.Text == want {
			return true
		}
	}
	return false
}

func boundsRect(bounds string) (int, int, int, int, bool) {
	m := boundsRe.FindStringSubmatch(bounds)
	if len(m) != 5 {
		return 0, 0, 0, 0, false
	}
	x1, _ := strconv.Atoi(m[1])
	y1, _ := strconv.Atoi(m[2])
	x2, _ := strconv.Atoi(m[3])
	y2, _ := strconv.Atoi(m[4])
	return x1, y1, x2, y2, true
}

func boundsContain(outer string, x, y int) bool {
	x1, y1, x2, y2, ok := boundsRect(outer)
	return ok && x >= x1 && x <= x2 && y >= y1 && y <= y2
}

func boundsArea(bounds string) int {
	x1, y1, x2, y2, ok := boundsRect(bounds)
	if !ok {
		return 1 << 30
	}
	return (x2 - x1) * (y2 - y1)
}

func clickableTargetForText(nodes []uiNode, want string) *uiNode {
	want = strings.ToLower(want)
	for _, n := range nodes {
		if strings.ToLower(n.Text) != want {
			continue
		}
		x, y, ok := boundsCenter(n.Bounds)
		if !ok {
			continue
		}
		var best *uiNode
		bestArea := 1 << 30
		for i := range nodes {
			c := &nodes[i]
			if !c.Clickable || !c.Focusable || !boundsContain(c.Bounds, x, y) {
				continue
			}
			if area := boundsArea(c.Bounds); area < bestArea {
				best, bestArea = c, area
			}
		}
		return best
	}
	return nil
}

func focusedClickable(nodes []uiNode) *uiNode {
	for i := range nodes {
		if nodes[i].Focused && nodes[i].Clickable {
			return &nodes[i]
		}
	}
	return nil
}

// uiNavigateToText moves TV focus onto the clickable parent of a visible text
// label and confirms it. This avoids touch input, which many Android TV launchers
// ignore even when uiautomator exposes exact coordinates.
func uiNavigateToText(a ADB, want string, maxSteps int) bool {
	for step := 0; step < maxSteps; step++ {
		nodes, err := dumpUINodes(a)
		if err != nil {
			return false
		}
		target := clickableTargetForText(nodes, want)
		if target == nil {
			return false
		}
		focused := focusedClickable(nodes)
		if focused == nil {
			uiKey(a, "DPAD_DOWN", 350*time.Millisecond)
			continue
		}
		tx, ty, tok := boundsCenter(target.Bounds)
		fx, fy, fok := boundsCenter(focused.Bounds)
		if !tok || !fok {
			return false
		}
		if target.Bounds == focused.Bounds || (tx == fx && ty == fy) {
			uiKey(a, "DPAD_CENTER", 1200*time.Millisecond)
			return true
		}
		switch {
		case fy < ty:
			uiKey(a, "DPAD_DOWN", 350*time.Millisecond)
		case fy > ty:
			uiKey(a, "DPAD_UP", 350*time.Millisecond)
		case fx < tx:
			uiKey(a, "DPAD_RIGHT", 350*time.Millisecond)
		case fx > tx:
			uiKey(a, "DPAD_LEFT", 350*time.Millisecond)
		default:
			uiKey(a, "DPAD_CENTER", 1200*time.Millisecond)
			return true
		}
	}
	return false
}

func uiTapText(a ADB, want string) bool {
	nodes, err := dumpUINodes(a)
	if err != nil {
		return false
	}
	want = strings.ToLower(want)
	for _, n := range nodes {
		if strings.ToLower(n.Text) != want {
			continue
		}
		if x, y, ok := boundsCenter(n.Bounds); ok {
			_, _ = a.sh("input", "tap", strconv.Itoa(x), strconv.Itoa(y))
			time.Sleep(1200 * time.Millisecond)
			return true
		}
	}
	return false
}

func randomBackupPassword() (string, error) {
	const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789"
	buf := make([]byte, 14)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	for i := range buf {
		buf[i] = alphabet[int(buf[i])%len(alphabet)]
	}
	return string(buf), nil
}

type artifactMeta struct {
	Password string `json:"password,omitempty"`
}

func artifactMetaPath(path string) string { return path + ".meta.json" }

func saveArtifactPassword(path, password string) error {
	b, _ := json.Marshal(artifactMeta{Password: encryptSecret(password)})
	return os.WriteFile(artifactMetaPath(path), b, 0o600)
}

func readArtifactPassword(path string) string {
	b, err := os.ReadFile(artifactMetaPath(path))
	if err != nil {
		return ""
	}
	var m artifactMeta
	if json.Unmarshal(b, &m) != nil {
		return ""
	}
	return decryptSecret(m.Password)
}

func uiTexts(nodes []uiNode) string {
	parts := make([]string, 0, len(nodes))
	for _, n := range nodes {
		if n.Text != "" {
			parts = append(parts, n.Text)
		}
	}
	return strings.ToLower(strings.Join(parts, "\n"))
}

func firstRunTitle(nodes []uiNode, pkg string) string {
	for _, n := range nodes {
		if n.Package == pkg && !n.Password && strings.TrimPrefix(n.ID, pkg+":id/") == "first_run_title" {
			return strings.ToLower(strings.TrimSpace(n.Text))
		}
	}
	return ""
}
func firstRunDirection(title string) string {
	switch title {
	case "allow notification access?", "send anonymous crash and error reports?":
		return "DPAD_RIGHT"
	case "welcome!", "your new superpowers", "let's get accessible", "if i may…", "if i may...", "make qlauncher your home screen", "time to start!":
		return "DPAD_LEFT"
	}
	return ""
}

// completeQLauncherFirstRun walks QLauncher TV onboarding with DPAD
// input. Optional permissions and crash reporting are declined; QLauncher's own
// accessibility service is enabled separately so the Home override remains the
// safe path that does not touch stock Home or Wi-Fi ownership.
func completeQLauncherFirstRun(a ADB, pkg string, log logger) error {
	_, _ = a.sh("monkey", "-p", pkg, "-c", "android.intent.category.LEANBACK_LAUNCHER", "1")
	time.Sleep(1500 * time.Millisecond)
	for step := 0; step < 16; step++ {
		nodes, err := dumpUINodes(a)
		if err != nil {
			time.Sleep(time.Second)
			continue
		}
		if title := firstRunTitle(nodes, pkg); title != "" {
			direction := firstRunDirection(title)
			if direction == "" || foregroundPackage(a) != pkg {
				return fmt.Errorf("check launcher welcome screen before retrying")
			}
			uiKey(a, direction, 250*time.Millisecond)
			uiKey(a, "DPAD_CENTER", 900*time.Millisecond)
			continue
		}
		text := uiTexts(nodes)
		switch {
		case strings.Contains(text, "tv apps") && !strings.Contains(text, "welcome!"):
			log("  + QLauncher first-run setup is complete")
			return nil
		case strings.Contains(text, "read all tv listings"):
			// Android focuses Allow first; move once to Don't allow and confirm.
			uiKey(a, "DPAD_DOWN", 250*time.Millisecond)
			uiKey(a, "DPAD_CENTER", 900*time.Millisecond)
		case strings.Contains(text, "allow notification access?") || strings.Contains(text, "send anonymous crash"):
			// Yes is the first vertical choice and No the second in QLauncher's onboarding.
			uiKey(a, "DPAD_DOWN", 220*time.Millisecond)
			uiKey(a, "DPAD_DOWN", 220*time.Millisecond)
			uiKey(a, "DPAD_CENTER", 900*time.Millisecond)
		case strings.Contains(text, "welcome!") || strings.Contains(text, "your new superpowers") || strings.Contains(text, "let's get accessible") || strings.Contains(text, "if i may") || strings.Contains(text, "make qlauncher your home screen") || strings.Contains(text, "time to start") || strings.Contains(text, "get started"):
			uiKey(a, "DPAD_DOWN", 220*time.Millisecond)
			uiKey(a, "DPAD_CENTER", 900*time.Millisecond)
		default:
			if foregroundPackage(a) != pkg {
				_, _ = a.sh("monkey", "-p", pkg, "-c", "android.intent.category.LEANBACK_LAUNCHER", "1")
			}
			time.Sleep(700 * time.Millisecond)
		}
	}
	return fmt.Errorf("QLauncher first-run setup did not complete")
}

func prepareQLauncher(a ADB, pkg string, do func(string, ...string) error, log logger) error {
	if err := enableQLauncherAccessibility(a, pkg, do); err != nil {
		return err
	}
	log("==> Completing QLauncher first-run setup with safe defaults")
	return completeQLauncherFirstRun(a, pkg, log)
}

func qlauncherCapture(ip string, log logger) error {
	return captureHomeBackup(ip, "", "", log)
}

func captureHomeBackup(ip, expectedSerial, expectedPackage string, log logger) error {
	adapter, ok := configAdapterForAutomation("qlauncher")
	if !ok {
		return fmt.Errorf("no enabled config adapter uses QLauncher automation")
	}
	if adapter.PackageMatch == "" || adapter.CaptureDir == "" {
		return fmt.Errorf("QLauncher config adapter requires a package match and capture directory")
	}
	a, err := connect(ip, func(m string) { log("  %s", m) })
	if err != nil {
		return err
	}
	pkg := packageContaining(a, adapter.PackageMatch)
	if expectedSerial != "" && (adbDeviceSerial(a) != expectedSerial || pkg != expectedPackage || foregroundPackage(a) != pkg) {
		return fmt.Errorf("launcher or TV changed before backup")
	}
	if pkg == "" {
		return fmt.Errorf("%s is not installed", adapter.Name)
	}
	_, _ = a.sh("appops", "set", pkg, "MANAGE_EXTERNAL_STORAGE", "allow")
	remoteDir := adapter.CaptureDir
	_, _ = a.sh("mkdir", "-p", remoteDir)
	before := map[string]bool{}
	for _, f := range adbLs(a, remoteDir) {
		before[f] = true
	}

	log("==> Opening QLauncher Manage settings")
	out, err := a.sh("am", "start", "-n", pkg+"/.ui.settings.SettingsActivity", "--es", "org.cygnusx1.qlauncher.extra.PAGE", "manage")
	if err != nil || strings.Contains(out, "Error") {
		return fmt.Errorf("opening settings: %v %s", err, strings.TrimSpace(out))
	}
	time.Sleep(1600 * time.Millisecond)
	// Proven QLauncher 0.1.3 guided-page sequence: Export expander → Save locally.
	uiKey(a, "KEYCODE_DPAD_DOWN", 420*time.Millisecond)
	uiKey(a, "KEYCODE_DPAD_CENTER", 700*time.Millisecond)
	uiKey(a, "KEYCODE_DPAD_CENTER", 900*time.Millisecond)
	if err := uiTapEditText(a); err != nil {
		return fmt.Errorf("export password screen did not open: %v", err)
	}
	password, err := randomBackupPassword()
	if err != nil {
		return err
	}
	if out, err := a.sh("input", "text", password); err != nil {
		return fmt.Errorf("entering generated export password: %v %s", err, strings.TrimSpace(out))
	}
	time.Sleep(700 * time.Millisecond)
	uiKey(a, "KEYCODE_ENTER", 900*time.Millisecond)
	for i := 0; i < 3; i++ {
		uiKey(a, "KEYCODE_DPAD_DOWN", 300*time.Millisecond)
	}
	uiKey(a, "KEYCODE_DPAD_CENTER", 1200*time.Millisecond)

	log("==> Waiting for QLauncher to write the encrypted export")
	var created string
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		for _, f := range adbLs(a, remoteDir) {
			if n, matched := adapterHasExtension(adapter, strings.ToLower(f)); !before[f] && matched && n > 0 {
				created = f
				break
			}
		}
		if created != "" {
			break
		}
		time.Sleep(700 * time.Millisecond)
	}
	if created == "" {
		return fmt.Errorf("QLauncher did not produce a new supported export file")
	}
	if err := os.MkdirAll(configsDir(adapter.AppID), 0o700); err != nil {
		return err
	}
	local := filepath.Join(configsDir(adapter.AppID), cleanArtifactName(created))
	if expectedSerial != "" {
		local = filepath.Join(configsDir(adapter.AppID), "baseline-"+randHex(8)+"-"+cleanArtifactName(created))
	}
	remote := remoteDir + "/" + created
	if out, err := a.run(5*time.Minute, "pull", remote, local); err != nil {
		return fmt.Errorf("pulling export: %v %s", err, strings.TrimSpace(out))
	}
	_ = os.Chmod(local, 0o600)
	if expectedSerial != "" {
		hash, err := a.sh("sha256sum", remote)
		fields := strings.Fields(hash)
		if err != nil || len(fields) == 0 || !digestPattern.MatchString(fields[0]) || fields[0] != fileSHA256(local) || adbDeviceSerial(a) != expectedSerial {
			return fmt.Errorf("export verification failed")
		}
	}
	if err := saveArtifactPassword(local, password); err != nil {
		return err
	}
	if expectedSerial != "" && readArtifactPassword(local) != password {
		return fmt.Errorf("backup metadata unavailable")
	}
	uiKey(a, "KEYCODE_BACK", 250*time.Millisecond)
	log("Captured %s and stored its generated import password encrypted locally.", created)
	return nil
}

func qlauncherFinishImport(a ADB, password string, log logger) error {
	time.Sleep(1500 * time.Millisecond)
	if err := uiTapEditText(a); err != nil {
		return err
	}
	if out, err := a.sh("input", "text", password); err != nil {
		return fmt.Errorf("entering backup password: %v %s", err, strings.TrimSpace(out))
	}
	time.Sleep(650 * time.Millisecond)
	uiKey(a, "KEYCODE_ENTER", 1300*time.Millisecond)
	if !uiHasText(a, "Replace current setup") {
		return fmt.Errorf("backup password was not accepted or the preview did not open")
	}
	// Backup details row starts focused: move to Replace current setup, expand it, choose OK.
	for i := 0; i < 5; i++ {
		uiKey(a, "KEYCODE_DPAD_DOWN", 280*time.Millisecond)
	}
	uiKey(a, "KEYCODE_DPAD_CENTER", 700*time.Millisecond)
	uiKey(a, "KEYCODE_DPAD_DOWN", 350*time.Millisecond)
	uiKey(a, "KEYCODE_DPAD_CENTER", 900*time.Millisecond)
	log("Import confirmed; QLauncher should restart with the pushed configuration.")
	return nil
}
