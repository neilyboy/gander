package main

import (
	"slices"
	"strings"
	"testing"
)

func TestStorageReadiness(t *testing.T) {
	const user = "UserInfo{0:Test:13}"
	const awake = "mWakefulness=Awake"
	if storageReadiness(user, "0", awake, matchLauncher) != "" {
		t.Fatal("idle TV blocked")
	}
	for _, msg := range []string{storageReadiness(user+user, "0", awake, matchLauncher), storageReadiness(user, "10", awake, matchLauncher), storageReadiness(user, "0", "mWakefulness=Dreaming", matchLauncher), storageReadiness(user, "0", awake, "other"), storageReadiness(user, "0", "", matchLauncher)} {
		if msg == "" {
			t.Fatal("expected hold")
		}
	}
}

func TestReviewedStorage(t *testing.T) {
	const raw = "package:/system/framework/base.apk=android\npackage:/data/app/a==/base.apk=" + matchLauncher + "\npackage:/product/app/n.apk=com.netflix.ninja\npackage:/data/app/b==/base.apk=com.tubitv\npackage:/data/app/c/base.apk=com.disney.disneyplus"
	b := BoxRecord{Serial: "fixture", Address: "192.0.2.5", Name: "Test"}
	scan := func(input string) (*storageReview, error) {
		return storageSnapshot(input, map[string]bool{"com.netflix.ninja": true}, map[string]bool{"com.disney.disneyplus": true}, []string{matchLauncher}, b)
	}
	r, e := scan(raw)
	if e != nil || !slices.Equal(r.Apps, []string{"com.netflix.ninja", "com.tubitv"}) || !slices.Equal(r.Disabled, []string{"com.netflix.ninja"}) || !slices.Equal(r.Writable, []string{"com.tubitv"}) {
		t.Fatal(r, e)
	}
	c := storageChoice{Address: b.Address, Stamp: r.Stamp, Apps: []string{"com.tubitv"}}
	if !c.matches(r) {
		t.Fatal("reviewed subset rejected")
	}
	changed, _ := scan(strings.Replace(raw, "b==", "different==", 1))
	if c.matches(changed) {
		t.Fatal("replacement app accepted")
	}
	b.Serial = "other"
	changed, _ = scan(raw)
	if c.matches(changed) {
		t.Fatal("replacement TV accepted")
	}
	c.Apps = []string{"com.disney.disneyplus"}
	if c.matches(r) {
		t.Fatal("saved app accepted")
	}
	if _, e = scan("incomplete"); e == nil {
		t.Fatal("invalid inventory accepted")
	}
}
