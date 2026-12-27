package main

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

func adbName() string {
	if runtime.GOOS == "windows" {
		return "adb.exe"
	}
	return "adb"
}

// findADB prefers the copy this app downloaded, then adb on PATH, then common SDK folders.
func findADB() string {
	own := filepath.Join(dataDir, "platform-tools", adbName())
	if fileExists(own) {
		return own
	}
	if p, err := exec.LookPath("adb"); err == nil {
		return p
	}
	home, _ := os.UserHomeDir()
	for _, p := range []string{
		filepath.Join(home, "platform-tools", adbName()),
		filepath.Join(home, "Android", "platform-tools", adbName()),
		filepath.Join(home, "Android", "Sdk", "platform-tools", adbName()),
		filepath.Join(home, "Library", "Android", "sdk", "platform-tools", adbName()),
		filepath.Join(os.Getenv("LOCALAPPDATA"), "Android", "Sdk", "platform-tools", adbName()),
	} {
		if fileExists(p) {
			return p
		}
	}
	return ""
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

// downloadADB fetches Google's official platform-tools for this OS into the data folder.
func downloadADB() (string, error) {
	osName := map[string]string{"windows": "windows", "darwin": "darwin", "linux": "linux"}[runtime.GOOS]
	if osName == "" {
		return "", fmt.Errorf("no platform-tools build for %s", runtime.GOOS)
	}
	url := "https://dl.google.com/android/repository/platform-tools-latest-" + osName + ".zip"
	resp, err := http.Get(url)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("download failed: %s", resp.Status)
	}
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return "", err
	}
	for _, f := range zr.File {
		dst := filepath.Join(dataDir, filepath.FromSlash(f.Name))
		if !strings.HasPrefix(dst, filepath.Clean(dataDir)+string(os.PathSeparator)) {
			continue
		}
		if f.FileInfo().IsDir() {
			_ = os.MkdirAll(dst, 0o755)
			continue
		}
		_ = os.MkdirAll(filepath.Dir(dst), 0o755)
		rc, err := f.Open()
		if err != nil {
			return "", err
		}
		out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, f.Mode()|0o600)
		if err == nil {
			_, err = io.Copy(out, rc)
			out.Close()
		}
		rc.Close()
		if err != nil {
			return "", err
		}
	}
	p := filepath.Join(dataDir, "platform-tools", adbName())
	_ = os.Chmod(p, 0o755)
	if !fileExists(p) {
		return "", errors.New("adb not found in download")
	}
	return p, nil
}

type ADB struct {
	path   string
	target string
}

// adbServerPort keeps Gander's adb server separate from a server already running
// on the host. That matters when the container uses host networking: localhost:5037
// otherwise reaches the host's potentially older or differently built adb server.
func adbServerPort() string {
	if port := strings.TrimSpace(os.Getenv("GANDER_ADB_SERVER_PORT")); port != "" {
		return port
	}
	return "15037"
}

func (a ADB) commandArgs(args ...string) []string {
	full := []string{"-P", adbServerPort()}
	if a.target != "" {
		full = append(full, "-s", a.target)
	}
	return append(full, args...)
}

func (a ADB) run(timeout time.Duration, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, a.path, a.commandArgs(args...)...).CombinedOutput()
	s := strings.ReplaceAll(string(out), "\r", "")
	if err != nil && strings.TrimSpace(s) != "" {
		err = fmt.Errorf("%s", strings.TrimSpace(s))
	}
	return s, err
}

// sh runs one command line on the box; args are shell-quoted for the remote /system/bin/sh.
func (a ADB) sh(args ...string) (string, error) {
	q := make([]string, len(args))
	for i, s := range args {
		q[i] = shQuote(s)
	}
	out, err := a.run(60*time.Second, "shell", strings.Join(q, " "))
	return strings.TrimSpace(out), err
}

func shQuote(s string) string {
	if s == "" {
		return "''"
	}
	safe := true
	for _, c := range s {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.ContainsRune("-_./:=+@%,", c)) {
			safe = false
			break
		}
	}
	if safe {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func normalizeTarget(ip string) string {
	ip = strings.TrimSpace(ip)
	if ip == "" {
		return ""
	}
	if !strings.Contains(ip, ":") {
		ip += ":5555"
	}
	return ip
}

var adbConnectMu sync.Mutex

func adbConnect(a ADB, target string) (string, error) {
	// adb server startup is not race-safe when several fleet boxes are scanned in
	// parallel immediately after a container restart. Serialize the short connect
	// phase; subsequent shell commands still run concurrently.
	adbConnectMu.Lock()
	defer adbConnectMu.Unlock()
	_, _ = a.run(10*time.Second, "start-server")
	return a.run(20*time.Second, "connect", target)
}

func persistentADBTarget(target, servicePort string) string {
	host, currentPort, err := net.SplitHostPort(strings.TrimSpace(target))
	if err != nil || host == "" {
		return ""
	}
	servicePort = strings.TrimSpace(servicePort)
	port, err := strconv.Atoi(servicePort)
	if err != nil || port < 1 || port > 65535 || servicePort == currentPort {
		return ""
	}
	return net.JoinHostPort(host, servicePort)
}

func adbDeviceSerial(a ADB) string {
	for _, property := range []string{"ro.serialno", "ro.boot.serialno"} {
		serial, err := a.sh("getprop", property)
		serial = normalizedSerial(serial)
		if err == nil && serial != "" {
			return serial
		}
	}
	return ""
}

// preferPersistentADBTarget moves a working wireless-debugging connection to the
// box's firmware-owned TCP port when one is already exposed. Android's wireless-
// debugging port is ephemeral; on the Onn boxes the USB-debugging adb daemon keeps
// service.adb.tcp.port open across reboots, so remembering that port avoids a dead
// box entry after the first reboot.
func preferPersistentADBTarget(a ADB, log func(string)) ADB {
	_, currentPort, _ := net.SplitHostPort(a.target)
	ephemeralNotice := func() {
		if currentPort != "" && currentPort != "5555" {
			log("This box is using Android's ephemeral wireless-debugging port; on boxes that support persistent network adb, enable USB debugging too so Gander can use port 5555.")
		}
	}
	usbEnabled, err := a.sh("settings", "get", "global", "adb_enabled")
	if err != nil || strings.TrimSpace(usbEnabled) != "1" {
		ephemeralNotice()
		return a
	}
	servicePort, err := a.sh("getprop", "service.adb.tcp.port")
	if err != nil {
		return a
	}
	fixed := persistentADBTarget(a.target, servicePort)
	if fixed == "" {
		ephemeralNotice()
		return a
	}
	sourceSerial := adbDeviceSerial(a)
	if sourceSerial == "" {
		log(fmt.Sprintf("Not switching to persistent adb port %s because this box did not report a serial for identity verification", fixed))
		return a
	}
	probe := ADB{path: a.path}
	_, _ = adbConnect(probe, fixed)
	probe.target = fixed
	for i := 0; i < 6; i++ {
		state, _ := probe.run(5*time.Second, "get-state")
		if strings.TrimSpace(state) == "device" {
			probeSerial := adbDeviceSerial(probe)
			if probeSerial == sourceSerial {
				log(fmt.Sprintf("Using persistent adb port %s instead of ephemeral port %s", fixed, a.target))
				return probe
			}
			if probeSerial != "" {
				log(fmt.Sprintf("Not using persistent adb port %s because its serial does not match this box", fixed))
				return a
			}
		}
		time.Sleep(500 * time.Millisecond)
	}
	return a
}

func adbConnectFailed(out string) bool {
	return strings.Contains(out, "failed") || strings.Contains(out, "cannot")
}

func verifyConnectedBoxIdentity(a ADB, savedTarget string) error {
	rec, ok := boxByID(savedTarget)
	if !ok || rec.Serial == "" {
		stateMu.Lock()
		book, e := readBook()
		stateMu.Unlock()
		if e != nil {
			return e
		}
		if len(book.Devices) > 0 {
			id := adbDeviceSerial(a)
			if _, found := book.Devices[recipientKey(id)]; id == "" || found {
				return errors.New("use Friends & Family for recipient devices; household identity not confirmed")
			}
		}
	}
	if !ok {
		return nil
	}
	if rec.Serial == "" {
		if a.target != savedTarget {
			return fmt.Errorf("rediscovered %s but the saved box has no serial, so Gander cannot verify that it is the same device", a.target)
		}
		return nil
	}
	serial := adbDeviceSerial(a)
	if serial == "" {
		return fmt.Errorf("connected to %s but could not verify that it is the saved box because the device did not report a serial", a.target)
	}
	if serial != rec.Serial {
		return fmt.Errorf("%s is a different device than the saved box; refusing to use it", a.target)
	}
	return nil
}

func rememberRetargetedBox(original, actual string) error {
	if original == actual {
		return nil
	}
	return retargetBoxRecord(original, actual)
}

// connect runs `adb connect` and waits until the box authorizes this computer.
func connect(ip string, log func(string)) (ADB, error) {
	path := findADB()
	if path == "" {
		log("adb not found, downloading Google platform-tools...")
		p, err := downloadADB()
		if err != nil {
			return ADB{}, err
		}
		path = p
	}
	t := normalizeTarget(ip)
	if t == "" {
		return ADB{}, errors.New("enter the box's IP address")
	}
	a := ADB{path: path}
	requestedTarget := t
	out, _ := adbConnect(a, t)
	if adbConnectFailed(out) {
		host, currentPort, _ := net.SplitHostPort(t)
		if saved, ok := boxByID(t); ok && saved.Serial != "" && host != "" && currentPort != "5555" {
			persistent := net.JoinHostPort(host, "5555")
			persistentOut, _ := adbConnect(a, persistent)
			if !adbConnectFailed(persistentOut) {
				log(fmt.Sprintf("The saved wireless-debugging port is stale; trying persistent adb port %s", persistent))
				t = persistent
				out = persistentOut
			}
		}
	}
	if adbConnectFailed(out) {
		// Wireless debugging uses an ephemeral port. If a remembered IP:port went stale,
		// find the box's current _adb-tls-connect mDNS announcement by IP and try that.
		host, _, _ := net.SplitHostPort(t)
		found := ""
		for _, d := range discoverADB(path) {
			if d.IP == host {
				found = d.Address
				break
			}
		}
		if found == "" {
			return ADB{}, fmt.Errorf("could not reach %s: %s (is wireless debugging on? the port may have changed)", t, strings.TrimSpace(out))
		}
		log(fmt.Sprintf("The saved port changed; using the current wireless-debugging port %s", found))
		t = found
		out, _ = adbConnect(a, t)
		if adbConnectFailed(out) {
			return ADB{}, fmt.Errorf("could not reach %s: %s", t, strings.TrimSpace(out))
		}
	}
	a.target = t
	asked := false
	for i := 0; i < 60; i++ {
		st, _ := a.run(5*time.Second, "get-state")
		st = strings.TrimSpace(st)
		if st == "device" {
			if err := verifyConnectedBoxIdentity(a, requestedTarget); err != nil {
				return ADB{}, err
			}
			connected := preferPersistentADBTarget(a, log)
			if err := rememberRetargetedBox(requestedTarget, connected.target); err != nil {
				log(err.Error())
			}
			return connected, nil
		}
		if !asked {
			log("Waiting for the box... on the TV choose \"Always allow from this computer\" and press OK.")
			asked = true
		}
		if strings.Contains(st, "offline") || i%10 == 9 {
			_, _ = a.run(10*time.Second, "reconnect")
			_, _ = ADB{path: path}.run(10*time.Second, "connect", t)
		}
		time.Sleep(time.Second)
	}
	return ADB{}, errors.New("the box didn't authorize this computer; accept the prompt on the TV and try again")
}

type discoveredADBDevice struct {
	Name    string `json:"name"`
	Service string `json:"service"`
	Address string `json:"address"`
	IP      string `json:"ip"`
	Port    string `json:"port"`
}

// discoverADB returns wireless-debugging connect services currently visible through adb's mDNS browser.
func discoverADB(path string) []discoveredADBDevice {
	if path == "" {
		path = findADB()
	}
	if path == "" {
		return []discoveredADBDevice{}
	}
	out, err := ADB{path: path}.run(8*time.Second, "mdns", "services")
	if err != nil && strings.TrimSpace(out) == "" {
		return []discoveredADBDevice{}
	}
	found := []discoveredADBDevice{}
	for _, line := range strings.Split(out, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 3 || !strings.Contains(fields[1], "_adb-tls-connect._tcp") {
			continue
		}
		addr := fields[len(fields)-1]
		host, port, err := net.SplitHostPort(addr)
		if err != nil || host == "" || port == "" {
			continue
		}
		found = append(found, discoveredADBDevice{Name: fields[0], Service: fields[1], Address: addr, IP: host, Port: port})
	}
	return found
}

func restartADBServer(a ADB) {
	// Gander uses its own server port, so this does not kill adb sessions owned by
	// the host or by other tools.
	_, _ = a.run(5*time.Second, "kill-server")
	time.Sleep(250 * time.Millisecond)
	_, _ = a.run(10*time.Second, "start-server")
}

// pair runs `adb pair` for Android 11+ wireless debugging ("Pair device with pairing code").
func pair(hostport, code string) (string, error) {
	path := findADB()
	if path == "" {
		p, err := downloadADB()
		if err != nil {
			return "", err
		}
		path = p
	}
	hostport, code = strings.TrimSpace(hostport), strings.TrimSpace(code)
	if !strings.Contains(hostport, ":") || len(code) < 6 {
		return "", errors.New("enter the IP:port and 6-digit code shown in the pairing popup")
	}
	a := ADB{path: path}
	out, _ := a.run(30*time.Second, "pair", hostport, code)
	out = strings.TrimSpace(out)
	if strings.Contains(out, "unknown host service") {
		restartADBServer(a)
		retried, _ := a.run(30*time.Second, "pair", hostport, code)
		retried = strings.TrimSpace(retried)
		if strings.Contains(retried, "Successfully paired") {
			return retried, nil
		}
		if retried != "" {
			out += "\nafter restarting Gander's adb server: " + retried
		}
	}
	if !strings.Contains(out, "Successfully paired") {
		return out, fmt.Errorf("pairing failed: %s", out)
	}
	return out, nil
}
