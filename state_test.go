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
