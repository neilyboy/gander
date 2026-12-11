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

func TestChooseAPKAssetZipFallback(t *testing.T) {
	got := chooseAPKAsset([]ghAsset{{Name: "bundle.zip", URL: "zip"}}, "arm64-v8a", "")
	if got == nil || got.URL != "zip" {
		t.Fatalf("expected zip fallback, got %#v", got)
	}
}
