package main

import "testing"

func TestCleanID(t *testing.T) {
	if got := cleanID("My App 1.2"); got != "my-app-1-2" {
		t.Fatalf("unexpected id %q", got)
	}
}

func TestMergeCatalogSeedsPreservesCustomApp(t *testing.T) {
	custom := CatalogApp{ID: "custom", Name: "Custom", Kind: "utility", Enabled: true}
	merged := mergeCatalogSeeds([]CatalogApp{custom})
	found := false
	for _, app := range merged {
		if app.ID == "custom" {
			found = true
		}
	}
	if !found {
		t.Fatal("custom app missing")
	}
	if len(merged) != len(seedCatalog())+1 {
		t.Fatalf("expected seeds plus custom app, got %d", len(merged))
	}
}

func TestUpsertBoxMatchesSerialAcrossEphemeralAndPersistentPorts(t *testing.T) {
	old := dataDir
	dataDir = t.TempDir()
	defer func() { dataDir = old }()

	if err := upsertBox(BoxRecord{ID: "192.0.2.20:37123", Address: "192.0.2.20:37123", Serial: "serial-1", Name: "Living Room", Group: "downstairs"}); err != nil {
		t.Fatal(err)
	}
	if err := upsertBox(BoxRecord{ID: "192.0.2.20:5555", Address: "192.0.2.20:5555", Serial: "serial-1", Model: "Test Box"}); err != nil {
		t.Fatal(err)
	}

	state := loadState()
	if len(state.Boxes) != 1 {
		t.Fatalf("expected one merged box, got %+v", state.Boxes)
	}
	box := state.Boxes[0]
	if box.Address != "192.0.2.20:5555" || box.ID != "192.0.2.20:5555" {
		t.Fatalf("box was not updated to persistent target: %+v", box)
	}
	if box.Name != "Living Room" || box.Group != "downstairs" {
		t.Fatalf("box metadata was not preserved: %+v", box)
	}
}

func TestSameBoxRecordKeepsDifferentSerialsDistinct(t *testing.T) {
	a := BoxRecord{Address: "192.0.2.20:37123", Serial: "serial-1"}
	b := BoxRecord{Address: "192.0.2.20:5555", Serial: "serial-2"}
	if sameBoxRecord(a, b) {
		t.Fatal("different serials behind one host must not merge")
	}
}

func TestSecretRoundTrip(t *testing.T) {
	old := dataDir
	dataDir = t.TempDir()
	defer func() { dataDir = old }()
	enc := encryptSecret("secret-value")
	if enc == "secret-value" {
		t.Fatal("secret was not encrypted")
	}
	if got := decryptSecret(enc); got != "secret-value" {
		t.Fatalf("round trip mismatch %q", got)
	}
}
