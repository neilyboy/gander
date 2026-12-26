package main

import (
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
)

type suitePackage struct{ repo, pkg, tag, file, sha string }

var suitePackages = map[string]suitePackage{
	"tumbletv":        {"neilyboy/tumbletv", "tv.vanilla.live", "v0.2.4-rc.5", "TumbleTV-v0.2.4-rc.5.apk", "5278bbcc3b68ce654c0ac80e2d980bd9b082c6b24839c11da3b0dec5c7c50f85"},
	"gander-launcher": {"neilyboy/qlauncher", "org.cygnusx1.qlauncher", "v0.2.0-gander.2", "QLauncher-0.2.0-gander.2-universal.apk", "5f93aaf4bba98308d887cb459cfc1b9e6280638666d77625eb95349e95af23b9"},
}

func (p suitePackage) url() string {
	return "https://github.com/" + p.repo + "/releases/download/" + p.tag + "/" + p.file
}
func (p suitePackage) checked() (string, error) {
	path := filepath.Join("/suite", p.file)
	b, err := inspectBuild(path)
	if err != nil || b.Digest != p.sha || b.Package != p.pkg || verifiedSigner(path) == "" {
		return "", errors.New("suite APK identity, signature or checksum mismatch")
	}
	return path, nil
}
func suitePin(a CatalogApp) (suitePackage, bool) {
	p, ok := suitePackages[a.ID]
	return p, ok && os.Getenv("GANDER_SUITE") == "1" && !a.Prerelease && a.DirectURL == "" && a.Repo == p.repo && a.PackageName == p.pkg
}

func initHomeTV(r io.Reader) error {
	var v struct{ LAN, Console, Mesh, VPN string }
	files, e := os.ReadDir(dataDir)
	if e != nil || len(files) != 0 {
		return errors.New("suite initialization requires an empty data directory")
	}
	if json.NewDecoder(io.LimitReader(r, 4096)).Decode(&v) != nil || net.ParseIP(v.LAN).To4() == nil || !net.ParseIP(v.LAN).IsPrivate() {
		return errors.New("invalid suite network")
	}
	seen := map[string]bool{}
	for _, pw := range []string{v.Console, v.Mesh, v.VPN} {
		if len(pw) < 24 || len(pw) > 64 || seen[pw] || strings.HasPrefix(pw, secretPrefix) {
			return errors.New("provide three unique generated passwords")
		}
		seen[pw] = true
	}
	s := defaultState()
	s.ChanMesh = ChanMeshSettings{URL: "http://" + v.LAN + ":9393", Username: "admin", Password: encryptSecret(v.Mesh), SharedDeviceName: "household", AutoSync: true}
	s.VPN = VPNSettings{URL: "http://127.0.0.1:51821", Password: encryptSecret(v.VPN), HomeHosts: v.LAN}
	if !strings.HasPrefix(s.ChanMesh.Password, secretPrefix) || !strings.HasPrefix(s.VPN.Password, secretPrefix) {
		return errors.New("integration encryption failed")
	}
	if err := newAuth(dataDir).setInitialPassword(v.Console); err != nil {
		return errors.New("console initialization failed")
	}
	if err := saveState(s); err != nil {
		return errors.New("settings initialization failed")
	}
	saved := loadState()
	if saved.ChanMesh.Password != v.Mesh || saved.VPN.Password != v.VPN {
		return errors.New("integration readback failed")
	}
	return nil
}
func verifyHomeTV() error {
	guard := newAuth(dataDir)
	if guard.broken || !guard.hasPassword() {
		return errors.New("console not initialized")
	}
	s := loadState()
	c, err := newChanmeshClient(s.ChanMesh)
	if err != nil {
		return err
	}
	if _, err = c.deviceExists("household"); err != nil {
		return errors.New("ChanMesh administrator connection failed")
	}
	w, err := newWGEasy(s.VPN)
	if err != nil {
		return err
	}
	if _, err = w.peers(); err != nil {
		return errors.New("wg-easy sign-in or client list failed")
	}
	_, _, _ = w.do("DELETE", "/api/session", nil)
	for _, p := range suitePackages {
		if _, err = p.checked(); err != nil {
			return err
		}
	}
	_, err = slateDir()
	return err
}
