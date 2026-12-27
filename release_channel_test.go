package main

import (
	"errors"
	"testing"
	"time"
)

func TestPrereleaseUsesPublicationOrderAcrossPages(t *testing.T) {
	old := ghRelease{Tag: "v1-rc.8", Prerelease: true, Published: time.Unix(8, 0)}
	next := ghRelease{Tag: "v1-rc.10", Prerelease: true, Published: time.Unix(10, 0)}
	draft := ghRelease{Draft: true, Prerelease: true, Published: time.Unix(11, 0)}
	stable := ghRelease{Published: time.Unix(12, 0)}
	for _, page := range [][]ghRelease{{old, next}, {next, old}} {
		best := newestCandidate(ghRelease{}, page)
		if newestCandidate(best, []ghRelease{draft, stable, old}).Tag != next.Tag || newestCandidate(old, []ghRelease{next}).Tag != next.Tag {
			t.Fatal("candidate must be the newest published prerelease")
		}
	}
}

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
