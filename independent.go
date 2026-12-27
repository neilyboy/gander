package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Query only this room. Shared accounts intentionally block all linked rooms
// while the account is busy. No administrator or provider fallback.
func roomHold(s AppState, b BoxRecord) string {
	s.Boxes = []BoxRecord{b}
	row, ok := roomChecks(s)[chanmeshUsernameForBox(b, s.ChanMesh)]
	if !ok {
		return "Room playback unknown"
	}
	if row.Watching {
		return "Room playback active"
	}
	return ""
}

func freeMiB(out string) int64 {
	lines := strings.Split(strings.TrimSpace(out), "\n")
	fields := strings.Fields(lines[len(lines)-1])
	if len(fields) < 5 || (fields[len(fields)-1] != "/data" && fields[len(fields)-1] != "/data/user/0") {
		return -1
	}
	k, err := strconv.ParseInt(fields[3], 10, 64)
	if err != nil || k < 0 {
		return -1
	}
	return k / 1024
}

var activeMedia = regexp.MustCompile(`(?i)PlaybackState\s*\{\s*state=(?:playing|buffering|connecting|fast_forwarding|rewinding|3\b|4\b|5\b|6\b|8\b)`)

// Some TV apps play sound without maintaining a MediaSession. Never log
// the audio dump: its player records can contain private app metadata.
var playingAudio = regexp.MustCompile(`(?i)\bstate\s*[:=]\s*started\b`)
var audioMonitor = regexp.MustCompile(`(?i)playback\s*activity\s*monitor|players dump time`)

func audioHold(dump string, err error) string {
	if err != nil || !audioMonitor.MatchString(dump) || strings.Contains(dump, "Permission Denial") {
		return "Audio status unknown"
	}
	if playingAudio.MatchString(dump) {
		return "Audio playing on this TV"
	}
	return ""
}

func localHold(a ADB, pkg string) string {
	fg := foregroundPackage(a)
	if fg == pkg {
		return "TumbleTV is open; return to Home"
	}
	if fg == "" {
		power, err := a.sh("dumpsys", "power")
		if err != nil || !strings.Contains(power, "mWakefulness=Asleep") {
			return "Foreground unknown"
		}
	}
	media, err := a.sh("dumpsys", "media_session")
	if err != nil || !strings.Contains(strings.ToLower(media), "media session") {
		return "Media status unknown"
	}
	if activeMedia.MatchString(media) {
		return "Media playing on this TV"
	}
	return audioHold(a.sh("dumpsys", "audio"))
}

func apkOnTV(a ADB, pkg string) (string, string) {
	paths, err := a.sh("pm", "path", pkg)
	if err != nil || strings.Contains(paths, "\n") {
		return "", ""
	}
	path := selectPackageAPKPath(paths)
	if !strings.HasPrefix(path, "/") || !strings.HasSuffix(path, "/base.apk") {
		return "", ""
	}
	sum, err := a.sh("sha256sum", path)
	fields := strings.Fields(sum)
	if err != nil || len(fields) < 1 || !digestPattern.MatchString(fields[0]) {
		return "", ""
	}
	return path, fields[0]
}

func archivePlayer(a ADB, path, hash string) bool {
	dir := filepath.Join(dataDir, "player-backups")
	if os.MkdirAll(dir, 0700) != nil {
		return false
	}
	dst := filepath.Join(dir, hash+".apk")
	if fileSHA256(dst) == hash {
		return true
	}
	tmp, err := os.CreateTemp(dir, "incoming-")
	if err != nil {
		return false
	}
	defer os.Remove(tmp.Name())
	_, err = a.streamStdout(75*time.Second, tmp, "exec-out", "cat", path)
	if tmp.Close() != nil || err != nil || fileSHA256(tmp.Name()) != hash {
		return false
	}
	return os.Rename(tmp.Name(), dst) == nil
}

func independentUpdate(box BoxRecord, b stagedBuild, jobID string) (string, string) {
	return playerUpdate(box, b, jobID, false)
}

func sharedPlayerLogin(s AppState, box BoxRecord) bool {
	user := chanmeshUsernameForBox(box, s.ChanMesh)
	if user == "" || box.Serial == "" {
		return false
	}
	for _, other := range s.Boxes {
		if other.Serial != "" && other.Serial != box.Serial && chanmeshUsernameForBox(other, s.ChanMesh) == user {
			return true
		}
	}
	return false
}

func sleepingWithoutPlayer(power, processes string) bool {
	if !strings.Contains(power, "mWakefulness=Asleep") && !strings.Contains(power, "mWakefulness=Dreaming") {
		return false
	}
	if strings.Contains(processes, "tv.vanilla.live") || strings.Contains(processes, "Permission Denial") {
		return false
	}
	for _, line := range strings.Split(processes, "\n") {
		f := strings.Fields(line)
		if len(f) > 1 && f[len(f)-1] == "system_server" {
			return true
		}
	}
	return false
}

// A shared account cannot identify the watching room. Only for a verified
// pilot, require sleep, complete local evidence and an absent player process.
func playerHold(a ADB, box BoxRecord, pilot bool) string {
	s := loadState()
	msg := roomHold(s, box)
	if !pilot || msg != "Room playback active" || !sharedPlayerLogin(s, box) {
		return msg
	}
	power, e := a.sh("dumpsys", "power")
	ps, err := a.sh("ps", "-A")
	if e != nil || err != nil || !sleepingWithoutPlayer(power, ps) || adbDeviceSerial(a) != box.Serial {
		return "Shared playback active; local idle not confirmed"
	}
	return localHold(a, "tv.vanilla.live")
}

func playerUpdate(box BoxRecord, b stagedBuild, jobID string, pilot bool) (string, string) {
	// Background jobs never wait for interactive pairing or rewrite a TV's
	// saved address. Work only against the selected, previously paired target.
	a := ADB{path: findADB(), target: normalizeTarget(box.Address)}
	if a.target == "" {
		a.target = normalizeTarget(box.ID)
	}
	if a.path == "" || a.target == "" {
		return "waiting", "Check saved address and platform tools"
	}
	if state, _ := a.run(4*time.Second, "get-state"); strings.TrimSpace(state) != "device" {
		_, _ = ADB{path: a.path}.run(7*time.Second, "connect", a.target)
	}
	if state, _ := a.run(4*time.Second, "get-state"); strings.TrimSpace(state) != "device" {
		return "waiting", "Offline or pairing required"
	}
	if serial := adbDeviceSerial(a); serial == "" {
		return "waiting", "TV identity unavailable"
	} else if serial != box.Serial {
		return "failed", "TV identity changed"
	}
	version := installedVersionCode(a, b.Package)
	if version <= 0 {
		return "waiting", "Cannot verify existing TumbleTV installation"
	}
	if version > b.Version {
		return "done", "Newer version already installed"
	}
	path, hash := apkOnTV(a, b.Package)
	if hash == "" {
		return "waiting", "Unable to verify installed APK"
	}
	if version == b.Version {
		if hash != b.Digest {
			return "failed", "Installed build differs at same version"
		}
		return "done", "Already current · checksum verified"
	}
	if msg := playerHold(a, box, pilot); msg != "" {
		return "waiting", msg
	}
	if msg := localHold(a, b.Package); msg != "" {
		return "waiting", msg
	}
	space, _ := a.sh("df", "-k", "/data")
	free := freeMiB(space)
	if free < 0 {
		return "waiting", "Storage unknown"
	}
	if free < 350 {
		fg := foregroundPackage(a)
		if fg != "" && fg == resolvedHomePackage(a) && claimTrim(jobID, box.Serial) {
			_, _ = a.sh("pm", "trim-caches", "380M")
			space, _ = a.sh("df", "-k", "/data")
			free = freeMiB(space)
			if free < 0 {
				return "waiting", "Storage unknown"
			}
		}
	}
	if free < 350 {
		return "waiting", fmt.Sprintf("Low storage · %d MiB free · need 350 MiB", free)
	}
	if !archivePlayer(a, path, hash) {
		return "waiting", "Previous APK backup not verified"
	}
	current, ok := boxByID(box.ID)
	if !ok || current.Serial != box.Serial || current.ChanMeshUser != box.ChanMeshUser || adbDeviceSerial(a) != box.Serial {
		return "failed", "Review changed mapping"
	}
	if installedVersionCode(a, b.Package) != version || fileSHA256(b.path) != b.Digest {
		return "failed", "Build changed during checks"
	}
	if msg := localHold(a, b.Package); msg != "" {
		return "waiting", msg
	}
	if msg := playerHold(a, current, pilot); msg != "" {
		return "waiting", msg
	}
	result, err := a.run(3*time.Minute, "install", "-r", b.path)
	if strings.Contains(result, "INSUFFICIENT_STORAGE") {
		return "waiting", "Android requires additional storage"
	}
	if err != nil || !strings.Contains(result, "Success") {
		return "failed", "Android declined update or connection lost; review TV"
	}
	_, installed := apkOnTV(a, b.Package)
	if installed != b.Digest || installedVersionCode(a, b.Package) != b.Version {
		return "failed", "Check installed version and checksum"
	}
	return "done", "Updated in place · checksum verified"
}

// A TV may be offline for its first several attempts. Record this once
// before requesting Android's cache-only reclamation, even across restarts.
func claimTrim(jobID, serial string) bool {
	return editLedger(func(p *planState) error {
		for i := range p.Jobs {
			j := &p.Jobs[i]
			if !j.Independent || j.ID != jobID || j.Status != "running" {
				continue
			}
			for k := range j.Targets {
				t := &j.Targets[k]
				if t.Serial == serial && serial != "" && t.State == "running" && !t.TrimAttempted {
					t.TrimAttempted = true
					return nil
				}
			}
		}
		return errNothingDue
	}) == nil
}
