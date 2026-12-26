package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	wireguardPackage = "com.wireguard.android"
	pickerPackage    = "com.mcanalagoz.tvpicker"
	tunnelName       = "home"
)

// wgEasy talks to a wg-easy server (API of releases 7 to 14). Gander only
// creates, reads and deletes the peers it made; it never edits other peers.
type wgEasy struct {
	base, password string
	c              *http.Client
	signedIn       bool
}

type wgPeer struct {
	ID                string `json:"id"`
	Name              string `json:"name"`
	Enabled           bool   `json:"enabled"`
	Address           string `json:"address"`
	LatestHandshakeAt string `json:"latestHandshakeAt"`
}

// A reused peer can retain a handshake from before a factory reset.
func freshTunnelHandshake(previous, current wgPeer, started, now time.Time) bool {
	if previous.ID == "" || previous.ID != current.ID || !current.Enabled {
		return false
	}
	stamp, e := time.Parse(time.RFC3339Nano, current.LatestHandshakeAt)
	if e != nil || stamp.Before(started.Truncate(time.Second)) || stamp.After(now.Add(5*time.Second)) {
		return false
	}
	if previous.LatestHandshakeAt == "" {
		return true
	}
	old, e := time.Parse(time.RFC3339Nano, previous.LatestHandshakeAt)
	return e == nil && stamp.After(old)
}

func newWGEasy(v VPNSettings) (*wgEasy, error) {
	base := strings.TrimRight(strings.TrimSpace(v.URL), "/")
	u, err := url.Parse(base)
	if base == "" || err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, errors.New("add the VPN manager address under Integrations first")
	}
	if v.Password == "" {
		return nil, errors.New("add the VPN manager password under Integrations first")
	}
	jar, _ := cookiejar.New(nil)
	return &wgEasy{base: base, password: v.Password, c: &http.Client{Timeout: 20 * time.Second, Jar: jar}}, nil
}

func (w *wgEasy) do(method, path string, body any) ([]byte, int, error) {
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return nil, 0, err
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, w.base+path, reader)
	if err != nil {
		return nil, 0, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := w.c.Do(req)
	if err != nil {
		return nil, 0, errors.New("could not reach the VPN manager")
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	return raw, resp.StatusCode, nil
}

func (w *wgEasy) login() error {
	if w.signedIn {
		return nil
	}
	_, code, err := w.do("POST", "/api/session", map[string]any{"password": w.password, "remember": false})
	if err != nil {
		return err
	}
	if code == 401 || code == 403 {
		return errors.New("the VPN manager rejected the saved password")
	}
	if code < 200 || code > 299 {
		return fmt.Errorf("the VPN manager answered %d at sign-in; Gander supports wg-easy 7 to 14", code)
	}
	w.signedIn = true
	return nil
}

func (w *wgEasy) call(method, path string, body any) ([]byte, error) {
	if err := w.login(); err != nil {
		return nil, err
	}
	raw, code, err := w.do(method, path, body)
	if err != nil {
		return nil, err
	}
	if code < 200 || code > 299 {
		return nil, fmt.Errorf("the VPN manager answered %d", code)
	}
	return raw, nil
}

func (w *wgEasy) peers() ([]wgPeer, error) {
	raw, err := w.call("GET", "/api/wireguard/client", nil)
	if err != nil {
		return nil, err
	}
	var out []wgPeer
	if json.Unmarshal(raw, &out) != nil {
		return nil, errors.New("the VPN manager returned an unexpected peer list")
	}
	return out, nil
}

func (w *wgEasy) peer(id string) (wgPeer, bool, error) {
	all, err := w.peers()
	if err != nil {
		return wgPeer{}, false, err
	}
	for _, p := range all {
		if p.ID == id {
			return p, true, nil
		}
	}
	return wgPeer{}, false, nil
}

// create adds one peer and returns it. The name must be unused so the new
// peer can be told apart from existing ones.
func (w *wgEasy) create(name string) (wgPeer, error) {
	before, err := w.peers()
	if err != nil {
		return wgPeer{}, err
	}
	known := map[string]bool{}
	for _, p := range before {
		known[p.ID] = true
		if strings.EqualFold(p.Name, name) {
			return wgPeer{}, fmt.Errorf("the VPN manager already has a peer named %q; rename or remove it, or pick another box name", name)
		}
	}
	if _, err := w.call("POST", "/api/wireguard/client", map[string]string{"name": name}); err != nil {
		return wgPeer{}, err
	}
	after, err := w.peers()
	if err != nil {
		return wgPeer{}, err
	}
	for _, p := range after {
		if !known[p.ID] && p.Name == name {
			return p, nil
		}
	}
	return wgPeer{}, errors.New("the VPN manager did not list the new peer")
}

func (w *wgEasy) config(id string) (string, error) {
	raw, err := w.call("GET", "/api/wireguard/client/"+url.PathEscape(id)+"/configuration", nil)
	if err != nil {
		return "", err
	}
	conf := string(raw)
	if !strings.Contains(conf, "[Interface]") || !strings.Contains(conf, "[Peer]") {
		return "", errors.New("the VPN manager returned an unexpected tunnel profile")
	}
	return conf, nil
}

func (w *wgEasy) remove(id string) error {
	_, err := w.call("DELETE", "/api/wireguard/client/"+url.PathEscape(id), nil)
	return err
}

// homeRoutes lists the home addresses a split tunnel carries: the ChanMesh
// server, any private Silo address, and whatever is listed under Integrations.
func homeRoutes(extra ...string) ([]string, error) {
	seen := map[string]bool{}
	out := []string{}
	add := func(v string) error {
		v = strings.TrimSpace(v)
		if v == "" {
			return nil
		}
		if ip := net.ParseIP(v); ip != nil && ip.To4() != nil {
			v += "/32"
		}
		ip, n, err := net.ParseCIDR(v)
		if err != nil || ip.To4() == nil || !ip.IsPrivate() {
			return fmt.Errorf("%q is not a private IPv4 address or range", v)
		}
		if ones, _ := n.Mask.Size(); ones < 16 {
			return fmt.Errorf("%q is too wide for a home route", v)
		}
		if !seen[n.String()] {
			seen[n.String()] = true
			out = append(out, n.String())
		}
		return nil
	}
	for _, v := range extra {
		for _, part := range strings.FieldsFunc(v, func(r rune) bool { return r == ',' || r == ' ' || r == '\n' }) {
			if err := add(part); err != nil {
				return nil, err
			}
		}
	}
	return out, nil
}

// privateHost returns the host of a URL when it is a private IPv4 address.
func privateHost(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return ""
	}
	if ip := net.ParseIP(u.Hostname()); ip != nil && ip.To4() != nil && ip.IsPrivate() {
		return ip.String()
	}
	return ""
}

var (
	allowedLine = regexp.MustCompile(`(?m)^\s*AllowedIPs\s*=.*$`)
	dnsLine     = regexp.MustCompile(`(?m)^\s*DNS\s*=.*\n?`)
)

// splitTunnel narrows a profile so only home addresses use the tunnel and the
// box keeps the DNS of whatever network it is on.
func splitTunnel(conf string, routes []string) (string, error) {
	if len(routes) == 0 {
		return "", errors.New("no home address to route; set the ChanMesh server or list home addresses under Integrations")
	}
	if !allowedLine.MatchString(conf) {
		return "", errors.New("the tunnel profile has no AllowedIPs line")
	}
	conf = allowedLine.ReplaceAllString(conf, "AllowedIPs = "+strings.Join(routes, ", "))
	return dnsLine.ReplaceAllString(conf, ""), nil
}

func tunnelUp(a ADB) bool {
	// Addresses, not links: Android 14 refuses "ip link" to the shell user.
	out, _ := a.sh("ip", "-o", "-4", "addr", "show")
	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(line, ": tun") && strings.Contains(line, " inet ") {
			return true
		}
	}
	return false
}

func uiFind(nodes []uiNode, match func(uiNode) bool) *uiNode {
	for i := range nodes {
		if match(nodes[i]) {
			return &nodes[i]
		}
	}
	return nil
}

func uiTapNode(a ADB, n *uiNode, pause time.Duration) bool {
	if n == nil {
		return false
	}
	x, y, ok := boundsCenter(n.Bounds)
	if !ok {
		return false
	}
	_, _ = a.sh("input", "tap", strconv.Itoa(x), strconv.Itoa(y))
	time.Sleep(pause)
	return true
}

func idIs(suffix string) func(uiNode) bool {
	return func(n uiNode) bool { return strings.HasSuffix(n.ID, ":id/"+suffix) }
}

func textIs(text string) func(uiNode) bool {
	return func(n uiNode) bool { return strings.EqualFold(n.Text, text) }
}

// uiWait polls the screen until match finds a node.
func uiWait(a ADB, match func(uiNode) bool, tries int) ([]uiNode, *uiNode) {
	for i := 0; i < tries; i++ {
		nodes, err := dumpUINodes(a)
		if err == nil {
			if n := uiFind(nodes, match); n != nil {
				return nodes, n
			}
		}
		time.Sleep(900 * time.Millisecond)
	}
	return nil, nil
}

func openWireGuard(a ADB) error {
	_, _ = a.sh("input", "keyevent", "KEYCODE_WAKEUP")
	_, _ = a.sh("am", "force-stop", wireguardPackage)
	out, err := a.sh("am", "start", "-n", wireguardPackage+"/.activity.TvMainActivity")
	if err != nil || strings.Contains(out, "Error") {
		return errors.New("WireGuard did not open")
	}
	if _, n := uiWait(a, idIs("import_button"), 8); n == nil {
		return errors.New("the WireGuard screen did not appear")
	}
	return nil
}

// pickFile walks TV File Picker to a file below /sdcard.
func pickFile(a ADB, parts ...string) error {
	for _, part := range parts {
		found := false
		for scroll := 0; scroll < 14 && !found; scroll++ {
			nodes, err := dumpUINodes(a)
			if err != nil {
				return err
			}
			if uiFind(nodes, textIs("Allow access first")) != nil {
				return errors.New("TV File Picker has no storage access")
			}
			if n := uiFind(nodes, func(n uiNode) bool { return strings.HasSuffix(n.ID, ":id/name") && n.Text == part }); n != nil {
				found = uiTapNode(a, n, 1500*time.Millisecond)
				break
			}
			for i := 0; i < 4; i++ {
				uiKey(a, "KEYCODE_DPAD_DOWN", 150*time.Millisecond)
			}
		}
		if !found {
			return fmt.Errorf("could not find %s in the file picker", part)
		}
	}
	return nil
}

// installTunnel puts one WireGuard profile on the box, switches it on and
// keeps it on across restarts. The profile never stays in shared storage.
func installTunnel(a ADB, conf string, lockdown bool, log logger) error {
	for _, pkg := range []string{wireguardPackage, pickerPackage} {
		if ok, err := packageInstalledForUser(a, pkg); err != nil || !ok {
			return fmt.Errorf("%s is not installed on this box", pkg)
		}
	}
	_, _ = a.sh("appops", "set", pickerPackage, "MANAGE_EXTERNAL_STORAGE", "allow")
	_, _ = a.sh("appops", "set", wireguardPackage, "ACTIVATE_VPN", "allow")

	if err := openWireGuard(a); err != nil {
		return err
	}
	nodes, _ := dumpUINodes(a)
	if old := uiFind(nodes, func(n uiNode) bool { return idIs("tunnel_name")(n) && n.Text == tunnelName }); old != nil {
		log("  replacing the existing %q tunnel", tunnelName)
		if tunnelUp(a) {
			uiTapNode(a, old, 2*time.Second)
		}
		// The bin sits bottom-left without a label; it is the only other button.
		bin := uiFind(nodes, idIs("delete_button"))
		if bin == nil {
			return errors.New("could not find WireGuard's delete button")
		}
		uiTapNode(a, bin, 1500*time.Millisecond)
		_, target := uiWait(a, func(n uiNode) bool { return idIs("tunnel_name")(n) && n.Text == tunnelName }, 4)
		uiTapNode(a, target, 2*time.Second)
		if err := openWireGuard(a); err != nil {
			return err
		}
		nodes, _ = dumpUINodes(a)
		if uiFind(nodes, func(n uiNode) bool { return idIs("tunnel_name")(n) && n.Text == tunnelName }) != nil {
			return errors.New("the old tunnel could not be removed")
		}
	}

	tmp, err := os.CreateTemp(dataDir, "tunnel-*.conf")
	if err != nil {
		return err
	}
	local := tmp.Name()
	defer os.Remove(local)
	if _, err := tmp.WriteString(conf); err != nil {
		tmp.Close()
		return err
	}
	tmp.Close()
	remote := "/sdcard/Download/" + tunnelName + ".conf"
	defer a.sh("rm", "-f", remote)
	if out, err := a.run(time.Minute, "push", local, remote); err != nil {
		return fmt.Errorf("copying the tunnel profile: %v %s", err, strings.TrimSpace(out))
	}
	os.Remove(local)

	_, _ = a.sh("am", "force-stop", pickerPackage)
	if !uiTapNode(a, uiFind(nodes, idIs("import_button")), 2500*time.Millisecond) {
		return errors.New("could not press WireGuard's add button")
	}
	// A box with a second handler asks which app should open files.
	screen, first := uiWait(a, func(n uiNode) bool { return idIs("button_always")(n) || idIs("path")(n) }, 6)
	if first == nil {
		return errors.New("the file picker did not open")
	}
	if idIs("button_always")(*first) {
		uiTapNode(a, uiFind(screen, textIs("TV File Picker")), 900*time.Millisecond)
		uiTapNode(a, first, 2500*time.Millisecond)
		if _, n := uiWait(a, idIs("path"), 6); n == nil {
			return errors.New("the file picker did not open")
		}
	}
	if err := pickFile(a, "Download", filepath.Base(remote)); err != nil {
		return err
	}
	_, card := uiWait(a, func(n uiNode) bool { return idIs("tunnel_name")(n) && n.Text == tunnelName }, 8)
	_, _ = a.sh("rm", "-f", remote)
	if card == nil {
		return errors.New("WireGuard did not accept the tunnel profile")
	}
	log("  + tunnel profile imported")

	// One press switches the tunnel on; pressing again would switch it off, so
	// wait for it properly before trying a second time.
	for try := 0; try < 2 && !tunnelUp(a); try++ {
		uiTapNode(a, card, 2*time.Second)
		for wait := 0; wait < 5 && !tunnelUp(a); wait++ {
			// The first tunnel on a box makes Android ask to allow it.
			if screen, _ := dumpUINodes(a); len(screen) > 0 {
				if allow := uiFind(screen, idIs("button1")); allow != nil {
					uiTapNode(a, allow, time.Second)
				}
			}
			time.Sleep(1500 * time.Millisecond)
		}
	}
	if !tunnelUp(a) {
		return errors.New("the tunnel did not switch on")
	}
	log("  + tunnel switched on")
	if out, err := a.sh("settings", "put", "secure", "always_on_vpn_app", wireguardPackage); err != nil {
		return fmt.Errorf("keeping the tunnel always on: %v %s", err, out)
	}
	lock := "0"
	if lockdown {
		lock = "1"
	}
	_, _ = a.sh("settings", "put", "secure", "always_on_vpn_lockdown", lock)
	_, _ = a.sh("input", "keyevent", "KEYCODE_HOME")
	return nil
}

// removeTunnel takes the home tunnel off a box and lifts the always-on rule.
func removeTunnel(a ADB) {
	_, _ = a.sh("settings", "put", "secure", "always_on_vpn_lockdown", "0")
	_, _ = a.sh("settings", "delete", "secure", "always_on_vpn_app")
	if ok, _ := packageInstalledForUser(a, wireguardPackage); !ok || openWireGuard(a) != nil {
		return
	}
	nodes, _ := dumpUINodes(a)
	card := uiFind(nodes, func(n uiNode) bool { return idIs("tunnel_name")(n) && n.Text == tunnelName })
	if card == nil {
		return
	}
	if tunnelUp(a) {
		uiTapNode(a, card, 2*time.Second)
	}
	uiTapNode(a, uiFind(nodes, idIs("delete_button")), 1500*time.Millisecond)
	_, card = uiWait(a, func(n uiNode) bool { return idIs("tunnel_name")(n) && n.Text == tunnelName }, 4)
	uiTapNode(a, card, 2*time.Second)
	_, _ = a.sh("am", "force-stop", wireguardPackage)
	_, _ = a.sh("input", "keyevent", "KEYCODE_HOME")
}
