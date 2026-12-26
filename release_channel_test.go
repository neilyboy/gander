package main

import (
	"errors"
	"testing"
)

func TestStableChannelNeverFallsBackToCandidate(t *testing.T) {
	good := ghRelease{Tag: "v1.2.3", Assets: []ghAsset{{Name: "player.apk"}}}
	if _, err := stableRelease(good, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := stableRelease(good, errors.New("lookup failed")); err == nil {
		t.Fatal("ignored failed lookup")
	}
	for _, change := range []func(*ghRelease){
		func(r *ghRelease) { r.Draft = true },
		func(r *ghRelease) { r.Prerelease = true },
		func(r *ghRelease) { r.Tag = "v1.2.4-rc.1" },
		func(r *ghRelease) { r.Assets = nil },
		func(r *ghRelease) { r.Tag = "" },
	} {
		r := good
		change(&r)
		if got, err := stableRelease(r, nil); err == nil || len(got.Assets) > 0 {
			t.Fatal("unsafe release returned")
		}
	}
}
