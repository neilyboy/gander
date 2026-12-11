package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"sync"
	"time"
)

type fleetBoxDetails struct {
	IP                string `json:"ip"`
	Name              string `json:"name,omitempty"`
	Online            bool   `json:"online"`
	Error             string `json:"error,omitempty"`
	Model             string `json:"model,omitempty"`
	Maker             string `json:"maker,omitempty"`
	Android           string `json:"android,omitempty"`
	Foreground        string `json:"foreground,omitempty"`
	WifiSignal        string `json:"wifiSignal,omitempty"`
	IPAddress         string `json:"ipAddress,omitempty"`
	InternetReachable bool   `json:"internetReachable"`
	Group             string `json:"group,omitempty"`
	ABI               string `json:"abi,omitempty"`
	CheckedAt         int64  `json:"checkedAt"`
}

func (a ADB) runBytes(timeout time.Duration, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	full := args
	if a.target != "" {
		full = append([]string{"-s", a.target}, args...)
	}
	out, err := exec.CommandContext(ctx, a.path, full...).Output()
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (a ADB) runBytesLimited(timeout time.Duration, limit int64, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	full := args
	if a.target != "" {
		full = append([]string{"-s", a.target}, args...)
	}
	cmd := exec.CommandContext(ctx, a.path, full...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	n, copyErr := io.Copy(&buf, io.LimitReader(stdout, limit+1))
	if n > limit {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return nil, fmt.Errorf("command output exceeded %d bytes", limit)
	}
	waitErr := cmd.Wait()
	if copyErr != nil {
		return nil, copyErr
	}
	if waitErr != nil {
		return nil, waitErr
	}
	return buf.Bytes(), nil
}

func shellFirst(a ADB, command string) string {
	out, _ := a.sh("sh", "-c", command)
	return strings.TrimSpace(strings.ReplaceAll(out, "\r", ""))
}

func inspectFleetBox(ip string) fleetBoxDetails {
	st := fleetBoxDetails{IP: ip, CheckedAt: time.Now().UnixMilli()}
	a, err := connect(ip, func(string) {})
	if err != nil {
		st.Error = "not reachable"
		return st
	}
	st.Online = true
	st.Name = deviceName(a)
	st.Model, _ = a.sh("getprop", "ro.product.model")
	st.Maker, _ = a.sh("getprop", "ro.product.manufacturer")
	st.Android, _ = a.sh("getprop", "ro.build.version.release")
	st.ABI, _ = a.sh("getprop", "ro.product.cpu.abi")
	focus := ""
	windowDump := shellFirst(a, "dumpsys window windows")
	for _, line := range strings.Split(windowDump, "\n") {
		if strings.Contains(line, "mCurrentFocus") {
			focus = line
			break
		}
	}
	if focus == "" {
		for _, line := range strings.Split(windowDump, "\n") {
			if strings.Contains(line, "mFocusedApp") {
				focus = line
				break
			}
		}
	}
	if i := strings.Index(focus, " u0 "); i >= 0 {
		focus = focus[i+4:]
	}
	if fields := strings.Fields(focus); len(fields) > 0 {
		pkg := strings.Trim(fields[0], "}")
		if j := strings.Index(pkg, "/"); j >= 0 {
			pkg = pkg[:j]
		}
		if strings.Contains(pkg, ".") {
			st.Foreground = pkg
		}
	}
	if out := shellFirst(a, "dumpsys wifi 2>/dev/null | grep -m1 -o 'RSSI: *-[0-9]*'"); out != "" {
		st.WifiSignal = strings.TrimSpace(strings.TrimPrefix(out, "RSSI:")) + " dBm"
	}
	if out := shellFirst(a, "ip -4 addr show wlan0 2>/dev/null | grep -m1 -o 'inet [0-9.]*'"); out != "" {
		st.IPAddress = strings.TrimSpace(strings.TrimPrefix(out, "inet"))
	}
	if out := shellFirst(a, "ping -c 1 -W 2 1.1.1.1 >/dev/null 2>&1 && echo yes || echo no"); out == "yes" {
		st.InternetReachable = true
	}
	return st
}

func fleetDetails(ips []string) []fleetBoxDetails {
	out := make([]fleetBoxDetails, len(ips))
	var wg sync.WaitGroup
	for i, ip := range ips {
		wg.Add(1)
		go func(i int, ip string) {
			defer wg.Done()
			out[i] = inspectFleetBox(ip)
		}(i, ip)
	}
	wg.Wait()
	state := loadState()
	groups := map[string]string{}
	for _, b := range state.Boxes {
		groups[b.ID], groups[b.Address] = b.Group, b.Group
	}
	for i := range out {
		out[i].Group = groups[out[i].IP]
	}
	return out
}

func fleetScreenshot(ip string) ([]byte, error) {
	a, err := connect(ip, func(string) {})
	if err != nil {
		return nil, err
	}
	png, err := a.runBytes(20*time.Second, "exec-out", "screencap", "-p")
	if err != nil {
		return nil, err
	}
	if len(png) < 100 || !bytes.HasPrefix(png, []byte{0x89, 'P', 'N', 'G'}) {
		return nil, fmt.Errorf("box did not return a valid screenshot")
	}
	return png, nil
}

var allowedRemoteKeys = map[string]bool{
	"up": true, "down": true, "left": true, "right": true, "center": true, "back": true,
	"home": true, "menu": true, "playpause": true, "volumeup": true, "volumedown": true, "mute": true,
}

func fleetControl(ip, action, value string, log logger) error {
	a, err := connect(ip, func(m string) { log("%s", m) })
	if err != nil {
		return err
	}
	keycodes := map[string]string{
		"up": "KEYCODE_DPAD_UP", "down": "KEYCODE_DPAD_DOWN", "left": "KEYCODE_DPAD_LEFT", "right": "KEYCODE_DPAD_RIGHT",
		"center": "KEYCODE_DPAD_CENTER", "back": "KEYCODE_BACK", "home": "KEYCODE_HOME", "menu": "KEYCODE_MENU",
		"playpause": "KEYCODE_MEDIA_PLAY_PAUSE", "volumeup": "KEYCODE_VOLUME_UP", "volumedown": "KEYCODE_VOLUME_DOWN", "mute": "KEYCODE_VOLUME_MUTE",
	}
	switch action {
	case "key":
		if !allowedRemoteKeys[value] {
			return fmt.Errorf("unsupported key %q", value)
		}
		out, err := a.sh("input", "keyevent", keycodes[value])
		if err != nil {
			return fmt.Errorf("key failed: %v %s", err, out)
		}
		log("sent %s to %s", value, ip)
	case "text":
		if strings.TrimSpace(value) == "" {
			return fmt.Errorf("text required")
		}
		out, err := a.sh("input", "text", value)
		if err != nil {
			return fmt.Errorf("text input failed: %v %s", err, out)
		}
		log("typed text on %s", ip)
	case "wake":
		_, err = a.sh("input", "keyevent", "KEYCODE_WAKEUP")
	case "sleep":
		_, err = a.sh("input", "keyevent", "KEYCODE_SLEEP")
	case "reboot":
		_, err = a.run(15*time.Second, "reboot")
	case "launch":
		if value == "" {
			return fmt.Errorf("package required")
		}
		var out string
		out, err = a.sh("monkey", "-p", value, "-c", "android.intent.category.LEANBACK_LAUNCHER", "1")
		if err != nil || strings.Contains(out, "No activities") {
			out, err = a.sh("monkey", "-p", value, "1")
		}
		if err != nil {
			return fmt.Errorf("launch failed: %v %s", err, out)
		}
		log("launched %s on %s", value, ip)
	case "restart":
		if value == "" {
			return fmt.Errorf("package required")
		}
		_, _ = a.sh("am", "force-stop", value)
		time.Sleep(900 * time.Millisecond)
		out, e := a.sh("monkey", "-p", value, "-c", "android.intent.category.LEANBACK_LAUNCHER", "1")
		if e != nil || strings.Contains(out, "No activities") {
			out, e = a.sh("monkey", "-p", value, "1")
		}
		err = e
		if err != nil {
			return fmt.Errorf("restart failed: %v %s", err, out)
		}
		log("restarted %s on %s", value, ip)
	default:
		return fmt.Errorf("unsupported action %q", action)
	}
	return err
}

func desiredStateCheck(ip string, desired []string) ([]string, error) {
	if len(desired) == 0 {
		return nil, nil
	}
	a, err := connect(ip, func(string) {})
	if err != nil {
		return nil, err
	}
	missing := []string{}
	for _, id := range desired {
		app, ok := catalogAppByID(id)
		if !ok || app.PackageName == "" {
			missing = append(missing, id)
			continue
		}
		out, _ := a.sh("pm", "path", app.PackageName)
		if strings.TrimSpace(out) == "" {
			missing = append(missing, id)
		}
	}
	return missing, nil
}

func enforceDesiredState(ip string, desired []string, log logger) error {
	missing, err := desiredStateCheck(ip, desired)
	if err != nil {
		return err
	}
	a, err := connect(ip, func(m string) { log("%s", m) })
	if err != nil {
		return err
	}
	wantsTumbleTV := false
	for _, id := range desired {
		if id == "tumbletv" {
			wantsTumbleTV = true
		}
	}
	if len(missing) == 0 {
		log("%s matches desired app state", ip)
		if wantsTumbleTV {
			box, found := boxByID(ip)
			if !found {
				box = BoxRecord{ID: ip, Address: ip}
			}
			return configureTumbleTV(a, box, log)
		}
		return nil
	}
	log("%s missing desired apps: %s", ip, strings.Join(missing, ", "))
	installed, installErr := installCatalogApps(a, missing, false, log)
	configErr := configureInstalledPlayers(a, ip, installed, log)
	if installErr != nil && configErr != nil {
		return fmt.Errorf("%v; %v", installErr, configErr)
	}
	if installErr != nil {
		return installErr
	}
	return configErr
}
