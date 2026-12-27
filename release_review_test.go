package main

import (
	"strings"
	"testing"
)

func TestReviewReleaseEvidence(t *testing.T) {
	a := CatalogApp{ID: "silo", Enabled: true, Repo: "Silo-Server/silo-android", PackageName: "org.siloserver.silo", AssetMatch: "tv", Prerelease: true}
	if !publicReleaseSource(a) {
		t.Fatal("missing built-in source")
	}
	for _, field := range []string{"repo", "direct", "disabled", "id"} {
		b := a
		switch field {
		case "repo":
			b.Repo = "other/repo"
		case "direct":
			b.DirectURL = "https://example.org"
		case "disabled":
			b.Enabled = false
		case "id":
			b.ID = "custom"
		}
		if publicReleaseSource(b) {
			t.Fatal(field)
		}
	}
	pin := strings.Repeat("b", 64)
	asset := func(name, hash string) ghAsset {
		return ghAsset{Name: name, URL: "https://github.com/" + a.Repo + "/releases/download/v1/" + name, Digest: hash}
	}
	tv := asset("tv.apk", "sha256:"+pin)
	other := asset("tv-arm.apk", "sha256:"+strings.Repeat("c", 64))
	for _, c := range []struct {
		files []ghAsset
		want  string
	}{
		{[]ghAsset{asset("phone.apk", "sha256:"+pin)}, "No matching APK"},
		{[]ghAsset{other, tv}, "Matches pin"},
		{[]ghAsset{other}, "Different file"},
		{[]ghAsset{asset("tv.apk", "")}, "No published checksum"},
		{[]ghAsset{other, asset("tv-x86.apk", "")}, "Review variants"},
	} {
		if got := compareRelease(a, pin, ghRelease{Tag: "v1", Prerelease: true, Assets: c.files}); got.Status != c.want {
			t.Fatal(got.Status)
		}
	}
}
