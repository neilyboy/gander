package main

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestTileValidation(t *testing.T) {
	d := sampleDesign()
	var buf bytes.Buffer
	if err := png.Encode(&buf, d.icon("silo")); err != nil {
		t.Fatal(err)
	}
	data := "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
	d.Art = map[string]string{"silo": data, "tumbletv": data, "electriceel": data}
	if !d.valid() {
		t.Fatal("expected valid tiles")
	}
	buf.Reset()
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"https://example.invalid/icon", "data:image/svg+xml;base64,AAAA", "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes()), data[:len(data)/2]} {
		d.Art["silo"] = bad
		if d.valid() {
			t.Fatal("bad tile accepted")
		}
	}
	if sendPlayerStyle(ADB{}, "unknown", "#123456", false) == nil || sendPlayerStyle(ADB{}, "Glacier", "bad", false) == nil {
		t.Fatal("unbounded style")
	}
}

func TestExpandableHome(t *testing.T) {
	d := sampleDesign()
	d.Order = append(d.Order, "cannoli", "jellyfin")
	if !d.valid() || !validSelection(append([]string{"qlauncher"}, d.Order...), true) {
		t.Fatal("expanded layout rejected")
	}
	for _, id := range []string{"silo", "../file", "qlauncher", "tiviate"} {
		d.Order[4] = id
		if d.valid() {
			t.Fatal("unsafe tile accepted")
		}
	}
	if !gamingReady("28", "arm64-v8a", 1536) || gamingReady("27", "armeabi-v7a", 3000) || gamingReady("33", "arm64-v8a", 995) || gamingReady("33", "x86", 5000) {
		t.Fatal("gaming guard failed")
	}
}

func TestCatalogTileExport(t *testing.T) {
	old := dataDir
	dataDir = t.TempDir()
	defer func() { dataDir = old }()
	app := CatalogApp{ID: "radio", Name: "Radio", Enabled: true, HomeTile: true, PackageName: "org.example.radio", Kind: "media"}
	for _, bad := range []CatalogApp{{ID: "radio", Enabled: true, PackageName: app.PackageName}, {ID: "radio", Enabled: true, HomeTile: true, PackageName: "../escape"}, {ID: "radio", HomeTile: true, PackageName: app.PackageName}, {ID: "radio", Enabled: true, HomeTile: true, PackageName: homePackages["silo"]}} {
		if selectionFrom([]string{"radio"}, false, []CatalogApp{bad}) {
			t.Fatal("unapproved selection")
		}
	}
	if err := saveState(AppState{Catalog: []CatalogApp{app}}); err != nil {
		t.Fatal(err)
	}
	d := sampleDesign()
	d.Order = []string{"radio", "jellyfin", "silo", "cannoli", "electriceel", "tumbletv"}
	d.Names = map[string]string{"radio": "Morning Radio"}
	keys := map[string]string{}
	for _, id := range d.Order {
		keys[id] = "app:" + tilePackage(id, loadState().Catalog) + "/Main"
	}
	raw, err := d.archive(keys)
	if err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	entries := map[string]string{}
	for _, f := range z.File {
		r, e := f.Open()
		if e != nil {
			t.Fatal(e)
		}
		b, e := io.ReadAll(r)
		r.Close()
		if e != nil {
			t.Fatal(e)
		}
		entries[f.Name] = string(b)
	}
	if !strings.Contains(entries["apps.json"], "Morning Radio") || !strings.Contains(entries["categories.json"], keys["radio"]) || strings.Index(entries["categories.json"], keys["radio"]) >= strings.Index(entries["categories.json"], keys["jellyfin"]) {
		t.Fatal("missing label or wrong order")
	}
	d.Order = []string{"radio"}
	if !d.valid() {
		t.Fatal("single custom app rejected")
	}
	keys["radio"] = "app:org.example.other/Main"
	if _, err := d.archive(keys); err == nil {
		t.Fatal("unverified activity")
	}
	if validTiles(nil, d.Player) || validTiles(make([]string, maxTiles+1), d.Player) {
		t.Fatal("invalid size")
	}
}

func sampleDesign() homeDesign {
	return homeDesign{Palette: "Midnight", Player: "tumbletv", Order: []string{"silo", "tumbletv", "electriceel"}, Clock: true, Titles: true, Gap: 9, Size: 11, Radius: 5, Accent: "#87f4ce"}
}
func TestHomeArchives(t *testing.T) {
	d := sampleDesign()
	for _, full := range []bool{false, true} {
		var keys map[string]string
		if full {
			keys = map[string]string{}
			for _, id := range d.Order {
				pkg := homePackages[id]
				keys[id] = activityKey("unrelated/.Main\n"+pkg+"/.Test", pkg)
				if keys[id] != "app:"+pkg+"/"+pkg+".Test" {
					t.Fatal("activity mismatch")
				}
			}
		}
		raw, e := d.archive(keys)
		if e != nil {
			t.Fatal(e)
		}
		z, e := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
		if e != nil {
			t.Fatal(e)
		}
		entries := map[string]string{}
		for _, f := range z.File {
			r, e := f.Open()
			if e != nil {
				t.Fatal(e)
			}
			data, e := io.ReadAll(r)
			r.Close()
			if e != nil {
				t.Fatal(e)
			}
			if strings.HasSuffix(f.Name, ".png") {
				if _, e := png.Decode(bytes.NewReader(data)); e != nil {
					t.Fatal(e)
				}
			} else if !json.Valid(data) {
				t.Fatal(f.Name)
			}
			entries[f.Name] = string(data)
		}
		if z.File[0].Name != "manifest.json" || entries["settings.json"] == "" || entries["reddit_login.json"] != "" {
			t.Fatal("bad archive")
		}
		if full {
			if len(entries) != 8 || strings.Index(entries["categories.json"], keys["silo"]) >= strings.Index(entries["categories.json"], keys["tumbletv"]) || !strings.Contains(entries["apps.json"], "Live TV") {
				t.Fatal("layout differs")
			}
		} else if len(entries) != 3 || entries["assets/wallpapers/home.png"] == "" || !strings.Contains(entries["manifest.json"], "\"theme\"") {
			t.Fatal("theme must not replace layout")
		}
	}
}
func TestStudioRejectsForeignFields(t *testing.T) {
	withTestState(t, defaultState())
	m := http.NewServeMux()
	registerStudio(m)
	d := sampleDesign()
	b, _ := json.Marshal(d)
	for _, raw := range []string{strings.Replace(string(b), "Midnight", "../invalid", 1), strings.Replace(string(b), "silo", "tiviate", 1), strings.Replace(string(b), "{", "{\"source\":\"not allowed\",", 1)} {
		w := httptest.NewRecorder()
		m.ServeHTTP(w, httptest.NewRequest("POST", "/api/home/theme", strings.NewReader(raw)))
		if w.Code != 400 {
			t.Fatal("invalid design accepted")
		}
	}
	if _, e := d.archive(map[string]string{}); e == nil {
		t.Fatal("missing activities accepted")
	}
	w := httptest.NewRecorder()
	m.ServeHTTP(w, httptest.NewRequest("POST", "/api/home/theme", bytes.NewReader(b)))
	if w.Code != 200 || len(listConfigArtifacts()) != 1 {
		t.Fatal(w.Body.String())
	}
	if e := freshLayout(familyRequest{Design: &d, Apps: []string{"qlauncher", "tiviate", "silo", "electriceel"}, Home: true}, ADB{}); e == nil || !strings.Contains(e.Error(), "differ") {
		t.Fatal("mismatched player must stop before ADB")
	}
}
