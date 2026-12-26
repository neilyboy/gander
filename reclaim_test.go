package main

import (
	"slices"
	"testing"
)

func TestRollbackEvidence(t *testing.T) {
	if !factoryPaths([]string{"/product/app/base.apk", "/product/app/split.apk"}) {
		t.Fatal("factory image not recognized")
	}
	for _, paths := range [][]string{nil, {"/data/app/base.apk"}, {"/product/app/base.apk", "/data/app/split.apk"}, {"/other/app.apk"}} {
		if factoryPaths(paths) {
			t.Fatal(paths)
		}
	}
}

func TestRemovalScope(t *testing.T) {
	for _, bad := range [][]string{nil, {"com.android.vending"}, {"com.tubitv", "com.tubitv"}, {matchLauncher}, {"com.netflix.ninja", "unknown"}} {
		if validReclaim(bad) {
			t.Fatal(bad)
		}
	}
	ids := []string{"com.netflix.ninja", "com.netflix.tokenmanager", "com.tubitv", "com.disney.disneyplus"}
	installed := map[string]bool{"android": true, matchLauncher: true}
	for _, id := range ids {
		installed[id] = true
	}
	keep := map[string]bool{ids[0]: true}
	homes := []string{matchLauncher, ids[3]}
	got, err := reclaimCandidates(ids, installed, keep, homes)
	if err != nil || !slices.Equal(got, ids[2:3]) {
		t.Fatal(got, err)
	}
	delete(installed, ids[2])
	if got, err = reclaimCandidates(ids, installed, keep, homes); err != nil || len(got) > 0 {
		t.Fatal(got, err)
	}
	if _, err = reclaimCandidates(ids, installed, keep, nil); err == nil {
		t.Fatal("missing Home inventory")
	}
	r := setupRequest{Address: "example", Reclaim: ids}
	if r.check() == nil {
		t.Fatal("implicit cleanup")
	}
	r.Cleanup = true
	if e := r.check(); e != nil {
		t.Fatal(e)
	}
	r.Reboot = true
	if r.check() == nil {
		t.Fatal("unexpected restart")
	}
}
