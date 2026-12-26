package main

import (
	"errors"
	"net/url"
	"strings"
	"time"
)

const siloPackage = "org.siloserver.silo"

// siloLogin holds what the Silo TV app asks for on first run.
type siloLogin struct {
	URL, Username, Password string
}

func (s siloLogin) valid() error {
	u, err := url.Parse(strings.TrimSpace(s.URL))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return errors.New("enter the Silo address as a full http:// or https:// URL")
	}
	if strings.TrimSpace(s.Username) == "" || s.Password == "" {
		return errors.New("enter the Silo username and password")
	}
	return nil
}

// inputText types into the focused field; `input text` takes spaces as %s.
func inputText(a ADB, value string) error {
	_, err := a.sh("input", "text", strings.ReplaceAll(value, " ", "%s"))
	time.Sleep(700 * time.Millisecond)
	return err
}

func siloField(a ADB, placeholder string) bool {
	nodes, err := dumpUINodes(a)
	if err != nil {
		return false
	}
	label := uiFind(nodes, textIs(placeholder))
	if label == nil {
		return false
	}
	x, y, ok := boundsCenter(label.Bounds)
	if !ok {
		return false
	}
	// The label sits inside its text field; tap the field that contains it.
	for i := range nodes {
		if strings.Contains(nodes[i].Class, "EditText") && boundsContain(nodes[i].Bounds, x, y) {
			return uiTapNode(a, &nodes[i], 900*time.Millisecond)
		}
	}
	return uiTapNode(a, label, 900*time.Millisecond)
}

// signInSilo types the server address and account into a freshly installed
// Silo TV app. The app offers no other way to receive a sign-in, so this
// follows its own screens: address, "Sign in with a password", then the form.
func signInSilo(a ADB, s siloLogin, log logger) error {
	if err := s.valid(); err != nil {
		return err
	}
	if ok, err := packageInstalledForUser(a, siloPackage); err != nil || !ok {
		return errors.New("Silo is not installed on this box")
	}
	_, _ = a.sh("input", "keyevent", "KEYCODE_WAKEUP")
	_, _ = a.sh("am", "force-stop", siloPackage)
	out, err := a.sh("am", "start", "-n", siloPackage+"/.tv.MainTvActivity")
	if err != nil || strings.Contains(out, "Error") {
		return errors.New("Silo did not open")
	}
	_, first := uiWait(a, func(n uiNode) bool { return textIs("Enter server address")(n) || textIs("Connect")(n) }, 12)
	if first == nil {
		return warningErr("Silo is already set up on this box or shows an unfamiliar screen; its sign-in was left alone")
	}
	if textIs("Enter server address")(*first) {
		if !uiNavigateToText(a, "Enter server address", 8) {
			uiTapNode(a, first, 1500*time.Millisecond)
		}
		if _, n := uiWait(a, textIs("Connect"), 8); n == nil {
			return errors.New("Silo's address screen did not open")
		}
	}
	nodes, _ := dumpUINodes(a)
	if !uiTapNode(a, uiFind(nodes, func(n uiNode) bool { return strings.Contains(n.Class, "EditText") }), 900*time.Millisecond) {
		return errors.New("Silo's address field was not found")
	}
	if err := inputText(a, strings.TrimSpace(s.URL)); err != nil {
		return err
	}
	uiKey(a, "KEYCODE_BACK", 900*time.Millisecond) // closes the on-screen keyboard only
	if !uiNavigateToText(a, "Connect", 8) && !uiTapText(a, "Connect") {
		return errors.New("Silo's Connect button was not found")
	}
	log("  + server address entered")
	_, next := uiWait(a, func(n uiNode) bool { return textIs("Sign in with a password")(n) || textIs("Username")(n) }, 20)
	if next == nil {
		return errors.New("Silo could not reach that server from this box; check the address and, for a home address, the VPN")
	}
	if textIs("Sign in with a password")(*next) {
		if !uiNavigateToText(a, "Sign in with a password", 10) && !uiTapText(a, "Sign in with a password") {
			return errors.New("Silo's password sign-in option could not be opened")
		}
		if _, n := uiWait(a, textIs("Username"), 8); n == nil {
			return errors.New("Silo's sign-in form did not open; password sign-in may be switched off on the server")
		}
	}
	if !siloField(a, "Username") {
		return errors.New("Silo's username field was not found")
	}
	if err := inputText(a, strings.TrimSpace(s.Username)); err != nil {
		return err
	}
	uiKey(a, "KEYCODE_BACK", 900*time.Millisecond)
	if !siloField(a, "Password") {
		return errors.New("Silo's password field was not found")
	}
	if err := inputText(a, s.Password); err != nil {
		return err
	}
	uiKey(a, "KEYCODE_BACK", 900*time.Millisecond)
	if !uiNavigateToText(a, "Sign in", 8) && !uiTapText(a, "Sign in") {
		return errors.New("Silo's Sign in button was not found")
	}
	// The form goes away once the account is accepted.
	for i := 0; i < 15; i++ {
		time.Sleep(time.Second)
		nodes, err := dumpUINodes(a)
		if err == nil && uiFind(nodes, textIs("Password")) == nil && uiFind(nodes, textIs("Signing in…")) == nil && uiFind(nodes, textIs("Sign in")) == nil {
			log("  + signed in to Silo")
			_, _ = a.sh("input", "keyevent", "KEYCODE_HOME")
			return nil
		}
	}
	_, _ = a.sh("input", "keyevent", "KEYCODE_HOME")
	return errors.New("Silo did not accept that username and password")
}
