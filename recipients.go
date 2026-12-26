package main

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Deliberately not BoxRecord: no address, account, config or scheduled target.
type recipient struct {
	Label  string   `json:"label"`
	Apps   []string `json:"apps,omitempty"`
	Home   bool     `json:"home,omitempty"`
	Status string   `json:"status"`
	At     int64    `json:"at,omitempty"`
	Free   int64    `json:"free,omitempty"`
}
type recipientBook struct {
	Devices  map[string]recipient `json:"devices"`
	Profiles []recipient          `json:"profiles"`
}

var labelOK = regexp.MustCompile(`^[\pL\pN][\pL\pN ._&'-]{0,39}$`)

func recipientKey(serial string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte("recipient:"+normalizedSerial(serial))))
}
func bookPath() string { return filepath.Join(dataDir, "recipients.json") }

// All callers hold stateMu, including household enrollment.
func readBook() (recipientBook, error) {
	b := recipientBook{Devices: map[string]recipient{}, Profiles: []recipient{}}
	raw, err := os.ReadFile(bookPath())
	if os.IsNotExist(err) {
		return b, nil
	}
	if err != nil || json.Unmarshal(raw, &b) != nil || b.Devices == nil || b.Profiles == nil {
		return b, errors.New("recipient inventory unavailable")
	}
	return b, nil
}
func saveBook(b recipientBook) error {
	raw, err := json.Marshal(b)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(dataDir, ".recipients-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(raw)
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), bookPath())
}
func validSelection(apps []string, home bool) bool {
	return selectionFrom(apps, home, loadState().Catalog)
}
func selectionFrom(apps []string, home bool, catalog []CatalogApp) bool {
	if len(apps) == 0 || len(apps) > maxTiles+1 || home && !slices.Contains(apps, "qlauncher") {
		return false
	}
	seen := map[string]bool{}
	for i, id := range apps {
		pkg := tilePackage(id, catalog)
		if pkg == "" || seen[pkg] || slices.Contains(apps[:i], id) {
			return false
		}
		seen[pkg] = true
	}
	return true
}
func recordRecipient(info BoxInfo, r familyRequest, status string, free int64) error {
	stateMu.Lock()
	defer stateMu.Unlock()
	if _, err := familyIdentity(info, loadStateLocked().Boxes); err != nil {
		return err
	}
	if !selectionFrom(r.Apps, r.Home, loadStateLocked().Catalog) || !labelOK.MatchString(r.Label) {
		return errors.New("enter a short device label and select apps")
	}
	b, err := readBook()
	if err != nil {
		return err
	}
	key := recipientKey(info.Serial)
	for k, d := range b.Devices {
		if k != key && strings.EqualFold(d.Label, r.Label) {
			return errors.New("that label belongs to a different TV")
		}
	}
	b.Devices[key] = recipient{r.Label, r.Apps, r.Home, status, time.Now().Unix(), free}
	return saveBook(b)
}
func registerRecipients(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/family/book", func(w http.ResponseWriter, r *http.Request) {
		stateMu.Lock()
		defer stateMu.Unlock()
		b, err := readBook()
		if err != nil {
			writeErr(w, err)
			return
		}
		rows := []recipient{}
		for _, v := range b.Devices {
			rows = append(rows, v)
		}
		slices.SortFunc(rows, func(a, b recipient) int { return strings.Compare(a.Label, b.Label) })
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, map[string]any{"devices": rows, "profiles": b.Profiles})
	})
	mux.HandleFunc("POST /api/family/profile", func(w http.ResponseWriter, r *http.Request) {
		var p struct {
			Label        string
			Apps         []string
			Home, Delete bool
		}
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
		dec.DisallowUnknownFields()
		if dec.Decode(&p) != nil || !labelOK.MatchString(p.Label) || (!p.Delete && !validSelection(p.Apps, p.Home)) {
			writeErr(w, errors.New("use a short preset name and supported apps only"))
			return
		}
		stateMu.Lock()
		defer stateMu.Unlock()
		b, err := readBook()
		if err != nil {
			writeErr(w, err)
			return
		}
		b.Profiles = slices.DeleteFunc(b.Profiles, func(v recipient) bool { return strings.EqualFold(v.Label, p.Label) })
		if !p.Delete {
			if len(b.Profiles) >= 50 {
				writeErr(w, errors.New("remove a preset first"))
				return
			}
			b.Profiles = append(b.Profiles, recipient{Label: p.Label, Apps: p.Apps, Home: p.Home})
		}
		if saveBook(b) != nil {
			writeErr(w, errors.New("could not save presets"))
			return
		}
		writeJSON(w, true)
	})
}
