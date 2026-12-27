package main

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"
)

type storageReview struct {
	Hold     string   `json:"hold,omitempty"`
	Free     int64    `json:"free"`
	Apps     []string `json:"apps"`
	Writable []string `json:"writable"`
	Disabled []string `json:"disabled"`
	Stamp    string   `json:"stamp"`
}
type storageChoice struct {
	Address string   `json:"address"`
	Stamp   string   `json:"stamp"`
	Apps    []string `json:"apps"`
}

// Include disabled packages. Never return paths, raw inventory or device identifiers.
func storageSnapshot(raw string, disabled, keep map[string]bool, homes []string, b BoxRecord) (*storageReview, error) {
	installed := map[string]bool{}
	paths := map[string]string{}
	for _, line := range strings.Split(strings.TrimSpace(raw), "\n") {
		line = strings.TrimSpace(line)
		i := strings.LastIndexByte(line, '=')
		if i < 10 || !strings.HasPrefix(line, "package:/") || i == len(line)-1 {
			return nil, errors.New("incomplete storage inventory")
		}
		id := line[i+1:]
		installed[id] = true
		paths[id] = line[8:i]
	}
	var ids []string
	for pkg := range reclaimable {
		ids = append(ids, pkg)
	}
	slices.Sort(ids)
	list, err := reclaimCandidates(ids, installed, keep, homes)
	if err != nil {
		return nil, err
	}
	r := &storageReview{Free: -1, Apps: append([]string{}, list...), Writable: []string{}, Disabled: []string{}}
	h := sha256.New()
	fmt.Fprintf(h, "storage-v1:%q:%q:%q", b.Serial, b.Address, b.Name)
	for _, id := range list {
		if strings.HasPrefix(paths[id], "/data/app/") {
			r.Writable = append(r.Writable, id)
		} else if !factoryPaths([]string{paths[id]}) {
			return nil, errors.New("unrecognized package location")
		}
		if disabled[id] {
			r.Disabled = append(r.Disabled, id)
		}
		fmt.Fprintf(h, ":%q:%q:%t", id, paths[id], disabled[id])
	}
	r.Stamp = fmt.Sprintf("%x", h.Sum(nil))
	return r, nil
}

func storageReadiness(users, current, power, front string) string {
	if strings.Count(users, "UserInfo{") != 1 || !strings.Contains(users, "UserInfo{0:") {
		return "Cleanup needs a single verified Android user. No profiles will be changed."
	}
	if current != "0" {
		return "Switch to the main Android user and compare again."
	}
	if power == "" {
		return "Power state unavailable. Compare again."
	}
	if msg := homeObstruction(power, front); msg != "" {
		return msg
	}
	if !strings.Contains(power, "mWakefulness=Awake") {
		return "TV not awake. Compare again."
	}
	return ""
}

func inspectStorage(a ADB, b BoxRecord) (*storageReview, error) {
	keep, e := storageKeep(b, nil)
	if e != nil {
		return nil, e
	}
	raw, e := a.sh("pm", "list", "packages", "-f", "--user", "0")
	if e != nil {
		return nil, e
	}
	disabled, e := packages(a, "-d")
	if e != nil {
		return nil, e
	}
	r, e := storageSnapshot(raw, disabled, keep, homeApps(a), b)
	if e != nil {
		return nil, e
	}
	if df, e := a.sh("df", "-k", "/data"); e == nil {
		r.Free = freeMiB(df)
	}
	if len(r.Apps) > 0 {
		users, _ := a.sh("pm", "list", "users")
		current, _ := a.sh("am", "get-current-user")
		power, _ := a.sh("dumpsys", "power")
		r.Hold = storageReadiness(users, current, power, foregroundPackage(a))
		if r.Hold == "" && r.Free < 0 {
			r.Hold = "Storage reading unavailable. Compare again."
		}
	}
	return r, nil
}

func (c storageChoice) matches(r *storageReview) bool {
	if r == nil || r.Hold != "" || c.Stamp == "" || r.Stamp != c.Stamp || !validReclaim(c.Apps) {
		return false
	}
	for _, id := range c.Apps {
		if !slices.Contains(r.Apps, id) {
			return false
		}
	}
	return true
}

func storageRoom(c storageChoice, log logger) error {
	b, e := householdRecord(c.Address)
	if e != nil {
		return e
	}
	a := ADB{path: findADB(), target: normalizeTarget(b.Address)}
	if a.path == "" {
		return errors.New("platform tools missing")
	}
	if state, _ := a.run(4*time.Second, "get-state"); strings.TrimSpace(state) != "device" {
		return errors.New("offline; compare again")
	}
	if adbDeviceSerial(a) != b.Serial {
		return errors.New("identity changed; compare again")
	}
	r, e := inspectStorage(a, b)
	if e == nil && r.Hold != "" {
		return errors.New(r.Hold)
	}
	if e != nil || !c.matches(r) {
		return errors.New("inventory changed; compare again")
	}
	return reclaimStorage(a, b, nil, c.Apps, log)
}

func registerStorageBatch(m *http.ServeMux) {
	m.HandleFunc("POST /api/setup/storage", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Rooms []storageChoice `json:"rooms"`
		}
		if decodeBody(r, &req) != nil || len(req.Rooms) == 0 || len(req.Rooms) > 32 {
			writeErr(w, errors.New("choose 1 to 32 reviewed TVs"))
			return
		}
		seen := map[string]bool{}
		for _, c := range req.Rooms {
			b, e := householdRecord(c.Address)
			if e != nil || seen[b.Serial] || !validReclaim(c.Apps) || len(c.Stamp) != 64 {
				writeErr(w, errors.New("review each household TV once"))
				return
			}
			seen[b.Serial] = true
		}
		opJSON(w, startOperation("household-storage", func(log logger) error {
			if !bench.TryLock() {
				return errAuditBusy
			}
			defer bench.Unlock()
			failed := 0
			for i, c := range req.Rooms {
				b, e := householdRecord(c.Address)
				if e != nil {
					failed++
					log("Room %d unavailable", i+1)
					continue
				}
				log("==> %s", b.Name)
				if e := storageRoom(c, log); e != nil {
					failed++
					log("Stopped: %s", e)
				}
			}
			log("Verified %d of %d rooms.", len(req.Rooms)-failed, len(req.Rooms))
			if failed > 0 {
				return warningErr("Compare again before retrying unfinished rooms.")
			}
			return nil
		}))
	})
}
