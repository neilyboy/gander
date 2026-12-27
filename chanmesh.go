package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

type chanmeshClient struct {
	base     string
	username string
	password string
}

type deviceCredentials struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

func newChanmeshClient(cm ChanMeshSettings) (*chanmeshClient, error) {
	base := strings.TrimRight(strings.TrimSpace(cm.URL), "/")
	if base == "" {
		return nil, errors.New("ChanMesh URL is not configured")
	}
	u, err := url.Parse(base)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, errors.New("ChanMesh URL must be a complete HTTP or HTTPS URL")
	}
	if cm.Username == "" || cm.Password == "" {
		return nil, errors.New("ChanMesh admin username and password are required for automatic player setup")
	}
	return &chanmeshClient{base: base, username: cm.Username, password: cm.Password}, nil
}

func (c *chanmeshClient) doJSON(method, path string, body any, out any) error {
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, c.base+path, reader)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.SetBasicAuth(c.username, c.password)
	resp, err := httpc.Do(req)
	if err != nil {
		return errors.New("could not reach ChanMesh admin API")
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode == http.StatusUnauthorized {
		return errors.New("ChanMesh no longer accepts the admin password saved under Integrations. Enter the current one there, or leave the box login blank to use the shared household login")
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		var apiErr struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(raw, &apiErr)
		if apiErr.Error != "" {
			return fmt.Errorf("ChanMesh admin API: %s", apiErr.Error)
		}
		return fmt.Errorf("ChanMesh admin API returned %s", resp.Status)
	}
	if out != nil && len(raw) > 0 {
		return json.Unmarshal(raw, out)
	}
	return nil
}

func (c *chanmeshClient) deviceExists(username string) (bool, error) {
	var state struct {
		Devices []struct {
			Username string `json:"Username"`
		} `json:"devices"`
	}
	if err := c.doJSON("GET", "/api/state", nil, &state); err != nil {
		return false, err
	}
	for _, device := range state.Devices {
		if device.Username == username {
			return true, nil
		}
	}
	return false, nil
}

func (c *chanmeshClient) createDevice(name, username, password string) (string, error) {
	form := map[string]string{"Name": name, "Username": username, "Password": password}
	if err := c.doJSON("POST", "/api/devices", form, nil); err == nil {
		return password, nil
	}
	// Older ChanMesh builds generate the password and reject unknown form fields.
	var creds deviceCredentials
	form = map[string]string{"Name": name, "Username": username}
	if err := c.doJSON("POST", "/api/devices", form, &creds); err != nil {
		return "", err
	}
	if creds.Password == "" {
		return "", errors.New("ChanMesh did not return the new device password")
	}
	return creds.Password, nil
}

func (c *chanmeshClient) validateDevice(username, password string) (bool, error) {
	q := url.Values{"username": {username}, "password": {password}}.Encode()
	req, err := http.NewRequest("GET", c.base+"/player_api.php?"+q, nil)
	if err != nil {
		return false, err
	}
	resp, err := httpc.Do(req)
	if err != nil {
		return false, errors.New("could not reach the ChanMesh player API")
	}
	defer resp.Body.Close()
	var result struct {
		UserInfo struct {
			Auth any `json:"auth"`
		} `json:"user_info"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&result); err != nil {
		return false, errors.New("ChanMesh player API returned invalid JSON")
	}
	switch v := result.UserInfo.Auth.(type) {
	case float64:
		return v == 1, nil
	case string:
		return v == "1", nil
	case bool:
		return v, nil
	default:
		return false, nil
	}
}

func chanmeshUsernameForBox(box BoxRecord, cm ChanMeshSettings) string {
	if strings.TrimSpace(box.ChanMeshUser) != "" {
		return cleanID(box.ChanMeshUser)
	}
	return cleanID(cm.SharedDeviceName)
}

func saveDeviceCredential(cred DeviceCredential) error {
	return mutateState(func(s *AppState) error {
		if s.DeviceCredentials == nil {
			s.DeviceCredentials = map[string]DeviceCredential{}
		}
		s.DeviceCredentials[cred.Username] = cred
		return nil
	})
}

var chanmeshCredentialMu sync.Mutex

func ensureChanmeshCredential(box BoxRecord, log logger) (DeviceCredential, error) {
	chanmeshCredentialMu.Lock()
	defer chanmeshCredentialMu.Unlock()
	state := loadState()
	cm := state.ChanMesh
	client, err := newChanmeshClient(cm)
	if err != nil {
		return DeviceCredential{}, err
	}
	username := chanmeshUsernameForBox(box, cm)
	if username == "" || username == "admin" {
		return DeviceCredential{}, errors.New("no valid ChanMesh device username is configured for this box")
	}
	if stored, ok := state.DeviceCredentials[username]; ok && stored.Password != "" && stored.Server == client.base {
		valid, err := client.validateDevice(username, stored.Password)
		if err != nil {
			return DeviceCredential{}, err
		}
		if valid {
			return stored, nil
		}
		return DeviceCredential{}, errors.New("saved ChanMesh login no longer works; check the device mapping. No password was changed")
	}

	displayName := box.Name
	if displayName == "" {
		displayName = username
	}
	password := randHex(12)
	exists, err := client.deviceExists(username)
	if err != nil {
		return DeviceCredential{}, err
	}
	if exists {
		return DeviceCredential{}, errors.New("existing ChanMesh account is not linked; choose a new device username or restore its saved credentials. No password was changed")
	} else {
		password, err = client.createDevice(displayName, username, password)
		if err != nil {
			return DeviceCredential{}, err
		}
		log("  created ChanMesh device %s", username)
	}
	valid, err := client.validateDevice(username, password)
	if err != nil {
		return DeviceCredential{}, err
	}
	if !valid {
		return DeviceCredential{}, errors.New("ChanMesh rejected the newly configured device credential")
	}
	cred := DeviceCredential{Username: username, Server: client.base, Password: password, UpdatedAt: time.Now().UnixMilli()}
	if err := saveDeviceCredential(cred); err != nil {
		return DeviceCredential{}, err
	}
	return cred, nil
}

func playerFacingChanmeshURL(raw string) (string, error) {
	base := strings.TrimRight(strings.TrimSpace(raw), "/")
	u, err := url.Parse(base)
	if err != nil || u.Hostname() == "" {
		return "", errors.New("ChanMesh URL must be a complete URL the boxes can reach")
	}
	host := u.Hostname()
	if strings.EqualFold(host, "localhost") || net.ParseIP(host).IsLoopback() {
		return "", errors.New("ChanMesh URL must be the server LAN address, not localhost, because the boxes fetch it directly")
	}
	return base, nil
}

func selectPackageAPKPath(pmPathOutput string) string {
	paths := []string{}
	for _, line := range strings.Split(pmPathOutput, "\n") {
		line = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "package:"))
		if line != "" {
			paths = append(paths, line)
		}
	}
	for _, path := range paths {
		if filepath.Base(path) == "base.apk" {
			return path
		}
	}
	if len(paths) > 0 {
		return paths[0]
	}
	return ""
}

func installedPackageAPKHash(a ADB, pkg string) (string, error) {
	out, err := a.sh("pm", "path", pkg)
	if err != nil {
		return "", err
	}
	apkPath := selectPackageAPKPath(out)
	if apkPath == "" {
		return "", errors.New("package has no installed APK path")
	}
	h := sha256.New()
	n, err := a.streamStdout(2*time.Minute, h, "exec-out", "cat", apkPath)
	if err != nil {
		return "", err
	}
	if n == 0 {
		return "", errors.New("installed APK read was empty")
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

func managedCatalogAPKHash(app CatalogApp, abi string) (string, error) {
	rel, err := latestReleaseForApp(app)
	if err != nil {
		return "", err
	}
	asset := chooseAPKAsset(rel.Assets, abi, app.AssetMatch)
	if asset == nil {
		return "", fmt.Errorf("%s release %s has no matching APK", app.Name, rel.Tag)
	}
	path, err := downloadFile(asset.URL, filepath.Join(dataDir, "downloads", app.ID+"-"+rel.Tag))
	if err != nil {
		return "", err
	}
	if strings.HasSuffix(strings.ToLower(path), ".zip") {
		path, err = extractAPKFromZip(path)
		if err != nil {
			return "", err
		}
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(raw)
	return fmt.Sprintf("%x", sum), nil
}

func verifyManagedPlayer(a ADB, box BoxRecord, app CatalogApp, pkg string, log logger) error {
	if pkg == "" {
		return fmt.Errorf("%s does not have a package name yet", app.Name)
	}
	abi := box.ABI
	if abi == "" {
		abi = shellFirst(a, "getprop ro.product.cpu.abi")
	}
	expected, err := managedCatalogAPKHash(app, abi)
	if err != nil {
		return fmt.Errorf("getting the managed %s release for verification: %v", app.Name, err)
	}
	installed, err := installedPackageAPKHash(a, pkg)
	if err != nil {
		return fmt.Errorf("reading the installed %s APK for verification: %v", app.Name, err)
	}
	if installed != expected {
		return fmt.Errorf("refusing to send ChanMesh credentials because the installed %s build does not exactly match the managed release", app.Name)
	}
	log("  + verified %s matches the managed release build", app.Name)
	return nil
}

func configureChanmeshPlayer(a ADB, box BoxRecord, app CatalogApp, pkg string, log logger) error {
	return syncManagedPlayer(a, box, app, pkg, log, false)
}

func syncManagedPlayer(a ADB, box BoxRecord, app CatalogApp, pkg string, log logger, existingOnly bool) error {
	return syncPlayerWithPolicy(a, box, app, pkg, log, existingOnly, "")
}

func syncPlayerWithPolicy(a ADB, box BoxRecord, app CatalogApp, pkg string, log logger, existingOnly bool, baseline string) error {
	state := loadState()
	if !state.ChanMesh.AutoSync {
		if existingOnly {
			return errors.New("enable ChanMesh sync in Integrations first")
		}
		return nil
	}
	if app.ConfigProtocol != "tumbletv-config" {
		return fmt.Errorf("%s uses unsupported config protocol %q", app.Name, app.ConfigProtocol)
	}
	if app.ConfigActivity == "" {
		return fmt.Errorf("%s has no config activity configured", app.Name)
	}
	activityPackage := strings.SplitN(app.ConfigActivity, "/", 2)[0]
	if activityPackage != pkg {
		return fmt.Errorf("refusing to send ChanMesh credentials because %s config activity belongs to %s, not the verified package %s", app.Name, activityPackage, pkg)
	}
	serial := adbDeviceSerial(a)
	stateMu.Lock()
	book, bookErr := readBook()
	stateMu.Unlock()
	if bookErr != nil {
		return bookErr
	}
	if _, blocked := book.Devices[recipientKey(serial)]; blocked || serial == "" || serial != normalizedSerial(box.Serial) {
		return errors.New("household sign-in requires a verified household TV")
	}
	verified := false
	for _, saved := range state.Boxes {
		if saved.Serial == serial && saved.ID == box.ID {
			verified = true
		}
	}
	if !verified {
		return errors.New("device is not in the household inventory")
	}
	base, err := playerFacingChanmeshURL(state.ChanMesh.URL)
	if err != nil {
		return err
	}
	if baseline != "" {
		if pkg != "tv.vanilla.live" || app.ID != "tumbletv" || !confirmedPlayerPin(a, baseline) {
			return errors.New("cannot confirm approved player for this login")
		}
	} else if err := verifyManagedPlayer(a, box, app, pkg, log); err != nil {
		return err
	}
	var cred DeviceCredential
	if existingOnly {
		username := chanmeshUsernameForBox(box, state.ChanMesh)
		client, e := newChanmeshClient(state.ChanMesh)
		if e != nil {
			return errors.New("check the ChanMesh integration")
		}
		cred = state.DeviceCredentials[username]
		if username == "" || username == "admin" || cred.Username != username || cred.Server != client.base || cred.Password == "" {
			return errors.New("no saved device login for this mapping")
		}
		valid, e := client.validateDevice(username, cred.Password)
		if e != nil || !valid {
			return errors.New("could not validate saved login; nothing was changed")
		}
	} else {
		cred, err = ensureChanmeshCredential(box, log)
		if err != nil {
			return err
		}
	}
	config := map[string]any{"livetv": map[string]any{"xc": map[string]string{"url": base, "username": cred.Username, "password": cred.Password}}}
	raw, err := json.Marshal(config)
	if err != nil {
		return err
	}
	encoded := base64.StdEncoding.EncodeToString(raw)
	if adbDeviceSerial(a) != serial || baseline != "" && !confirmedPlayerPin(a, baseline) {
		return errors.New("TV or build changed before sign-in")
	}
	log("==> Configuring %s with the verified device login", app.Name)
	out, err := a.sh("am", "start", "-n", app.ConfigActivity, "--es", "config_b64", encoded)
	if err != nil || strings.Contains(out, "Error") {
		return fmt.Errorf("starting %s with the managed config failed", app.Name)
	}
	log("  + %s launched with its managed ChanMesh source", app.Name)
	return nil
}

func configureInstalledPlayers(a ADB, boxID string, installed map[string]string, log logger) error {
	if !loadState().ChanMesh.AutoSync {
		return nil
	}
	box, found := boxByID(boxID)
	if !found {
		box = BoxRecord{ID: boxID, Address: boxID}
	}
	ids := make([]string, 0, len(installed))
	for id := range installed {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	problems := []error{}
	for _, id := range ids {
		app, ok := catalogAppByID(id)
		if !ok || app.ConfigProtocol == "" {
			continue
		}
		pkg := installed[id]
		if pkg == "" {
			pkg = app.PackageName
		}
		if pkg == "" {
			problems = append(problems, fmt.Errorf("%s package name is unknown", app.Name))
			continue
		}
		present, err := packageInstalledForUser(a, pkg)
		if err != nil {
			problems = append(problems, fmt.Errorf("checking whether %s is installed: %v", app.Name, err))
			continue
		}
		if !present {
			continue
		}
		if err := configureChanmeshPlayer(a, box, app, pkg, log); err != nil {
			problems = append(problems, err)
		}
	}
	return errors.Join(problems...)
}
