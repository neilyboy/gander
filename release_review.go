package main

import (
	"errors"
	"net/http"
	"regexp"
	"strings"
)

type releaseReview struct {
	ID, Tag, Status, Asset, Digest, Pin string
	Upstream, PatchStatus               string
}

func launcherSourceStatus(fork, upstream string) string {
	version, build, ok := strings.Cut(strings.TrimPrefix(fork, "v"), "-gander.")
	if !ok || version == "" || build == "" || upstream == "" {
		return "Source comparison unavailable"
	}
	if version == strings.TrimPrefix(upstream, "v") {
		return "Same upstream version"
	}
	return "Upstream differs · check clock patch"
}

// Only query built-in public repositories. A custom tile may contain a private
// identifier; never turn it into a network request.
func publicReleaseSource(a CatalogApp) bool {
	if !a.Enabled || a.DirectURL != "" || a.Repo == "" {
		return false
	}
	for _, seed := range seedCatalog() {
		if seed.ID == a.ID && strings.EqualFold(seed.Repo, a.Repo) && seed.PackageName == a.PackageName {
			return true
		}
	}
	return false
}

var launcherReleaseTag = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+-gander\.[0-9]+$`)

// The pilot channel never changes the catalog's stable install selection.
func reviewRelease(a CatalogApp) (CatalogApp, ghRelease, error) {
	if a.ID == "gander-launcher" && publicReleaseSource(a) {
		a.AssetMatch = "-universal.apk"
		if rel, err := latestGitHubRelease(a.Repo, true); err == nil && launcherReleaseTag.MatchString(rel.Tag) {
			a.Prerelease = true
			return a, rel, nil
		}
	}
	// A suite pin is for initial installation only, never a substitute
	// for a published stable release in the upgrade review.
	rel, err := publishedReleaseForApp(a)
	return a, rel, err
}

func compareRelease(a CatalogApp, pin string, r ghRelease) releaseReview {
	out := releaseReview{ID: a.ID, Tag: r.Tag, Pin: pin, Status: "No matching APK"}
	if r.Prerelease != a.Prerelease {
		out.Status = "Channel mismatch"
		return out
	}
	var candidates []ghAsset
	for _, file := range r.Assets {
		if a.ID == "gander-launcher" && (!launcherReleaseTag.MatchString(r.Tag) || file.Name != "QLauncher-"+strings.TrimPrefix(r.Tag, "v")+"-universal.apk") {
			continue
		}
		name := strings.ToLower(file.Name)
		if !strings.HasSuffix(name, ".apk") || !strings.Contains(name, strings.ToLower(a.AssetMatch)) {
			continue
		}
		if !strings.EqualFold(file.URL, "https://github.com/"+a.Repo+"/releases/download/"+r.Tag+"/"+file.Name) {
			continue
		}
		candidates = append(candidates, file)
		if digestPattern.MatchString(pin) && file.Digest == "sha256:"+pin {
			out.Asset = file.Name
			out.Digest = pin
			out.Status = "Matches pin"
			return out
		}
	}
	if len(candidates) == 0 {
		return out
	}
	if len(candidates) > 1 {
		out.Status = "Review variants"
		return out
	}
	out.Asset = candidates[0].Name
	hash, ok := strings.CutPrefix(candidates[0].Digest, "sha256:")
	if !ok || !digestPattern.MatchString(hash) {
		out.Status = "No published checksum"
		return out
	}
	out.Digest = hash
	out.Status = "Different file"
	if !digestPattern.MatchString(pin) {
		out.Status = "No saved pin"
	}
	return out
}

func registerReleaseReview(m *http.ServeMux) {
	m.HandleFunc("POST /api/release-review", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		var req struct{ Key string }
		if decodeBody(r, &req) != nil || req.Key == "" {
			writeErr(w, errors.New("Select a baseline"))
			return
		}
		ledgerMu.Lock()
		p, err := readLedger()
		ledgerMu.Unlock()
		g := p.Golden
		if err != nil || g == nil || g.Key != req.Key {
			writeErr(w, errors.New("Baseline changed; refresh Box setup"))
			return
		}
		apps := map[string]CatalogApp{}
		for _, a := range loadState().Catalog {
			apps[a.ID] = a
		}
		rows := []releaseReview{}
		for _, id := range append([]string{"gander-launcher"}, g.Tiles...) {
			if id == "tumbletv" {
				continue
			}
			pin := g.Bundle[id]
			if id == "gander-launcher" {
				pin = g.Launcher
			}
			a := apps[id]
			row := releaseReview{ID: id, Pin: pin, Status: "Manual review"}
			if publicReleaseSource(a) {
				a, rel, e := reviewRelease(a)
				if e != nil {
					row.Status = "Check unavailable"
				} else {
					row = compareRelease(a, pin, rel)
					if id == "gander-launcher" {
						if upstream, err := latestGitHubRelease("cygnusx-1-org/qlauncher", false); err == nil && !upstream.Prerelease {
							row.Upstream = upstream.Tag
						}
						row.PatchStatus = launcherSourceStatus(row.Tag, row.Upstream)
					}
				}
			}
			rows = append(rows, row)
		}
		writeJSON(w, rows)
	})
}
