package main

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"
)

type stagedBuild struct {
	Token, Package, Digest string
	Version                int64
	path                   string
}
type rollout struct {
	Revision               int64
	Modified               time.Time
	digest                 string
	Boxes, Apps            []string
	Mode, Token, App, Name string
	StopOnError            bool
}

var staging = struct {
	sync.Mutex
	builds map[string]stagedBuild
}{builds: map[string]stagedBuild{}}
var rolloutLock sync.Mutex
var errOffline = errors.New("cannot connect; check power and pairing")
var uploadSlots = make(chan struct{}, 4)
var validAndroidID = regexp.MustCompile("^[a-zA-Z][a-zA-Z0-9_]*([.][a-zA-Z][a-zA-Z0-9_]*)+$")

func inspectBuild(path string) (b stagedBuild, err error) {
	defer func() {
		if recover() != nil {
			err = errors.New("could not read APK manifest")
		}
	}()
	z, e := zip.OpenReader(path)
	if e != nil {
		return b, errors.New("not an APK archive")
	}
	defer z.Close()
	manifests := 0
	for _, entry := range z.File {
		if entry.Name == "AndroidManifest.xml" {
			if entry.UncompressedSize64 > 8<<20 {
				return b, errors.New("manifest too large")
			}
			manifests++
		}
	}
	if manifests != 1 {
		return b, errors.New("choose one standalone Android APK")
	}
	b = stagedBuild{Token: randHex(24), Package: apkPackageName(path), Version: apkVersionCode(path), Digest: fileSHA256(path), path: path}
	if !validAndroidID.MatchString(b.Package) || b.Version <= 0 || b.Digest == "" {
		return b, errors.New("APK needs a readable package and version code")
	}
	return b, nil
}

func takeBuild(token string) (stagedBuild, bool) {
	staging.Lock()
	defer staging.Unlock()
	b, ok := staging.builds[token]
	if ok {
		delete(staging.builds, token)
		<-uploadSlots
	}
	return b, ok
}
func discardBuild(token string) {
	if b, ok := takeBuild(token); ok {
		os.Remove(b.path)
	}
}
func stageBuild(w http.ResponseWriter, r *http.Request) (stagedBuild, error) {
	var zero stagedBuild
	select {
	case uploadSlots <- struct{}{}:
	default:
		return zero, errors.New("upload area busy; finish an existing review first")
	}
	keep := false
	defer func() {
		if !keep {
			<-uploadSlots
		}
	}()
	r.Body = http.MaxBytesReader(w, r.Body, 257<<20)
	if err := r.ParseMultipartForm(4 << 20); err != nil {
		return zero, errors.New("invalid upload or file exceeds 256 MiB")
	}
	defer r.MultipartForm.RemoveAll()
	src, h, err := r.FormFile("file")
	if err != nil {
		return zero, err
	}
	defer src.Close()
	if !strings.HasSuffix(strings.ToLower(h.Filename), ".apk") || h.Size > 256<<20 {
		return zero, errors.New("choose one .apk up to 256 MiB")
	}
	f, err := os.CreateTemp("", "gander-review-*.apk")
	if err != nil {
		return zero, err
	}
	defer func() {
		if !keep {
			os.Remove(f.Name())
		}
	}()
	_, err = io.Copy(f, src)
	closeErr := f.Close()
	if err != nil || closeErr != nil {
		return zero, errors.New("unable to stage upload")
	}
	b, err := inspectBuild(f.Name())
	if err != nil {
		return zero, err
	}
	staging.Lock()
	staging.builds[b.Token] = b
	staging.Unlock()
	keep = true
	time.AfterFunc(15*time.Minute, func() { discardBuild(b.Token) })
	return b, nil
}
func registerRollouts(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/rollout/stage", func(w http.ResponseWriter, r *http.Request) {
		b, err := stageBuild(w, r)
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, b)
	})
	mux.HandleFunc("POST /api/rollout/discard", func(w http.ResponseWriter, r *http.Request) {
		var req rollout
		if err := decodeBody(r, &req); err != nil {
			writeErr(w, err)
			return
		}
		discardBuild(req.Token)
		writeJSON(w, true)
	})
	mux.HandleFunc("POST /api/rollout", func(w http.ResponseWriter, r *http.Request) {
		var req rollout
		if err := decodeBody(r, &req); err != nil {
			writeErr(w, err)
			return
		}
		launchRollout(w, req)
	})
	mux.HandleFunc("POST /api/apk/install", func(w http.ResponseWriter, r *http.Request) {
		b, err := stageBuild(w, r)
		if err != nil {
			writeErr(w, err)
			return
		}
		defer discardBuild(b.Token)
		launchRollout(w, rollout{Revision: loadState().UpdatedAt, Mode: "apk", Boxes: []string{r.FormValue("box")}, Token: b.Token})
	})
}
func (req rollout) validate(s AppState) ([]BoxRecord, error) {
	if req.Revision != s.UpdatedAt {
		return nil, errors.New("fleet changed; reload and review the targets again")
	}
	if len(req.Boxes) == 0 || len(req.Boxes) > len(s.Boxes) {
		return nil, errors.New("select saved boxes")
	}
	known := map[string]BoxRecord{}
	for _, b := range s.Boxes {
		known[b.ID] = b
	}
	var targets []BoxRecord
	serials := map[string]bool{}
	for _, id := range req.Boxes {
		b, ok := known[id]
		if !ok || id == "" || serials[b.Serial] {
			return nil, errors.New("unknown or duplicate box; refresh your selection")
		}
		if b.Serial == "" {
			return nil, errors.New("reconnect this box to save its serial before deployment")
		}
		serials[b.Serial] = true
		delete(known, id)
		targets = append(targets, b)
	}
	switch req.Mode {
	case "player":
		if !s.ChanMesh.AutoSync {
			return nil, errors.New("enable ChanMesh sync in Integrations first")
		}
		for _, b := range targets {
			user := chanmeshUsernameForBox(b, s.ChanMesh)
			if user == "" || user == "admin" || s.DeviceCredentials[user].Password == "" {
				return nil, errors.New("each target needs an existing managed login; check Integrations")
			}
		}
	case "apk":
		if req.Token == "" {
			return nil, errors.New("upload a build first")
		}
	case "config":
		found := false
		for _, item := range listConfigArtifacts() {
			if item.App == req.App && item.Name == req.Name && item.Modified.Equal(req.Modified) {
				found = true
			}
		}
		if !found {
			return nil, errors.New("select a saved configuration")
		}
	case "apps", "audit":
		if len(req.Apps) == 0 || len(req.Apps) > len(s.Catalog) {
			return nil, errors.New("choose catalog apps")
		}
		for _, id := range req.Apps {
			found := false
			for _, a := range s.Catalog {
				if a.ID == id && a.Enabled {
					found = true
				}
			}
			if !found {
				return nil, errors.New("unknown or disabled catalog entry")
			}
		}
	default:
		return nil, errors.New("unknown rollout type")
	}
	return targets, nil
}
func launchRollout(w http.ResponseWriter, req rollout) {
	if !rolloutLock.TryLock() {
		writeErr(w, errors.New("another rollout is running"))
		return
	}
	targets, err := req.validate(loadState())
	if err != nil {
		rolloutLock.Unlock()
		writeErr(w, err)
		return
	}
	var build stagedBuild
	if req.Mode == "config" {
		path, e := artifactPath(req.App, req.Name)
		req.digest = fileSHA256(path)
		if e != nil || req.digest == "" {
			rolloutLock.Unlock()
			writeErr(w, errors.New("cannot read backup"))
			return
		}
	}
	if req.Mode == "apk" {
		var ok bool
		build, ok = takeBuild(req.Token)
		if !ok {
			rolloutLock.Unlock()
			writeErr(w, errors.New("upload expired or already used; select the APK again"))
			return
		}
	}
	op := startOperation("fleet-"+req.Mode, func(log logger) error {
		defer rolloutLock.Unlock()
		if build.path != "" {
			defer os.Remove(build.path)
			if fileSHA256(build.path) != build.Digest {
				return errors.New("staged file changed")
			}
			log("%s · version %d · SHA-256 %s", build.Package, build.Version, build.Digest)
		}
		return runTargets(targets, req.StopOnError, log, func(b BoxRecord) error { return applyRollout(req, b, build, log) })
	})
	opJSON(w, op)
}
func runTargets(targets []BoxRecord, stop bool, log logger, apply func(BoxRecord) error) error {
	failed, skipped := 0, 0
	for i, b := range targets {
		if failed > 0 && stop {
			log("SKIPPED · %s", b.ID)
			skipped++
			continue
		}
		log("[%d/%d] %s · %s", i+1, len(targets), b.Name, b.ID)
		if err := apply(b); err != nil {
			failed++
			log("FAILED · %s · %s", b.ID, err)
		} else {
			log("DONE · %s", b.ID)
		}
	}
	done := len(targets) - failed - skipped
	summary := fmt.Sprintf("%d complete, %d failed, %d skipped", done, failed, skipped)
	log("%s", summary)
	if failed == 0 {
		return nil
	}
	if done == 0 {
		return errors.New(summary)
	}
	return warningErr(summary)
}
func applyRollout(req rollout, b BoxRecord, build stagedBuild, log logger) error {
	current, ok := boxByID(b.ID)
	if !ok || current.Serial != b.Serial || current.ChanMeshUser != b.ChanMeshUser {
		return errors.New("saved box changed; review again")
	}
	a, err := connect(b.ID, func(string) {})
	if err != nil {
		return errOffline
	}
	if adbDeviceSerial(a) != b.Serial {
		return errors.New("device identity check failed")
	}
	switch req.Mode {
	case "player":
		app, ok := catalogAppByID("tumbletv")
		if !ok || !app.Enabled || app.PackageName != "tv.vanilla.live" || app.ConfigActivity != "tv.vanilla.live/.MainActivity" {
			return errors.New("check the managed Tumble TV catalog entry")
		}
		return syncManagedPlayer(a, b, app, app.PackageName, log, true)
	case "apps":
		_, err = installCatalogApps(a, req.Apps, false, false, log)
		return err
	case "audit":
		for _, id := range req.Apps {
			app, ok := catalogAppByID(id)
			if !ok || !validAndroidID.MatchString(app.PackageName) {
				log("%s · package unknown", id)
				continue
			}
			present, err := packageInstalledForUser(a, app.PackageName)
			if err != nil {
				return errors.New("could not read installed packages")
			}
			if present {
				log("%s · installed · version %d", id, installedVersionCode(a, app.PackageName))
			} else {
				log("%s · missing", id)
			}
		}
		return nil
	case "config":
		path, err := artifactPath(req.App, req.Name)
		if err != nil {
			return err
		}
		if fileSHA256(path) != req.digest {
			return errors.New("configuration changed; review again")
		}
		return pushConnectedConfig(a, req.App, path, log)
	case "apk":
		if installedVersionCode(a, build.Package) > build.Version {
			return errors.New("newer version installed; refusing downgrade")
		}
		out, err := a.run(10*time.Minute, "install", "-r", build.path)
		if err != nil || !strings.Contains(out, "Success") {
			return errors.New("Android rejected installation; check signature, storage and compatibility")
		}
		if installedVersionCode(a, build.Package) != build.Version {
			return errors.New("install returned success but version was not confirmed")
		}
		return nil
	}
	return errors.New("invalid request")
}
