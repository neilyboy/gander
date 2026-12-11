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

func (c *chanmeshClient) resetDevicePassword(username, password string) error {
	return c.doJSON("POST", "/api/devices/"+url.PathEscape(username)+"/reset-password", map[string]string{"Password": password}, nil)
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
		log("  stored ChanMesh credential for %s is no longer valid; rotating it", username)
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
		if err := client.resetDevicePassword(username, password); err != nil {
			return DeviceCredential{}, err
		}
		log("  rotated ChanMesh password for %s", username)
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

func managedTumbleTVAPKHash(abi string) (string, error) {
	app, ok := catalogAppByID("tumbletv")
	if !ok {
		return "", errors.New("TumbleTV is not in the app catalog")
	}
	rel, err := latestReleaseForApp(app)
	if err != nil {
		return "", err
	}
	asset := chooseAPKAsset(rel.Assets, abi, app.AssetMatch)
	if asset == nil {
		return "", fmt.Errorf("TumbleTV release %s has no matching APK", rel.Tag)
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

func verifyManagedTumbleTV(a ADB, box BoxRecord, log logger) error {
	pkg := "tv.vanilla.live"
	if app, ok := catalogAppByID("tumbletv"); ok && app.PackageName != "" {
		pkg = app.PackageName
	}
	abi := box.ABI
	if abi == "" {
		abi = shellFirst(a, "getprop ro.product.cpu.abi")
	}
	expected, err := managedTumbleTVAPKHash(abi)
	if err != nil {
		return fmt.Errorf("getting the managed TumbleTV release for verification: %v", err)
	}
	installed, err := installedPackageAPKHash(a, pkg)
	if err != nil {
		return fmt.Errorf("reading the installed TumbleTV APK for verification: %v", err)
	}
	if installed != expected {
		return errors.New("refusing to send ChanMesh credentials because the installed TumbleTV build does not exactly match the managed release")
	}
	log("  + verified TumbleTV matches the managed release build")
	return nil
}

func configureTumbleTV(a ADB, box BoxRecord, log logger) error {
	if !loadState().ChanMesh.AutoSync {
		return nil
	}
	base, err := playerFacingChanmeshURL(loadState().ChanMesh.URL)
	if err != nil {
		return err
	}
	if err := verifyManagedTumbleTV(a, box, log); err != nil {
		return err
	}
	cred, err := ensureChanmeshCredential(box, log)
	if err != nil {
		return err
	}
	config := map[string]any{"livetv": map[string]any{"xc": map[string]string{"url": base, "username": cred.Username, "password": cred.Password}}}
	raw, err := json.Marshal(config)
	if err != nil {
		return err
	}
	encoded := base64.StdEncoding.EncodeToString(raw)
	log("==> Configuring TumbleTV with ChanMesh device %s", cred.Username)
	out, err := a.sh("am", "start", "-n", "tv.vanilla.live/.MainActivity", "--es", "config_b64", encoded)
	if err != nil || strings.Contains(out, "Error") {
		safe := strings.ReplaceAll(out, encoded, "<redacted>")
		return fmt.Errorf("starting TumbleTV with the managed config failed: %v %s", err, strings.TrimSpace(safe))
	}
	log("  + TumbleTV launched with its managed ChanMesh source")
	return nil
}

func configureInstalledPlayers(a ADB, boxID string, installed map[string]string, log logger) error {
	if _, selected := installed["tumbletv"]; !selected {
		return nil
	}
	pkg := installed["tumbletv"]
	if pkg == "" {
		if app, ok := catalogAppByID("tumbletv"); ok {
			pkg = app.PackageName
		}
	}
	if pkg == "" {
		pkg = "tv.vanilla.live"
	}
	present, err := packageInstalledForUser(a, pkg)
	if err != nil {
		return fmt.Errorf("checking whether TumbleTV is installed: %v", err)
	}
	if !present {
		return nil
	}
	box, found := boxByID(boxID)
	if !found {
		box = BoxRecord{ID: boxID, Address: boxID}
	}
	return configureTumbleTV(a, box, log)
}
