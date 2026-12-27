package main

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/shogo82148/androidbinary/apk"
)

type ghAsset struct {
	Digest string `json:"digest"`
	Name   string `json:"name"`
	URL    string `json:"browser_download_url"`
}

type ghRelease struct {
	Published  time.Time `json:"published_at"`
	Draft      bool      `json:"draft"`
	Tag        string    `json:"tag_name"`
	Prerelease bool      `json:"prerelease"`
	Assets     []ghAsset `json:"assets"`
}

type CatalogStatus struct {
	CatalogApp
	Version string `json:"version,omitempty"`
	Asset   string `json:"asset,omitempty"`
	URL     string `json:"url,omitempty"`
	Error   string `json:"error,omitempty"`
}

var releaseCache = struct {
	sync.Mutex
	items map[string]ghRelease
	at    map[string]time.Time
}{items: map[string]ghRelease{}, at: map[string]time.Time{}}

var downloadFileMu sync.Mutex

func gamingReady(sdk string, abi string, free int64) bool {
	level, err := strconv.Atoi(strings.TrimSpace(sdk))
	return err == nil && level >= 28 && (abi == "arm64-v8a" || abi == "armeabi-v7a") && free >= 1536
}
func catalogAppByID(id string) (CatalogApp, bool) {
	for _, app := range loadState().Catalog {
		if app.ID == id {
			return app, true
		}
	}
	return CatalogApp{}, false
}

func githubJSON(url string, v any) error {
	req, _ := http.NewRequest("GET", url, nil)
	req.Header.Set("User-Agent", "gander")
	req.Header.Set("Accept", "application/vnd.github+json")
	if tok := os.Getenv("GITHUB_TOKEN"); tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	resp, err := httpc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		msg := fmt.Sprintf("GitHub returned %s", resp.Status)
		if resp.StatusCode == 404 {
			msg += " (repository may be private or missing; set GITHUB_TOKEN for private release sources)"
		} else if resp.StatusCode == 403 {
			msg += " (rate limit or access denied; set GITHUB_TOKEN)"
		}
		return errors.New(msg)
	}
	return json.NewDecoder(resp.Body).Decode(v)
}

func stableRelease(r ghRelease, err error) (ghRelease, error) {
	if err != nil {
		return ghRelease{}, err
	}
	if r.Draft || r.Prerelease || r.Tag == "" || len(r.Assets) == 0 || candidateTag.MatchString(r.Tag) {
		return ghRelease{}, errors.New("no published stable release with assets; use the candidate pilot for prereleases")
	}
	return r, nil
}

func newestCandidate(best ghRelease, page []ghRelease) ghRelease {
	for _, c := range page {
		if c.Prerelease && !c.Draft && c.Published.After(best.Published) {
			best = c
		}
	}
	return best
}

func latestGitHubRelease(repo string, prerelease bool) (ghRelease, error) {
	if repo == "" {
		return ghRelease{}, errors.New("no GitHub repository configured")
	}
	cacheKey := repo
	if prerelease {
		cacheKey += "\x00prerelease"
	}
	releaseCache.Lock()
	if r, ok := releaseCache.items[cacheKey]; ok && time.Since(releaseCache.at[cacheKey]) < 10*time.Minute {
		releaseCache.Unlock()
		return r, nil
	}
	releaseCache.Unlock()

	var r ghRelease
	if prerelease {
		for page := 1; ; page++ {
			var all []ghRelease
			url := fmt.Sprintf("https://api.github.com/repos/%s/releases?per_page=100&page=%d", repo, page)
			if err := githubJSON(url, &all); err != nil {
				return r, err
			}
			r = newestCandidate(r, all)
			if len(all) < 100 {
				break
			}
		}
		if r.Published.IsZero() {
			return r, errors.New("no GitHub prereleases")
		}
	} else {
		err := githubJSON("https://api.github.com/repos/"+repo+"/releases/latest", &r)
		if _, err = stableRelease(r, err); err != nil {
			return ghRelease{}, err
		}
	}
	releaseCache.Lock()
	releaseCache.items[cacheKey], releaseCache.at[cacheKey] = r, time.Now()
	releaseCache.Unlock()
	return r, nil
}

func latestReleaseForApp(app CatalogApp) (ghRelease, error) {
	if pin, ok := suitePin(app); ok {
		return ghRelease{Tag: pin.tag, Prerelease: true, Assets: []ghAsset{{Name: pin.file, URL: pin.url(), Digest: "sha256:" + pin.sha}}}, nil
	}
	return publishedReleaseForApp(app)
}

func publishedReleaseForApp(app CatalogApp) (ghRelease, error) {
	if app.DirectURL != "" {
		return ghRelease{Tag: "direct", Assets: []ghAsset{{Name: filepath.Base(strings.Split(app.DirectURL, "?")[0]), URL: app.DirectURL}}}, nil
	}
	return latestGitHubRelease(app.Repo, app.Prerelease)
}

func chooseAPKAsset(assets []ghAsset, abi, preferred string) *ghAsset {
	var apks []ghAsset
	for _, a := range assets {
		if strings.HasSuffix(strings.ToLower(a.Name), ".apk") {
			apks = append(apks, a)
		}
	}
	if len(apks) == 0 {
		for _, a := range assets {
			if strings.HasSuffix(strings.ToLower(a.Name), ".zip") {
				return &a
			}
		}
		return nil
	}
	preferred = strings.ToLower(strings.TrimSpace(preferred))
	if preferred != "" {
		var matched []ghAsset
		for _, a := range apks {
			if strings.Contains(strings.ToLower(a.Name), preferred) {
				matched = append(matched, a)
			}
		}
		if len(matched) > 0 {
			apks = matched
		}
	}
	abi = strings.ToLower(abi)
	for _, a := range apks {
		if abi != "" && strings.Contains(strings.ToLower(a.Name), abi) {
			return &a
		}
	}
	for _, a := range apks {
		if strings.Contains(strings.ToLower(a.Name), "universal") {
			return &a
		}
	}
	for _, a := range apks {
		n := strings.ToLower(a.Name)
		if !strings.Contains(n, "arm64") && !strings.Contains(n, "armeabi") && !strings.Contains(n, "x86_64") && !strings.Contains(n, "x86") {
			return &a
		}
	}
	if strings.HasPrefix(abi, "arm64") {
		for _, a := range apks {
			if strings.Contains(strings.ToLower(a.Name), "arm64") {
				return &a
			}
		}
	}
	sort.SliceStable(apks, func(i, j int) bool { return apks[i].Name < apks[j].Name })
	return &apks[0]
}

func catalogStatuses() []CatalogStatus {
	apps := loadState().Catalog
	out := make([]CatalogStatus, 0, len(apps))
	for _, app := range apps {
		st := CatalogStatus{CatalogApp: app}
		if app.Enabled {
			r, err := latestReleaseForApp(app)
			if err != nil {
				st.Error = err.Error()
			} else if asset := chooseAPKAsset(r.Assets, "arm64-v8a", app.AssetMatch); asset == nil {
				st.Error = "release has no APK asset"
			} else {
				st.Version, st.Asset, st.URL = r.Tag, asset.Name, asset.URL
			}
		}
		out = append(out, st)
	}
	return out
}

func downloadFile(url, dir string) (string, error) {
	if os.Getenv("GANDER_SUITE") == "1" {
		for _, p := range suitePackages {
			if p.url() == url {
				return p.checked()
			}
		}
	}
	downloadFileMu.Lock()
	defer downloadFileMu.Unlock()

	req, _ := http.NewRequest("GET", url, nil)
	req.Header.Set("User-Agent", "gander")
	client := &http.Client{Timeout: 10 * time.Minute}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("download failed: %s", resp.Status)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	name := filepath.Base(strings.Split(url, "?")[0])
	if name == "." || name == "/" || name == "" {
		name = "app.apk"
	}
	path := filepath.Join(dir, name)
	f, err := os.CreateTemp(dir, ".download-*")
	if err != nil {
		return "", err
	}
	tmp := f.Name()
	_, copyErr := io.Copy(f, io.LimitReader(resp.Body, 512<<20))
	closeErr := f.Close()
	if copyErr != nil || closeErr != nil {
		_ = os.Remove(tmp)
		return "", fmt.Errorf("download incomplete: %v %v", copyErr, closeErr)
	}
	if err := os.Chmod(tmp, 0o600); err != nil {
		_ = os.Remove(tmp)
		return "", err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return "", err
	}
	return path, nil
}

func extractAPKFromZip(path string) (string, error) {
	zr, err := zip.OpenReader(path)
	if err != nil {
		return "", err
	}
	defer zr.Close()
	for _, f := range zr.File {
		if !strings.HasSuffix(strings.ToLower(f.Name), ".apk") {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return "", err
		}
		outPath := filepath.Join(filepath.Dir(path), filepath.Base(f.Name))
		out, err := os.OpenFile(outPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
		if err == nil {
			_, err = io.Copy(out, rc)
		}
		rc.Close()
		if out != nil {
			_ = out.Close()
		}
		if err != nil {
			return "", err
		}
		return outPath, nil
	}
	return "", errors.New("zip contains no APK")
}

func fileSHA256(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return ""
	}
	return fmt.Sprintf("%x", h.Sum(nil))
}

func apkPackageName(path string) string {
	p, err := apk.OpenFile(path)
	if err != nil {
		return ""
	}
	defer p.Close()
	return p.PackageName()
}

func apkVersionCode(path string) int64 {
	p, err := apk.OpenFile(path)
	if err != nil {
		return 0
	}
	defer p.Close()
	v, err := p.Manifest().VersionCode.Int32()
	if err != nil {
		return 0
	}
	return int64(v)
}

func parseInstalledVersionCode(dump string) int64 {
	idx := strings.Index(dump, "versionCode=")
	if idx < 0 {
		return 0
	}
	start := idx + len("versionCode=")
	end := start
	for end < len(dump) && dump[end] >= '0' && dump[end] <= '9' {
		end++
	}
	v, _ := strconv.ParseInt(dump[start:end], 10, 64)
	return v
}

func installedVersionCode(a ADB, pkg string) int64 {
	out, _ := a.sh("dumpsys", "package", pkg)
	return parseInstalledVersionCode(out)
}

func packageListHas(out, pkg string) bool {
	for _, line := range strings.Split(out, "\n") {
		if strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "package:")) == pkg {
			return true
		}
	}
	return false
}

func packageInstalledForUser(a ADB, pkg string) (bool, error) {
	out, err := a.sh("pm", "list", "packages", "--user", "0", pkg)
	if err != nil {
		return false, err
	}
	return packageListHas(out, pkg), nil
}

func grantTVFilePickerAccess(a ADB, pkg, expectedHash string, log logger) {
	if pkg != "com.mcanalagoz.tvpicker" {
		return
	}
	installedHash, err := installedPackageAPKHash(a, pkg)
	if err != nil || expectedHash == "" || installedHash != expectedHash {
		log("  ! not granting TV File Picker all-files access because the installed build could not be verified against the catalog artifact")
		return
	}
	if out, err := a.sh("appops", "set", pkg, "MANAGE_EXTERNAL_STORAGE", "allow"); err == nil {
		log("  + TV File Picker all-files access granted")
	} else if strings.TrimSpace(out) != "" {
		log("  ! TV File Picker all-files grant may need manual confirmation: %s", strings.TrimSpace(out))
	}
}

func learnPackageName(appID, pkg string) {
	if pkg == "" {
		return
	}
	_ = mutateState(func(s *AppState) error {
		for i := range s.Catalog {
			if s.Catalog[i].ID == appID && s.Catalog[i].PackageName == "" {
				s.Catalog[i].PackageName = pkg
			}
		}
		return nil
	})
}

func installCatalogApps(a ADB, ids []string, dryRun bool, forceBuild bool, log logger) (map[string]string, error) {
	installed := map[string]string{}
	if len(ids) == 0 {
		return installed, nil
	}
	seen := map[string]bool{}
	expanded := make([]string, 0, len(ids))
	var addWithDeps func(string) error
	addWithDeps = func(id string) error {
		if seen[id] {
			return nil
		}
		seen[id] = true
		app, ok := catalogAppByID(id)
		if !ok {
			return fmt.Errorf("unknown catalog app %q", id)
		}
		for _, dep := range app.DependsOn {
			if err := addWithDeps(dep); err != nil {
				return err
			}
		}
		expanded = append(expanded, id)
		return nil
	}
	for _, id := range ids {
		if err := addWithDeps(id); err != nil {
			return installed, err
		}
	}
	abi, _ := a.sh("getprop", "ro.product.cpu.abi")
	failures := []string{}
	for _, id := range expanded {
		app, ok := catalogAppByID(id)
		if !ok {
			return installed, fmt.Errorf("unknown catalog app %q", id)
		}
		if !app.Enabled {
			log("  skipping disabled catalog entry %s", app.Name)
			continue
		}
		if id == "cannoli" && !dryRun {
			sdk, _ := a.sh("getprop", "ro.build.version.sdk")
			df, _ := a.sh("df", "-k", "/data")
			if !gamingReady(sdk, abi, freeMiB(df)) || app.Repo != "CannoliHQ/cannoli" || app.DirectURL != "" || app.Prerelease {
				return installed, errors.New("Cannoli requires Android 9+, ARM, 1.5 GiB free and the official stable catalog source")
			}
		}
		rel, err := latestReleaseForApp(app)
		if err != nil {
			failures = append(failures, fmt.Sprintf("%s: %v", app.Name, err))
			log("  ! skipping %s: %v", app.Name, err)
			continue
		}
		asset := chooseAPKAsset(rel.Assets, abi, app.AssetMatch)
		if asset == nil {
			failures = append(failures, fmt.Sprintf("%s: release %s has no APK", app.Name, rel.Tag))
			log("  ! skipping %s: release %s has no APK", app.Name, rel.Tag)
			continue
		}
		if dryRun {
			log("  [dry run] install %s %s (%s)", app.Name, rel.Tag, asset.Name)
			continue
		}
		log("  %s %s: downloading %s", app.Name, rel.Tag, asset.Name)
		path, err := downloadFile(asset.URL, filepath.Join(dataDir, "downloads", app.ID+"-"+rel.Tag))
		if err != nil {
			failures = append(failures, fmt.Sprintf("%s download: %v", app.Name, err))
			log("  ! skipping %s: download failed: %v", app.Name, err)
			continue
		}
		if strings.HasSuffix(strings.ToLower(path), ".zip") {
			path, err = extractAPKFromZip(path)
			if err != nil {
				failures = append(failures, fmt.Sprintf("%s APK extraction: %v", app.Name, err))
				log("  ! skipping %s: APK extraction failed: %v", app.Name, err)
				continue
			}
		}
		pkg := app.PackageName
		detected := apkPackageName(path)
		if app.HomeTile && (detected == "" || detected != pkg) {
			return installed, errors.New("Home tile APK does not match the approved package")
		}
		newHash := fileSHA256(path)
		if id == "cannoli" && (detected != "dev.cannoli.scorza" || rel.Prerelease || !strings.HasPrefix(asset.URL, "https://github.com/CannoliHQ/cannoli/releases/download/") || len(newHash) != 64 || asset.Digest != "sha256:"+newHash) {
			return installed, errors.New("Cannoli release identity or digest not verified")
		}
		if id == "tiviate" && !verifiedTiviate(app, rel, *asset, detected, newHash) {
			failures = append(failures, "Tiviate: official stable APK verification failed")
			log("  ! skipped Tiviate: check release, package ID and SHA-256")
			continue
		}
		if detected != "" {
			pkg = detected
			learnPackageName(app.ID, detected)
		}
		if pkg != "" {
			newVersion := apkVersionCode(path)
			installedVersion := installedVersionCode(a, pkg)
			if newVersion > 0 && installedVersion >= newVersion {
				present, presentErr := packageInstalledForUser(a, pkg)
				if presentErr == nil && present {
					if installedVersion > newVersion {
						log("  + %s is already newer than the catalog build (versionCode %d)", app.Name, installedVersion)
						grantTVFilePickerAccess(a, pkg, newHash, log)
						installed[id] = pkg
						continue
					}
					if !app.ReplaceMismatch && !forceBuild {
						log("  + %s is already current (versionCode %d)", app.Name, installedVersion)
						grantTVFilePickerAccess(a, pkg, newHash, log)
						installed[id] = pkg
						continue
					}
					installedHash, hashErr := installedPackageAPKHash(a, pkg)
					if hashErr == nil && newHash != "" && installedHash == newHash {
						log("  + %s is already current (versionCode %d)", app.Name, installedVersion)
						grantTVFilePickerAccess(a, pkg, newHash, log)
						installed[id] = pkg
						continue
					}
					if hashErr == nil && newHash != "" {
						log("  replacing same-version %s because the installed APK does not match the catalog build", app.Name)
					}
				}
				if presentErr == nil && !present {
					out, restoreErr := a.sh("cmd", "package", "install-existing", "--user", "0", pkg)
					lower := strings.ToLower(out)
					if restoreErr == nil && !strings.Contains(lower, "error") && !strings.Contains(lower, "failure") {
						log("  + restored %s for the TV user (versionCode %d)", app.Name, installedVersion)
						grantTVFilePickerAccess(a, pkg, newHash, log)
						installed[id] = pkg
						continue
					}
				}
			}
		}
		out, err := a.run(8*time.Minute, "install", "-r", "-g", path)
		if err != nil || !strings.Contains(out, "Success") {
			msg := strings.TrimSpace(out)
			if strings.Contains(msg, "INSTALL_FAILED_UPDATE_INCOMPATIBLE") {
				msg += " (signature conflict; Gander does not delete existing app data automatically)"
			}
			failures = append(failures, fmt.Sprintf("installing %s failed: %v %s", app.Name, err, msg))
			log("  ! installing %s failed: %v %s", app.Name, err, msg)
			continue
		}
		installed[id] = pkg
		grantTVFilePickerAccess(a, pkg, newHash, log)
		log("  + %s installed", app.Name)
	}
	if len(failures) > 0 {
		return installed, errors.New(strings.Join(failures, "; "))
	}
	return installed, nil
}
