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
	if sameBoxRecord(BoxRecord{Address: "192.0.2.20:37123"}, BoxRecord{Address: "192.0.2.20:5555"}) {
		t.Fatal("host-only matches without verified serials must not merge")
	}
}

func TestUpsertBoxCollapsesSerialDuplicates(t *testing.T) {
	old := dataDir
	dataDir = t.TempDir()
	defer func() { dataDir = old }()

	if err := mutateState(func(s *AppState) error {
		s.Boxes = append(s.Boxes,
			BoxRecord{ID: "192.0.2.20:37123", Address: "192.0.2.20:37123", Serial: "serial-1", Name: "Living Room", AddedAt: 20},
			BoxRecord{ID: "192.0.2.20:5555", Address: "192.0.2.20:5555", Serial: "serial-1", Group: "downstairs", AddedAt: 10},
		)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := upsertBox(BoxRecord{ID: "192.0.2.20:5555", Address: "192.0.2.20:5555", Serial: "serial-1", Model: "Test Box"}); err != nil {
		t.Fatal(err)
	}

	state := loadState()
	if len(state.Boxes) != 1 {
		t.Fatalf("expected serial duplicates to collapse, got %+v", state.Boxes)
	}
	box := state.Boxes[0]
	if box.Name != "Living Room" || box.Group != "downstairs" || box.AddedAt != 10 {
		t.Fatalf("collapsed box lost metadata: %+v", box)
	}
}

func TestUpsertBoxRejectsDifferentSerialAtExactTarget(t *testing.T) {
	old := dataDir
	dataDir = t.TempDir()
	defer func() { dataDir = old }()

	if err := upsertBox(BoxRecord{ID: "192.0.2.20:5555", Address: "192.0.2.20:5555", Serial: "serial-a", Name: "Bedroom"}); err != nil {
		t.Fatal(err)
	}
	if err := upsertBox(BoxRecord{ID: "192.0.2.20:37123", Address: "192.0.2.20:37123", Serial: "serial-b", Name: "Living Room"}); err != nil {
		t.Fatal(err)
	}
	err := upsertBox(BoxRecord{ID: "192.0.2.20:5555", Address: "192.0.2.20:5555", Serial: "serial-b", Name: "Living Room"})
	if err == nil {
		t.Fatal("expected exact-target serial conflict to reject upsert")
	}

	state := loadState()
	if len(state.Boxes) != 2 || state.Boxes[0].Serial != "serial-a" || state.Boxes[1].Serial != "serial-b" {
		t.Fatalf("conflicting upsert mutated state: %+v", state.Boxes)
	}
}

func TestUpsertBoxRejectsMissingSerialWhenSavedHasIdentity(t *testing.T) {
	old := dataDir
	dataDir = t.TempDir()
	defer func() { dataDir = old }()

	if err := upsertBox(BoxRecord{ID: "192.0.2.20:5555", Address: "192.0.2.20:5555", Serial: "serial-a"}); err != nil {
		t.Fatal(err)
	}
	if err := upsertBox(BoxRecord{ID: "192.0.2.20:5555", Address: "192.0.2.20:5555"}); err == nil {
		t.Fatal("expected missing device serial to reject replacement of an identified box")
	}
	if got := loadState().Boxes[0].Serial; got != "serial-a" {
		t.Fatalf("missing-serial upsert mutated identity to %q", got)
	}
}

func TestNormalizeStateTreatsUnknownSerialAsMissing(t *testing.T) {
	if got := normalizedSerial("unknown"); got != "" {
		t.Fatalf("normalizedSerial(unknown) = %q", got)
	}
	state := normalizeState(AppState{Boxes: []BoxRecord{{Serial: "unknown"}}})
	if state.Boxes[0].Serial != "" {
		t.Fatalf("placeholder serial was not cleared: %+v", state.Boxes[0])
	}
}

func TestRetargetBoxRecordUpdatesExactSourceOnly(t *testing.T) {
	old := dataDir
	dataDir = t.TempDir()
	defer func() { dataDir = old }()

	if err := upsertBox(BoxRecord{ID: "192.0.2.20:5555", Address: "192.0.2.20:5555", Serial: "serial-a", Name: "Bedroom"}); err != nil {
		t.Fatal(err)
	}
	if err := upsertBox(BoxRecord{ID: "192.0.2.20:37123", Address: "192.0.2.20:37123", Serial: "serial-b", Name: "Living Room"}); err != nil {
		t.Fatal(err)
	}
	if err := retargetBoxRecord("192.0.2.20:37123", "192.0.2.20:15555"); err != nil {
		t.Fatal(err)
	}

	state := loadState()
	if len(state.Boxes) != 2 {
		t.Fatalf("expected two distinct boxes, got %+v", state.Boxes)
	}
	if state.Boxes[0].Address != "192.0.2.20:5555" || state.Boxes[0].Name != "Bedroom" {
		t.Fatalf("unrelated first box was overwritten: %+v", state.Boxes[0])
	}
	if state.Boxes[1].Address != "192.0.2.20:15555" || state.Boxes[1].Name != "Living Room" {
		t.Fatalf("source box was not retargeted: %+v", state.Boxes[1])
	}
}

func TestRetargetBoxRecordRejectsUnverifiedDestinationConflict(t *testing.T) {
	old := dataDir
	dataDir = t.TempDir()
	defer func() { dataDir = old }()

	if err := upsertBox(BoxRecord{ID: "192.0.2.20:5555", Address: "192.0.2.20:5555", Serial: "serial-a", Name: "Bedroom"}); err != nil {
		t.Fatal(err)
	}
	if err := upsertBox(BoxRecord{ID: "192.0.2.20:37123", Address: "192.0.2.20:37123", Serial: "serial-b", Name: "Living Room"}); err != nil {
		t.Fatal(err)
	}
	if err := retargetBoxRecord("192.0.2.20:37123", "192.0.2.20:5555"); err == nil {
		t.Fatal("expected conflicting destination serial to reject retarget")
	}

	state := loadState()
	if state.Boxes[0].Address != "192.0.2.20:5555" || state.Boxes[1].Address != "192.0.2.20:37123" {
		t.Fatalf("conflicting retarget mutated state: %+v", state.Boxes)
	}
}

func TestRetargetBoxRecordMergesVerifiedDuplicate(t *testing.T) {
	old := dataDir
	dataDir = t.TempDir()
	defer func() { dataDir = old }()

	if err := upsertBox(BoxRecord{ID: "192.0.2.20:37123", Address: "192.0.2.20:37123", Serial: "serial-1", Name: "Living Room", AddedAt: 20}); err != nil {
		t.Fatal(err)
	}
	if err := mutateState(func(s *AppState) error {
		s.Boxes = append(s.Boxes, BoxRecord{ID: "192.0.2.20:5555", Address: "192.0.2.20:5555", Serial: "serial-1", Group: "downstairs", Notes: "duplicate cleanup", AddedAt: 10})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := retargetBoxRecord("192.0.2.20:37123", "192.0.2.20:5555"); err != nil {
		t.Fatal(err)
	}

	state := loadState()
	if len(state.Boxes) != 1 {
		t.Fatalf("expected verified duplicates to merge, got %+v", state.Boxes)
	}
	box := state.Boxes[0]
	if box.Name != "Living Room" || box.Group != "downstairs" || box.Notes != "duplicate cleanup" || box.AddedAt != 10 {
		t.Fatalf("merged box lost metadata: %+v", box)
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
