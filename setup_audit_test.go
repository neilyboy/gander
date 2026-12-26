package main

import (
	"slices"
	"testing"
)

func TestFactoryEligibility(t *testing.T) {
	enabled := map[string]int64{"android": 34, "com.netflix.ninja": 1, "com.google.android.youtube.tv": 2, "com.google.android.play.games": 3, "com.google.android.apps.mediashell": 1, "com.android.vending": 1, "com.hulu.livingroomplus": 1}
	system := map[string]bool{"com.netflix.ninja": true, "com.google.android.youtube.tv": true, "com.google.android.apps.mediashell": true, "com.android.vending": true}
	list, review := extraPlan(enabled, system, map[string]bool{"com.google.android.youtube.tv": true})
	if !slices.Equal(list, []string{"com.netflix.ninja"}) || !slices.Contains(review, "Hulu") || !slices.Contains(review, "Google Play Games") {
		t.Fatal(list, review)
	}
	if reviewedExtras(list, []string{}) || reviewedExtras(list, []string{"Stock YouTube"}) || !reviewedExtras(list, []string{"Netflix"}) {
		t.Fatal("review did not bind actions")
	}
	delete(enabled, "com.netflix.ninja")
	if left, _ := extraPlan(enabled, system, map[string]bool{"com.google.android.youtube.tv": true}); len(left) != 0 {
		t.Fatal("cleanup not idempotent")
	}
}
func TestAuditInventory(t *testing.T) {
	good := "package:android versionCode:34\r\npackage:example.app versionCode:123"
	v, e := enabledVersions(good)
	if e != nil || v["example.app"] != 123 {
		t.Fatal(v, e)
	}
	for _, bad := range []string{"", "Permission Denial", "package:example.app versionCode:1", good + "\nError", "package:android versionCode:bad"} {
		if _, e := enabledVersions(bad); e == nil {
			t.Fatal("accepted incomplete inventory")
		}
	}
	if (setupRequest{Address: "example.test", Cleanup: true, PlayerOnly: &sceneUpdate{Theme: defaultSlate()}}).check() == nil {
		t.Fatal("mixed player and cleanup")
	}
}
func TestHomeRouteMatch(t *testing.T) {
	const pkg = "example.launcher"
	if !hasHomeOverride(pkg, "other/.Reader:example.launcher/example.launcher.system.QLAccessibilityService") || !hasHomeOverride(pkg, "example.launcher/.system.QLAccessibilityService") || hasHomeOverride(pkg, "other.example.launcher/.system.QLAccessibilityService") || hasHomeOverride(pkg, "example.launcher/.Reader") {
		t.Fatal("must match the exact launcher service")
	}
}
