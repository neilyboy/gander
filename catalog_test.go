package main

import "testing"

func TestChooseAPKAssetPrefersABI(t *testing.T) {
	assets := []ghAsset{
		{Name: "app-armeabi-v7a-release.apk", URL: "32"},
		{Name: "app-arm64-v8a-release.apk", URL: "64"},
		{Name: "app-universal-release.apk", URL: "u"},
	}
	got := chooseAPKAsset(assets, "arm64-v8a", "")
	if got == nil || got.URL != "64" {
		t.Fatalf("expected arm64 asset, got %#v", got)
	}
}

func TestChooseAPKAssetPreferredMatch(t *testing.T) {
	assets := []ghAsset{
		{Name: "app-phone.apk", URL: "phone"},
		{Name: "app-universal.apk", URL: "universal"},
	}
	got := chooseAPKAsset(assets, "arm64-v8a", "phone")
	if got == nil || got.URL != "phone" {
		t.Fatalf("expected preferred substring match, got %#v", got)
	}
}

func TestChooseAPKAssetPreferredTVBuild(t *testing.T) {
	assets := []ghAsset{
		{Name: "silo-android-1.2.0-33.apk", URL: "phone"},
		{Name: "silo-android-tv-1.2.0-33.apk", URL: "tv"},
	}
	got := chooseAPKAsset(assets, "armeabi-v7a", "tv")
	if got == nil || got.URL != "tv" {
		t.Fatalf("expected TV asset, got %#v", got)
	}
}

func TestChooseAPKAssetZipFallback(t *testing.T) {
	got := chooseAPKAsset([]ghAsset{{Name: "bundle.zip", URL: "zip"}}, "arm64-v8a", "")
	if got == nil || got.URL != "zip" {
		t.Fatalf("expected zip fallback, got %#v", got)
	}
}

func TestParseInstalledVersionCode(t *testing.T) {
	dump := "  versionCode=220400067 minSdk=24 targetSdk=36\n  versionName=1.2.0"
	if got := parseInstalledVersionCode(dump); got != 220400067 {
		t.Fatalf("expected version code, got %d", got)
	}
}

func TestPackageListHas(t *testing.T) {
	out := "package:com.example.one\npackage:tv.vanilla.live\n"
	if !packageListHas(out, "tv.vanilla.live") {
		t.Fatal("expected exact package match")
	}
	if packageListHas(out, "tv.vanilla") {
		t.Fatal("prefix must not count as installed")
	}
}
