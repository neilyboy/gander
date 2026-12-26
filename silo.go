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
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.ForceQuery {
		return errors.New("enter the HTTPS Silo server address without credentials, query or fragment")
	}
	if strings.TrimSpace(s.Username) == "" || s.Password == "" {
		return errors.New("enter the Silo username and password")
	}
	for _, r := range s.URL + s.Username + s.Password {
		if r < 32 || r > 126 {
			return errors.New("this TV input method supports printable ASCII only; sign in on the TV instead")
		}
	}
	return nil
}

func resolveSilo(serial string, in setupSilo) (siloLogin, error) {
	s := siloLogin{strings.TrimSpace(in.URL), strings.TrimSpace(in.Username), in.Password}
	if serial == "" {
		return s, errors.New("Silo requires a verified box")
	}
	if s.Password == "" {
		setupMu.Lock()
		prev := readSetups()[setupKey(serial)]
		setupMu.Unlock()
		if prev.SiloURL == s.URL && prev.SiloUser == s.Username && strings.HasPrefix(prev.SiloPass, secretPrefix) {
			s.Password = decryptSecret(prev.SiloPass)
		}
	}
	return s, s.valid()
}

func applySilo(serial string, in setupSilo, signIn func(siloLogin) error) error {
	s, err := resolveSilo(serial, in)
	if err != nil {
		return err
	}
	encrypted := encryptSecret(s.Password)
	if encrypted == s.Password || decryptSecret(encrypted) != s.Password {
		return errors.New("could not securely save this Silo password; nothing changed")
	}
	if err := signIn(s); err != nil {
		return err
	}
	if err := updateSetup(serial, func(rec *savedSetup) {
		rec.SiloURL, rec.SiloUser, rec.SiloPass = s.URL, s.Username, encrypted
	}); err != nil {
		return errors.New("Silo signed in but Gander could not save the account")
	}
	return nil
}

func siloSuccess(nodes []uiNode) bool {
	has := func(label string) bool {
		return uiFind(nodes, func(n uiNode) bool { return n.Package == siloPackage && textIs(label)(n) }) != nil
	}
	return !has("Sign in") && !has("Password") && (has("Who's watching?") || has("Who’s watching?") || (has("Home") && has("Search") && has("Settings")))
}

// inputText types into the focused field; `input text` takes spaces as %s.
func inputText(a ADB, value string, password bool) error {
	nodes, err := dumpUINodes(a)
	if err != nil || uiFind(nodes, func(n uiNode) bool {
		return n.Package == siloPackage && n.Focused && strings.Contains(n.Class, "EditText") && n.Password == password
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
	start := func(n uiNode) bool {
		return n.Package == siloPackage && (textIs("Enter server address")(n) || textIs("Connect")(n))
	}
	_, first := uiWait(a, func(n uiNode) bool {
		return start(n) || (n.Package == siloPackage && (textIs("Change server")(n) || textIs("Add a server")(n)))
	}, 12)
	if first != nil && !start(*first) {
		uiTapNode(a, first, time.Second)
		_, first = uiWait(a, start, 8)
	}
	if first == nil {
		return warningErr("Silo is already signed in or shows an unfamiliar screen. Sign out on the TV, choose Enter server address, then Apply Silo only. Saved details were not changed")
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
	if err := inputText(a, strings.TrimSpace(s.URL), false); err != nil {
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
		return n.Package == siloPackage && (textIs("Sign in with a password")(n) || textIs("Username")(n))
	}, 20)
	if next == nil {
		return errors.New("Silo could not reach that server from this box; check the address and, for a home address, the VPN")
	}
	if uiFind(screen, textIs("Username")) == nil {
		if !siloButton(a, "Sign in with a password") {
			return errors.New("Silo's password sign-in option could not be opened")
		}
		if _, n := uiWait(a, textIs("Username"), 8); n == nil {
			return errors.New("Silo's sign-in form did not open; password sign-in may be switched off on the server")
		}
	}
	log("  + Silo server reached; password form opened")
	if !siloField(a, "Username") {
		return errors.New("Silo's username field was not found")
	}
	if err := inputText(a, strings.TrimSpace(s.Username), false); err != nil {
		return err
	}
	fields, err = dumpUINodes(a)
	if err != nil || uiFind(fields, func(n uiNode) bool {
		return n.Package == siloPackage && strings.Contains(n.Class, "EditText") && n.Text == s.Username
	}) == nil {
		return errors.New("Silo username did not match; no password entered")
	}
	log("  + username field verified")
	siloHideKeyboard(a)
	if !siloField(a, "Password") {
		return errors.New("Silo's password field was not found")
	}
	if err := inputText(a, s.Password, true); err != nil {
		return err
	}
	siloHideKeyboard(a)
	if !siloButton(a, "Sign in") {
		return errors.New("Silo's Sign in button was not found")
	}
	log("  + sign-in submitted once; waiting for the profile picker or home screen")
	// A spinner or a vanished form is not proof of a successful sign-in.
	for i := 0; i < 15; i++ {
		time.Sleep(time.Second)
		nodes, err := dumpUINodes(a)
		if err == nil && siloSuccess(nodes) {
			log("  + signed in to Silo")
			_, _ = a.sh("input", "keyevent", "KEYCODE_HOME")
			return nil
		}
	}
	return errors.New("could not confirm Silo sign-in; check the TV. Previous saved details were kept")
}
