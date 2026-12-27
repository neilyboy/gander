package main

import (
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
)

// Exact matches only. Never treat a vendor prefix as proof of bloat.
var bundledMedia = map[string]string{
	"com.amazon.amazonvideo.livingroom": "Prime Video", "com.amazon.avod.thirdpartyclient": "Prime Video",
	"com.netflix.ninja": "Netflix", "com.netflix.tokenmanager": "Netflix helper",
	"com.disney.disneyplus": "Disney+", "com.hulu.livingroomplus": "Hulu", "com.cbs.ott": "Paramount+",
	"com.apple.atve.androidtv.appletv": "Apple TV", "com.wbd.stream": "Max", "com.hbo.hbonow": "HBO Max",
	"com.peacocktv.peacockandroid": "Peacock", "com.spotify.tv.android": "Spotify", "com.plexapp.android": "Plex",
	"tv.pluto.android": "Pluto TV", "com.tubitv": "Tubi", "com.tubitv.ott": "Tubi", "com.sling": "Sling TV",
	"com.google.android.apps.tv.freeplay": "Freeplay", "com.google.android.youtube.tvunplugged": "YouTube TV",
	"com.google.android.youtube.tv": "YouTube", "com.google.android.youtube.tvmusic": "YouTube Music",
	"com.google.android.youtube.tvkids": "YouTube Kids", "com.google.android.play.games": "Play Games",
	"com.google.android.videos": "Google TV movies", "com.google.android.apps.photos": "Google Photos",
	"com.haystack.android": "Haystack News", "com.walmart.otto": "Walmart promotions",
	"com.instagram.airwave": "Instagram promotion", "com.fubo.firetv.screen": "Fubo",
	"com.espn.score_center": "ESPN", "com.discovery.discoveryplus.androidtv": "Discovery+",
	"com.vudu.air.DownloaderTablet": "Vudu", "com.xumo.xumo": "Xumo Play",
	"com.google.android.tvrecommendations":                "Home recommendations",
	"com.google.android.leanbacklauncher.recommendations": "Leanback recommendations",
}

type sweep struct {
	Default  []bloatPkg `json:"standard"`
	Optional []bloatPkg `json:"optional"`
	Other    []bloatPkg `json:"other"`
}

func classifySweep(info BoxInfo, on map[string]bool, keep map[string]bool) sweep {
	out := sweep{[]bloatPkg{}, []bloatPkg{}, []bloatPkg{}}
	candidates := map[string]bloatPkg{}
	for _, p := range info.Debloat {
		candidates[p.Package] = p
	}
	for pkg, label := range bundledMedia {
		if on[pkg] {
			candidates[pkg] = bloatPkg{Package: pkg, Label: label}
		}
	}
	for pkg, p := range candidates {
		if !on[pkg] || keep[pkg] || protectedDebloatPackage(pkg, info.Homes) {
			continue
		}
		p.Kind = "Remove for this user"
		if slices.Contains(info.UserApps, pkg) {
			p.Kind = "Disable for this user"
		}
		if bundledMedia[pkg] != "" {
			out.Default = append(out.Default, p)
			continue
		}
		switch pkg {
		case "com.google.android.apps.mediashell", "com.google.android.feedback", "com.android.printspooler", "com.google.android.apps.tv.search", "com.android.tv.feedbackconsent":
			out.Optional = append(out.Optional, p)
		case "com.android.adservices.api", "com.android.ondevicepersonalization.services", "com.android.federatedcompute.services", "com.google.android.apps.mediashell.ambient", "com.android.chrome", "com.google.android.apps.tv.dreamx", "com.google.android.backdrop", "com.google.android.tv.remote.service", "com.google.android.webview", "com.android.systemui", "com.google.android.inputmethod.latin", "com.google.android.tts", "com.google.android.marvin.talkback":
			continue
		default:
			p.Kind = "Keep · review on TV"
			out.Other = append(out.Other, p)
		}
	}
	for _, rows := range [][]bloatPkg{out.Default, out.Optional, out.Other} {
		sort.Slice(rows, func(i, j int) bool { return rows[i].Package < rows[j].Package })
	}
	return out
}
func sweepEnabled(a ADB) (map[string]bool, error) {
	user, e := a.sh("am", "get-current-user")
	if e != nil || user != "0" {
		return nil, errors.New("switch to the main TV profile before cleanup")
	}
	raw, e := a.sh("pm", "list", "packages", "-e", "--user", "0")
	if e != nil {
		return nil, errors.New("cannot read enabled apps")
	}
	on := map[string]bool{}
	for _, line := range strings.Split(raw, "\n") {
		if !strings.HasPrefix(line, "package:") {
			return nil, errors.New("incomplete package inventory")
		}
		on[strings.TrimSpace(strings.TrimPrefix(line, "package:"))] = true
	}
	if !on["android"] || !on["com.android.systemui"] {
		return nil, errors.New("cannot verify Android inventory")
	}
	return on, nil
}
func sweepKeep(ids []string, catalog []CatalogApp) (map[string]bool, error) {
	keep, seen := map[string]bool{}, map[string]bool{}
	queue := slices.Clone(ids)
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		if seen[id] {
			continue
		}
		seen[id] = true
		i := slices.IndexFunc(catalog, func(c CatalogApp) bool { return c.ID == id })
		if i < 0 || !catalog[i].Enabled || catalog[i].PackageName == "" {
			return nil, errors.New("app or dependency unavailable; check Apps")
		}
		keep[catalog[i].PackageName] = true
		queue = append(queue, catalog[i].DependsOn...)
	}
	return keep, nil
}
func checkSweep(plan sweep, remove []string) error {
	allowed := map[string]bool{}
	for _, p := range append(slices.Clone(plan.Default), plan.Optional...) {
		allowed[p.Package] = true
	}
	for _, pkg := range remove {
		if !allowed[pkg] {
			return errors.New("cleanup selection changed; inspect the TV again")
		}
		delete(allowed, pkg)
	}
	return nil
}
func finishSweep(a ADB, info BoxInfo, keep map[string]bool, remove []string, log logger) (string, error) {
	if adbDeviceSerial(a) != info.Serial {
		return "", errors.New("TV identity changed; cleanup cancelled")
	}
	current, e := inspect(a)
	if e != nil || current.Serial != info.Serial || len(current.Homes) == 0 {
		return "", errors.New("cannot verify Home fallback; cleanup cancelled")
	}
	on, e := sweepEnabled(a)
	if e != nil {
		return "", e
	}
	for pkg := range keep {
		if !on[pkg] {
			return "", errors.New("selected app or dependency not enabled; cleanup cancelled")
		}
	}
	plan := classifySweep(current, on, keep)
	if err := checkSweep(plan, remove); err != nil {
		return "", err
	}
	system, e := packages(a, "-s")
	if e != nil || !system["android"] {
		return "", errors.New("cannot verify system package list")
	}
	if len(remove) > 0 {
		if _, err := backup(a, current.Serial); err != nil {
			return "", errors.New("could not back up package state")
		}
	}
	for _, pkg := range remove {
		if system[pkg] {
			result, err := a.sh("pm", "uninstall", "-k", "--user", "0", pkg)
			if err == nil && strings.TrimSpace(result) == "Success" {
				log("Removed for main profile: %s", pkg)
				continue
			}
		}
		result, err := a.sh("pm", "disable-user", "--user", "0", pkg)
		if err != nil || packageCommandFailed(result) {
			log("Check on TV: %s", pkg)
		} else {
			log("Disabled for main profile: %s", pkg)
		}
	}
	after, e := inspect(a)
	if e != nil || after.Serial != info.Serial || len(after.Homes) == 0 {
		return "", errors.New("verify Home and remaining apps on the TV")
	}
	enabled, e := sweepEnabled(a)
	if e != nil {
		return "", e
	}
	for pkg := range keep {
		if !enabled[pkg] {
			return "", errors.New("required app disabled after cleanup")
		}
	}
	if !slices.ContainsFunc(after.Homes, func(p string) bool { return slices.Contains(current.Homes, p) && enabled[p] }) {
		return "", errors.New("check Android Home before handoff")
	}
	missed := 0
	for _, pkg := range remove {
		if enabled[pkg] {
			log("Still enabled: %s", pkg)
			missed++
		}
	}
	left := classifySweep(after, enabled, keep)
	for _, p := range append(left.Default, left.Other...) {
		log("Remaining app to review: %s", p.Package)
	}
	log("Cleanup verified: %d of %d inactive; %d optional services kept.", len(remove)-missed, len(remove), len(left.Optional))
	if missed > 0 {
		return "", fmt.Errorf("%d cleanup selections still enabled", missed)
	}
	if n := len(left.Default) + len(left.Other); n > 0 {
		return fmt.Sprintf("Apps verified · review %d", n), nil
	}
	return "Cleanup verified", nil
}
