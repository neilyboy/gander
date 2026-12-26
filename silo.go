package main

import (
	"errors"
	"net/url"
	"strings"
	"time"
)

const siloPackage = "org.siloserver.silo"

// Silo TV can redirect hardware keystrokes mid-entry. Only the non-secret
// server address may be typed. Account authorization stays in Silo.
func (s setupSilo) valid() error {
	if s.Username != "" || s.Password != "" {
		return errors.New("Silo password entry is disabled. Refresh Gander and approve in your browser")
	}
	u, err := url.Parse(strings.TrimSpace(s.URL))
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.ForceQuery || strings.ContainsAny(s.URL, "\\#") {
		return errors.New("enter the HTTPS Silo server address without credentials, query or fragment")
	}
	for _, r := range s.URL {
		if r < 33 || r > 126 {
			return errors.New("enter a valid HTTPS address")
		}
	}
	return nil
}

func siloAddress(a ADB, s setupSilo) error {
	if err := s.valid(); err != nil {
		return err
	}
	value := s.URL
	nodes, err := dumpUINodes(a)
	if err != nil || uiFind(nodes, func(n uiNode) bool { return n.Password }) != nil || uiFind(nodes, func(n uiNode) bool {
		return n.Package == siloPackage && n.Focused && strings.Contains(n.Class, "EditText") && !n.Password
	}) == nil {
		return errors.New("Silo input focus could not be verified; nothing typed")
	}
	_, err = a.sh("input", "keyevent", "KEYCODE_MOVE_END")
	if err != nil {
		return errors.New("could not focus Silo field")
	}
	if _, err = a.sh("input", "keycombination", "KEYCODE_CTRL_LEFT", "KEYCODE_A"); err != nil {
		return errors.New("could not select Silo field")
	}
	// Android interprets %s as a space. Split literal percent signs from the following text.
	for i, part := range strings.Split(value, "%") {
		if i > 0 {
			if _, err = a.sh("input", "text", "%"); err != nil {
				return errors.New("Silo input failed")
			}
		}
		if part != "" {
			if _, err = a.sh("input", "text", strings.ReplaceAll(part, " ", "%s")); err != nil {
				return errors.New("Silo input failed")
			}
		}
	}
	time.Sleep(700 * time.Millisecond)
	return err
}

func siloHideKeyboard(a ADB) {
	out, err := a.sh("dumpsys", "input_method")
	if err == nil && strings.Contains(out, "mInputShown=true") {
		uiKey(a, "KEYCODE_BACK", 900*time.Millisecond)
	}
}

func siloButton(a ADB, label string) bool {
	nodes, err := dumpUINodes(a)
	if err != nil {
		return false
	}
	return uiTapNode(a, uiFind(nodes, func(n uiNode) bool {
		return n.Package == siloPackage && textIs(label)(n) && !strings.Contains(n.Class, "EditText")
	}), 1200*time.Millisecond)
}

func siloPickerTitle(n uiNode) bool {
	return n.Package == siloPackage && (textIs("Who's watching?")(n) || textIs("Who’s watching?")(n))
}

func siloScreen(nodes []uiNode) string {
	has := func(label string) bool {
		return uiFind(nodes, func(n uiNode) bool { return n.Package == siloPackage && textIs(label)(n) }) != nil
	}
	if has("Sign in with a password") || has("Sign in") || has("Enter server address") || has("Username") {
		return "pending"
	}
	if uiFind(nodes, siloPickerTitle) != nil && (has("Manage") || has("Change account") || has("Manage profiles")) {
		return "picker"
	}
	return "unknown"
}

func keepSilo(previous, requested string, log logger) error {
	if previous == "" || strings.TrimRight(previous, "/") != strings.TrimRight(requested, "/") {
		return warningErr("Silo is signed in. The requested server differs or is unverified. Sign out on the TV before changing servers; existing account left alone")
	}
	log("  + Silo profile picker visible; keeping the existing sign-in")
	return nil
}

func prepareSilo(a ADB, s setupSilo, previous string, pending *bool, log logger) error {
	*pending = false
	if err := s.valid(); err != nil {
		return err
	}
	if ok, err := packageInstalledForUser(a, siloPackage); err != nil || !ok {
		return errors.New("Silo is not installed on this box")
	}
	if nodes, err := dumpUINodes(a); err == nil && siloScreen(nodes) == "picker" {
		return keepSilo(previous, s.URL, log)
	}
	_, _ = a.sh("input", "keyevent", "KEYCODE_WAKEUP")
	out, err := a.sh("am", "start", "-n", siloPackage+"/.tv.MainTvActivity")
	if err != nil || strings.Contains(out, "Error") {
		return errors.New("Silo did not open")
	}
	start := func(n uiNode) bool {
		return n.Package == siloPackage && (textIs("Enter server address")(n) || textIs("Connect")(n))
	}
	screen, first := uiWait(a, func(n uiNode) bool {
		return start(n) || siloPickerTitle(n) || (n.Package == siloPackage && textIs("Change server")(n))
	}, 12)
	if siloScreen(screen) == "picker" {
		return keepSilo(previous, s.URL, log)
	}
	if first != nil && siloPickerTitle(*first) {
		return warningErr("Silo profile screen still loading; no changes made")
	}
	if first != nil && !start(*first) {
		uiTapNode(a, first, time.Second)
		_, first = uiWait(a, start, 8)
	}
	if first == nil {
		return warningErr("Silo is already signed in or shows an unfamiliar screen. The existing account was left alone")
	}
	if textIs("Enter server address")(*first) {
		if !siloButton(a, "Enter server address") {
			return errors.New("Silo's address button was not available")
		}
		if _, n := uiWait(a, textIs("Connect"), 8); n == nil {
			return errors.New("Silo's address screen did not open")
		}
	}
	nodes, _ := dumpUINodes(a)
	if !uiTapNode(a, uiFind(nodes, func(n uiNode) bool { return strings.Contains(n.Class, "EditText") }), 900*time.Millisecond) {
		return errors.New("Silo's address field was not found")
	}
	if err := siloAddress(a, s); err != nil {
		return err
	}
	fields, err := dumpUINodes(a)
	if err != nil || uiFind(fields, func(n uiNode) bool {
		return n.Package == siloPackage && strings.Contains(n.Class, "EditText") && n.Text == s.URL
	}) == nil {
		return errors.New("Silo address did not match; no credentials entered")
	}
	siloHideKeyboard(a)
	if !siloButton(a, "Connect") {
		return errors.New("Silo's Connect button was not found")
	}
	log("  + server address entered")

	screen, next := uiWait(a, func(n uiNode) bool {
		return n.Package == siloPackage && (textIs("Sign in with a password")(n) || textIs("Username")(n) || siloPickerTitle(n))
	}, 15)
	if next == nil {
		return errors.New("Silo sign-in screen not confirmed; check the TV")
	}
	if textIs("Username")(*next) {
		return errors.New("this server shows password-only sign-in; complete it directly in Silo")
	}
	if siloPickerTitle(*next) {
		if siloScreen(screen) != "picker" {
			return warningErr("Silo profile screen still loading; check the TV")
		}
		log("  + Silo profile picker visible")
		return nil
	}
	*pending = true
	log("  Silo approval pending. Open your Silo server's /activate page on this computer and verify the TV code. Setup is complete, not sign-in.")
	return nil
}
