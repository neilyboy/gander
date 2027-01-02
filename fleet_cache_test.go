package main

import (
	"os"
	"testing"
)

func TestFleetCacheKeepsOnlyRegisteredTVs(t *testing.T) {
	old := dataDir
	dataDir = t.TempDir()
	defer func() { dataDir = old }()
	if got := lastFleetDetails([]string{"192.0.2.10:5555"}); len(got) != 0 {
		t.Fatalf("empty cache returned %d rows", len(got))
	}
	rememberFleetDetails([]fleetBoxDetails{
		{IP: "192.0.2.10:5555", Online: true, CheckedAt: 1700000000000},
		{IP: "192.0.2.11:5555", Online: false, CheckedAt: 1700000000000},
	})
	info, err := os.Stat(fleetCachePath())
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("cache file: %v %v", info, err)
	}
	got := lastFleetDetails([]string{"192.0.2.10:5555"})
	if len(got) != 1 || got[0].IP != "192.0.2.10:5555" || !got[0].Online || got[0].CheckedAt != 1700000000000 {
		t.Fatalf("unexpected rows: %+v", got)
	}
	rememberFleetDetails(nil)
	if len(lastFleetDetails([]string{"192.0.2.10:5555"})) != 1 {
		t.Fatal("an empty check erased the last known status")
	}
}

func TestSuiteLinksAcceptOnlyPlainWebAddresses(t *testing.T) {
	withLogin := "creds=http://" + "user:pass" + "@server.example/"
	got := suiteLinks(" Dashboard = http://server.example/ ,Renewals=https://server.example:8010/,bad=javascript:alert(1)," + withLogin + ",=http://server.example/,nourl,file=file:///etc/passwd")
	if len(got) != 2 || got[0] != (suiteLink{"Dashboard", "http://server.example/"}) || got[1].Name != "Renewals" {
		t.Fatalf("unexpected links: %+v", got)
	}
	if len(suiteLinks("")) != 0 {
		t.Fatal("no links expected when unset")
	}
}
