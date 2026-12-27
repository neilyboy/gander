package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"net/http"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// PNGs are dimension checked, decoded and re-encoded. No paths or source metadata.
type homeDesign struct {
	Names             map[string]string `json:",omitempty"`
	Art               map[string]string `json:",omitempty"`
	Palette           string
	Player            string
	Order             []string
	Clock, Titles     bool
	Size, Gap, Radius int
	Accent            string
}

var homePackages = map[string]string{"cannoli": "dev.cannoli.scorza", "jellyfin": "org.jellyfin.androidtv", "qlauncher": "org.cygnusx1.qlauncher", "tumbletv": "tv.vanilla.live", "tiviate": "app.tiviate", "silo": "org.siloserver.silo", "electriceel": "org.cygnusx1.electriceel.stable"}
var swatches = map[string]color.RGBA{"Midnight": {15, 33, 39, 255}, "Glacier": {22, 30, 62, 255}, "Ember": {52, 26, 32, 255}, "Slate": {17, 19, 23, 255}}
var accentPattern = regexp.MustCompile("^#[a-fA-F0-9]{6}$")

func (d homeDesign) valid() bool {
	for id, name := range d.Names {
		if !slices.Contains(d.Order, id) || strings.TrimSpace(name) == "" || len([]rune(name)) > 32 || strings.ContainsAny(name, "\r\n\x00") {
			return false
		}
	}
	if !validTiles(d.Order, d.Player) {
		return false
	}
	if len(d.Art) > 0 {
		if len(d.Art) != len(d.Order) {
			return false
		}
		for _, id := range d.Order {
			if _, err := tilePNG(d.Art[id]); err != nil {
				return false
			}
		}
	}
	_, ok := swatches[d.Palette]
	return ok && accentPattern.MatchString(d.Accent) && d.Gap >= 1 && d.Gap <= 16 && d.Size >= 5 && d.Size <= 15 && d.Radius >= 0 && d.Radius <= 10
}

const maxTiles = 16

var tileID = regexp.MustCompile("^[a-z0-9][a-z0-9_-]{0,47}$")
var tilePkg = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]*(\.[A-Za-z][A-Za-z0-9_]*)+$`)

func tilePackage(id string, catalog []CatalogApp) string {
	if pkg := homePackages[id]; pkg != "" {
		return pkg
	}
	if !tileID.MatchString(id) {
		return ""
	}
	for _, a := range catalog {
		if a.ID != id {
			continue
		}
		if !a.Enabled || !a.HomeTile || a.Kind == "launcher" || !tilePkg.MatchString(a.PackageName) || len(a.PackageName) > 200 {
			return ""
		}
		for _, p := range homePackages {
			if p == a.PackageName {
				return ""
			}
		}
		return a.PackageName
	}
	return ""
}
func validTiles(ids []string, player string) bool {
	if player != "tiviate" && player != "tumbletv" || len(ids) < 1 || len(ids) > maxTiles {
		return false
	}
	for _, id := range ids {
		if id == "qlauncher" || (id == "tumbletv" || id == "tiviate") && id != player {
			return false
		}
	}
	return validSelection(ids, false)
}
func tilePNG(s string) (image.Image, error) {
	bad := errors.New("expected a 512 by 288 PNG tile")
	if len(s) > 850000 || !strings.HasPrefix(s, "data:image/png;base64,") {
		return nil, bad
	}
	raw, e := base64.StdEncoding.DecodeString(strings.TrimPrefix(s, "data:image/png;base64,"))
	if e != nil {
		return nil, bad
	}
	cfg, e := png.DecodeConfig(bytes.NewReader(raw))
	if e != nil || cfg.Width != 512 || cfg.Height != 288 {
		return nil, bad
	}
	im, e := png.Decode(bytes.NewReader(raw))
	if e != nil {
		return nil, bad
	}
	clean := image.NewRGBA(im.Bounds())
	for y := 0; y < 288; y++ {
		for x := 0; x < 512; x++ {
			clean.Set(x, y, im.At(x, y))
		}
	}
	return clean, nil
}
func (d homeDesign) tint() color.RGBA {
	v, _ := strconv.ParseUint(d.Accent[1:], 16, 32)
	return color.RGBA{uint8(v >> 16), uint8(v >> 8), uint8(v), 255}
}
func (d homeDesign) wallpaper() image.Image {
	im := image.NewRGBA(image.Rect(0, 0, 1920, 1080))
	bg, t := swatches[d.Palette], d.tint()
	for y := 0; y < 1080; y++ {
		for x := 0; x < 1920; x++ {
			u, v := float64(x)/1920, float64(y)/1080
			k := .18 * math.Exp(-6*(u-.65)*(u-.65)-5*(v-1.2)*(v-1.2))
			mix := func(b, a uint8) uint8 { return uint8(float64(b)*(1-.38*(u+v)) + float64(a)*k) }
			im.SetRGBA(x, y, color.RGBA{mix(bg.R, t.R), mix(bg.G, t.G), mix(bg.B, t.B), 255})
		}
	}
	return im
}
func (d homeDesign) icon(id string) image.Image {
	im := image.NewRGBA(image.Rect(0, 0, 512, 288))
	t := d.tint()
	for y := 0; y < 288; y++ {
		for x := 0; x < 512; x++ {
			im.SetRGBA(x, y, color.RGBA{uint8(14 + y/32), uint8(25 + y/25), uint8(35 + y/24), 255})
		}
	}
	path := func(points ...int) {
		for i := 2; i < len(points); i += 2 {
			x, y := points[i-2], points[i-1]
			dx, dy := points[i]-x, points[i+1]-y
			n := max(1, int(math.Hypot(float64(dx), float64(dy))*2))
			for j := 0; j <= n; j++ {
				for a := -6; a <= 6; a++ {
					for b := -6; b <= 6; b++ {
						if a*a+b*b <= 36 {
							im.SetRGBA(x+j*dx/n+a, y+j*dy/n+b, t)
						}
					}
				}
			}
		}
	}
	switch id {
	case "electriceel":
		path(168, 78, 344, 78, 366, 100, 366, 188, 344, 210, 168, 210, 146, 188, 146, 100, 168, 78)
		path(238, 111, 295, 144, 238, 177, 238, 111)
	case "silo":
		path(183, 90, 329, 90, 329, 207, 183, 207, 183, 90)
		path(163, 112, 163, 185)
		path(349, 112, 349, 185)
		path(240, 123, 282, 149, 240, 175, 240, 123)
	default:
		path(159, 72, 353, 72, 353, 193, 159, 193, 159, 72)
		path(222, 218, 290, 218)
		path(190, 137, 222, 137, 243, 104, 268, 163, 286, 137, 322, 137)
	}
	return im
}

// A theme never carries settings backups, account data, categories or overrides.
func (d homeDesign) archive(keys map[string]string) ([]byte, error) {
	if !d.valid() {
		return nil, errors.New("invalid design")
	}
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	add := func(name string, v any) error {
		w, e := z.Create(name)
		if e != nil {
			return e
		}
		if im, ok := v.(image.Image); ok {
			return png.Encode(w, im)
		}
		return json.NewEncoder(w).Encode(v)
	}
	kind, wall := "theme", "assets/wallpapers/home.png"
	if keys != nil {
		kind = "settings"
		wall = "assets/theme/wallpapers/home.png"
	}
	t := d.tint()
	argb := int32(0xff000000 | uint32(t.R)<<16 | uint32(t.G)<<8 | uint32(t.B))
	settings := map[string]any{"appearance.accent": argb, "clock.show": d.Clock, "cards.show_title": d.Titles, "cards.size": float64(d.Size) / 10, "cards.spacing": d.Gap, "cards.rounded_corners": float64(d.Radius) / 10, "focus.glow_color": argb, "wallpaper.provider": "78edbc3e-7e0e-49b6-8bf0-3787ee67b1c8"}
	manifest := map[string]any{"format": "qlauncher-backup", "formatVersion": 1, "kind": kind, "name": "Gander " + d.Palette, "author": "Gander", "createdAt": time.Now().UnixMilli()}
	if e := add("manifest.json", manifest); e != nil {
		return nil, e
	}
	if keys != nil {
		settings["internal.default_category_id"] = 23
		apps := map[string]any{}
		items := []string{}
		titles := map[string]string{d.Player: "Live TV", "silo": "Movies & TV", "electriceel": "YouTube", "cannoli": "Games", "jellyfin": "Jellyfin"}
		catalog := loadState().Catalog
		for _, id := range d.Order {
			key := keys[id]
			pkg := tilePackage(id, catalog)
			if pkg == "" || !strings.HasPrefix(key, "app:"+pkg+"/") {
				return nil, errors.New("missing verified launch activity")
			}
			if d.Names[id] != "" {
				titles[id] = d.Names[id]
			} else if titles[id] == "" {
				titles[id] = id
			}
			items = append(items, key)
			apps[key] = map[string]string{"title": titles[id], "iconUri": "file://qlauncher-files:/icons/" + id + ".png"}
			im := d.icon(id)
			if d.Art != nil && len(d.Art) > 0 {
				var err error
				im, err = tilePNG(d.Art[id])
				if err != nil {
					return nil, err
				}
			}
			if e := add("assets/icons/"+id+".png", im); e != nil {
				return nil, e
			}
		}
		if e := add("apps.json", map[string]any{"items": apps}); e != nil {
			return nil, e
		}
		if e := add("categories.json", map[string]any{"lastUserId": 23, "categories": []any{map[string]any{"id": 23, "type": 0, "title": "Gander", "items": items, "hasMovingSelection": true}}}); e != nil {
			return nil, e
		}
	}
	if e := add("settings.json", settings); e != nil {
		return nil, e
	}
	if e := add(wall, d.wallpaper()); e != nil {
		return nil, e
	}
	if e := z.Close(); e != nil {
		return nil, e
	}
	return buf.Bytes(), nil
}
func freshLayout(r familyRequest, a ADB) error {
	d := r.Design
	if d == nil || !d.valid() || !r.Home || len(r.Apps) != len(d.Order)+1 {
		return errors.New("select the complete Home blueprint")
	}
	for _, id := range append(slices.Clone(d.Order), "qlauncher") {
		app, ok := catalogAppByID(id)
		if !ok || !app.Enabled || !slices.Contains(r.Apps, id) || app.PackageName != tilePackage(id, loadState().Catalog) {
			return errors.New("blueprint and package selection differ")
		}
	}
	raw, err := a.sh("pm", "list", "packages", "-u", "--user", "0")
	if err != nil || !packageListHas(raw, "android") || packageListHas(raw, homePackages["qlauncher"]) {
		return errors.New("layout import requires a new box without prior QLauncher data; deselect the layout")
	}
	return nil
}
func activityKey(raw, pkg string) string {
	for _, line := range strings.Split(raw, "\n") {
		p, c, ok := strings.Cut(strings.TrimSpace(line), "/")
		if ok && p == pkg && c != "" && !strings.ContainsAny(c, " /\t") {
			if strings.HasPrefix(c, ".") {
				c = p + c
			}
			return "app:" + p + "/" + c
		}
	}
	return ""
}
func stageLayout(a ADB, d homeDesign) error {
	keys := map[string]string{}
	for _, id := range d.Order {
		pkg := tilePackage(id, loadState().Catalog)
		if pkg == "" {
			return errors.New("review tile package")
		}
		for _, cat := range []string{"LEANBACK_LAUNCHER", "LAUNCHER"} {
			raw, e := a.sh("cmd", "package", "resolve-activity", "--brief", "-a", "android.intent.action.MAIN", "-c", "android.intent.category."+cat, "-p", pkg)
			if e == nil {
				keys[id] = activityKey(raw, pkg)
				if keys[id] != "" {
					break
				}
			}
		}
	}
	data, e := d.archive(keys)
	if e != nil {
		return e
	}
	f, e := os.CreateTemp(dataDir, "home-*.qlbackup")
	if e != nil {
		return errors.New("cannot stage layout")
	}
	defer os.Remove(f.Name())
	_, e = f.Write(data)
	if f.Close() != nil || e != nil {
		return errors.New("cannot save layout")
	}
	remote := fmt.Sprintf("/sdcard/Download/Gander-%x.qlbackup", sha256.Sum256(data))
	if _, e = a.run(time.Minute, "push", f.Name(), remote); e != nil {
		return errors.New("layout transfer failed")
	}
	out, e := a.sh("am", "start", "-n", "org.cygnusx1.qlauncher/.settings.backup.ImportActivity", "-a", "android.intent.action.VIEW", "-d", "file://"+remote)
	if e != nil || strings.Contains(out, "Error") {
		return errors.New("open the Gander layout in Downloads on the TV")
	}
	return nil
}

func stageHomeIcons(a ADB, d homeDesign) error {
	if !d.valid() || len(d.Art) != len(d.Order) {
		return errors.New("select valid icons")
	}
	dir, e := os.MkdirTemp(dataDir, "icons-")
	if e != nil {
		return errors.New("cannot stage icons")
	}
	defer os.RemoveAll(dir)
	for _, id := range d.Order {
		im, e := tilePNG(d.Art[id])
		if e != nil {
			return e
		}
		var data bytes.Buffer
		if png.Encode(&data, im) != nil {
			return errors.New("cannot render icon")
		}
		digest := fmt.Sprintf("%x", sha256.Sum256(data.Bytes()))
		dst := "/sdcard/Download/Gander-" + id + "-" + digest[:12] + ".png"
		src := dir + "/" + id + ".png"
		if os.WriteFile(src, data.Bytes(), 0600) != nil {
			return errors.New("cannot stage icon")
		}
		if _, e := a.run(time.Minute, "push", src, dst); e != nil {
			return errors.New("check Downloads; icon transfer incomplete")
		}
		out, e := a.sh("sha256sum", dst)
		if e != nil || !strings.HasPrefix(out, digest+" ") {
			return errors.New("could not verify icon transfer")
		}
	}
	return nil
}

func registerStudio(m *http.ServeMux) {
	m.HandleFunc("POST /api/home/player-style", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ID, Palette, Accent string
			Reset               bool
			Tiles               *homeDesign
		}
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 14<<20))
		dec.DisallowUnknownFields()
		if dec.Decode(&req) != nil {
			writeErr(w, errors.New("invalid player design"))
			return
		}
		if _, ok := swatches[req.Palette]; !ok || !accentPattern.MatchString(req.Accent) {
			writeErr(w, errors.New("invalid palette"))
			return
		}
		b, ok := boxByID(req.ID)
		if !ok || normalizedSerial(b.Serial) == "" {
			writeErr(w, errors.New("verify the saved TV first"))
			return
		}
		if req.Tiles != nil && (req.Reset || !req.Tiles.valid() || len(req.Tiles.Art) != len(req.Tiles.Order)) {
			writeErr(w, errors.New("invalid icons"))
			return
		}
		if hold := roomHold(loadState(), b); hold != "" {
			writeErr(w, errors.New(hold))
			return
		}
		a, e := connect(b.ID, func(string) {})
		if e != nil || adbDeviceSerial(a) != b.Serial {
			writeErr(w, errors.New("TV identity not verified"))
			return
		}
		if hold := localHold(a, homePackages["tumbletv"]); hold != "" {
			writeErr(w, errors.New(hold))
			return
		}
		user, e := a.sh("am", "get-current-user")
		current, ok := boxByID(b.ID)
		if e != nil || user != "0" || !ok || current.Serial != b.Serial || adbDeviceSerial(a) != b.Serial {
			writeErr(w, errors.New("main profile or identity changed"))
			return
		}
		if req.Tiles != nil {
			e = stageHomeIcons(a, *req.Tiles)
		} else {
			e = sendPlayerStyle(a, req.Palette, req.Accent, req.Reset)
		}
		if e != nil {
			writeErr(w, e)
			return
		}
		writeJSON(w, map[string]bool{"accepted": true})
	})
	m.HandleFunc("POST /api/home/theme", func(w http.ResponseWriter, r *http.Request) {
		var d homeDesign
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384))
		dec.DisallowUnknownFields()
		if dec.Decode(&d) != nil || !d.valid() {
			writeErr(w, errors.New("invalid Home design"))
			return
		}
		data, e := d.archive(nil)
		name := fmt.Sprintf("Gander-%s-%.12x.qltheme", d.Palette, sha256.Sum256(data))
		if e != nil || saveArtifact("qlauncher", name, bytes.NewReader(data)) != nil {
			writeErr(w, errors.New("check the QLauncher config adapter"))
			return
		}
		writeJSON(w, map[string]string{"name": name})
	})
	m.HandleFunc("POST /api/home/check", func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			ID     string
			Player string
			Order  []string
		}
		if decodeBody(r, &q) != nil || (q.Player != "tumbletv" && q.Player != "tiviate") {
			writeErr(w, errors.New("choose a blueprint"))
			return
		}
		b, ok := boxByID(q.ID)
		if !ok || normalizedSerial(b.Serial) == "" {
			writeErr(w, errors.New("verify the saved serial first"))
			return
		}
		a, e := connect(b.ID, func(string) {})
		if e != nil || adbDeviceSerial(a) != b.Serial {
			writeErr(w, errors.New("offline or identity not verified"))
			return
		}
		info, e := inspect(a)
		if e != nil || info.Serial != b.Serial || !info.SetupDone {
			writeErr(w, errors.New("TV inspection incomplete"))
			return
		}
		on, e := sweepEnabled(a)
		if e != nil {
			writeErr(w, e)
			return
		}
		if q.Order == nil {
			q.Order = []string{q.Player, "electriceel"}
		}
		if !validTiles(q.Order, q.Player) {
			writeErr(w, errors.New("invalid app selection"))
			return
		}
		ids := append([]string{"qlauncher"}, q.Order...)
		keep, e := sweepKeep(ids, loadState().Catalog)
		if e != nil {
			writeErr(w, e)
			return
		}
		versions := map[string]int64{}
		missing, disabled := []string{}, []string{}
		for _, id := range ids {
			pkg := tilePackage(id, loadState().Catalog)
			app, ok := catalogAppByID(id)
			if !ok || !app.Enabled || pkg == "" || app.PackageName != pkg {
				writeErr(w, errors.New("review the catalog package for "+id))
				return
			}
			if on[pkg] {
				versions[id] = installedVersionCode(a, pkg)
				continue
			}
			present, e := packageInstalledForUser(a, pkg)
			if e != nil {
				writeErr(w, errors.New("package check incomplete"))
				return
			}
			if present {
				disabled = append(disabled, id)
			} else {
				missing = append(missing, id)
			}
		}
		df, _ := a.sh("df", "-k", "/data")
		role, _ := a.sh("cmd", "role", "get-role-holders", "android.app.role.HOME")
		home := resolvedHomePackage(a) == homePackages["qlauncher"] || slices.Contains(strings.Fields(role), homePackages["qlauncher"])
		if adbDeviceSerial(a) != b.Serial {
			writeErr(w, errors.New("identity changed"))
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		vpn, _ := a.sh("settings", "get", "secure", "always_on_vpn_app")
		lock, _ := a.sh("settings", "get", "secure", "always_on_vpn_lockdown")
		writeJSON(w, map[string]any{"wireguard": on["com.wireguard.android"], "alwaysOn": vpn == "com.wireguard.android", "lockdown": lock == "1", "gaming": gamingReady(info.SDK, info.ABI, freeMiB(df)), "home": home, "versions": versions, "missing": missing, "disabled": disabled, "sweep": classifySweep(info, on, keep), "free": freeMiB(df), "backup": info.HasBackup})
	})
}

func sendPlayerStyle(a ADB, palette, accent string, reset bool) error {
	if _, ok := swatches[palette]; !ok || !accentPattern.MatchString(accent) {
		return errors.New("invalid player colors")
	}
	palette = strings.ToLower(palette)
	if reset {
		palette = "reset"
	}
	out, e := a.sh("am", "broadcast", "--user", "0", "-a", "tv.vanilla.live.HOME_STYLE", "-n", "tv.vanilla.live/.HomeStyleReceiver", "--es", "palette", palette, "--es", "rgb", accent[1:])
	if e != nil || !strings.Contains(out, "result=1, data=\"GANDER_STYLE_OK\"") {
		return errors.New("no acknowledgement; check that the Gander-compatible TumbleTV build is installed")
	}
	return nil
}
