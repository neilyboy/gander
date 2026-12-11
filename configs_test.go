package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func withTestState(t *testing.T, s AppState) {
	t.Helper()
	old := dataDir
	dataDir = t.TempDir()
	t.Cleanup(func() { dataDir = old })
	if err := saveState(s); err != nil {
		t.Fatalf("save test state: %v", err)
	}
}

func TestConfigAdapterForFileUsesLongestExtension(t *testing.T) {
	s := defaultState()
	s.ConfigAdapters = []ConfigAdapter{
		{ID: "generic", Name: "Generic", AppID: "misc", Enabled: true, Extensions: []string{".zip"}},
		{ID: "special", Name: "Special", AppID: "special", Enabled: true, Extensions: []string{".config.zip"}},
	}
	withTestState(t, s)
	adapter, ok := configAdapterForFile("box.config.zip")
	if !ok || adapter.AppID != "special" {
		t.Fatalf("expected special adapter, got %#v", adapter)
	}
}

func TestConfigSearchDirsUnionAndSkipDisabled(t *testing.T) {
	s := defaultState()
	s.ConfigAdapters = []ConfigAdapter{
		{ID: "one", Name: "One", AppID: "one", Enabled: true, Extensions: []string{".one"}, SearchDirs: []string{"/sdcard/Download", "/sdcard/Documents"}},
		{ID: "two", Name: "Two", AppID: "two", Enabled: true, Extensions: []string{".two"}, SearchDirs: []string{"/sdcard/Download", "/sdcard/Download/Gander"}},
		{ID: "off", Name: "Off", AppID: "off", Enabled: false, Extensions: []string{".off"}, SearchDirs: []string{"/sdcard/Off"}},
	}
	withTestState(t, s)
	got := configSearchDirs()
	want := []string{"/sdcard/Download", "/sdcard/Documents", "/sdcard/Download/Gander"}
	if len(got) != len(want) {
		t.Fatalf("dirs mismatch: %#v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("dirs mismatch: %#v", got)
		}
	}
}

func TestValidateConfigAdapterConstrainsRemotePaths(t *testing.T) {
	adapter := ConfigAdapter{Name: "Bad", AppID: "bad", Enabled: true, Extensions: []string{"bad"}, RemoteDir: "/system/bin"}
	if err := validateConfigAdapter(&adapter); err == nil {
		t.Fatal("expected non-sdcard path to be rejected")
	}
	adapter = ConfigAdapter{Name: "Traversal", AppID: "traversal", Enabled: true, Extensions: []string{"bad"}, RemoteDir: "/sdcard/../system"}
	if err := validateConfigAdapter(&adapter); err == nil {
		t.Fatal("expected parent traversal path to be rejected")
	}
}

func TestArtifactPathAllowsLibraryFilesIndependentOfCaptureAdapters(t *testing.T) {
	withTestState(t, defaultState())
	if _, err := artifactPath("misc", "notes.txt"); err != nil {
		t.Fatalf("library artifact rejected: %v", err)
	}
}

func TestStateMigrationAddsExplicitIntegrationDefaultsOnce(t *testing.T) {
	s := AppState{StateVersion: 1, Catalog: []CatalogApp{{ID: "tumbletv", Name: "TumbleTV", Enabled: true}, {ID: "qlauncher", Name: "QLauncher", Enabled: true}}}
	s = normalizeState(s)
	var tumble, qlauncher CatalogApp
	for _, app := range s.Catalog {
		if app.ID == "tumbletv" {
			tumble = app
		}
		if app.ID == "qlauncher" {
			qlauncher = app
		}
	}
	if tumble.ConfigProtocol != "tumbletv-config" || tumble.ConfigActivity == "" || !tumble.ReplaceMismatch {
		t.Fatalf("TumbleTV integration was not migrated: %#v", tumble)
	}
	if qlauncher.SetupAutomation != "qlauncher" {
		t.Fatalf("QLauncher automation was not migrated: %#v", qlauncher)
	}
	for i := range s.Catalog {
		if s.Catalog[i].ID == "tumbletv" {
			s.Catalog[i].ConfigProtocol = ""
			s.Catalog[i].ConfigActivity = ""
		}
	}
	s = normalizeState(s)
	for _, app := range s.Catalog {
		if app.ID == "tumbletv" && app.ConfigProtocol != "" {
			t.Fatal("migration overwrote a user-disabled integration")
		}
	}
}

func TestLoadStateDoesNotMergeAdapterDefaultsIntoSavedEntries(t *testing.T) {
	old := dataDir
	dataDir = t.TempDir()
	t.Cleanup(func() { dataDir = old })
	raw := `{"stateVersion":2,"catalog":[],"configAdapters":[{"id":"custom","name":"Custom","appId":"custom","enabled":true,"extensions":[".cfg"],"searchDirs":["/sdcard/Download"]}]}`
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dataDir, "state.json"), []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	got := loadState().ConfigAdapters
	if len(got) != 1 {
		t.Fatalf("expected one saved adapter, got %#v", got)
	}
	if got[0].RemoteDir != "" || got[0].PackageMatch != "" || len(got[0].SearchDirs) != 1 || got[0].SearchDirs[0] != "/sdcard/Download" {
		t.Fatalf("stale default fields leaked into saved adapter: %#v", got[0])
	}
}

func TestLoadStateMigratesLegacyIntegrationsAndAdapters(t *testing.T) {
	old := dataDir
	dataDir = t.TempDir()
	t.Cleanup(func() { dataDir = old })
	raw := `{"stateVersion":1,"catalog":[{"id":"tumbletv","name":"TumbleTV","enabled":true},{"id":"qlauncher","name":"QLauncher","enabled":true}]}`
	if err := os.WriteFile(filepath.Join(dataDir, "state.json"), []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	s := loadState()
	if len(s.ConfigAdapters) != len(defaultConfigAdapters()) {
		t.Fatalf("default adapters missing: %#v", s.ConfigAdapters)
	}
	for _, app := range s.Catalog {
		if app.ID == "tumbletv" && (app.ConfigProtocol != "tumbletv-config" || app.ConfigActivity == "" || !app.ReplaceMismatch) {
			t.Fatalf("legacy TumbleTV integration not migrated: %#v", app)
		}
		if app.ID == "qlauncher" && app.SetupAutomation != "qlauncher" {
			t.Fatalf("legacy QLauncher automation not migrated: %#v", app)
		}
	}
}

func TestSaveArtifactDoesNotClobberTmpNamedLibraryFile(t *testing.T) {
	withTestState(t, defaultState())
	if err := os.MkdirAll(configsDir("misc"), 0o700); err != nil {
		t.Fatal(err)
	}
	existing := filepath.Join(configsDir("misc"), "settings.json.tmp")
	if err := os.WriteFile(existing, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := saveArtifact("misc", "settings.json", strings.NewReader("new")); err != nil {
		t.Fatalf("save artifact: %v", err)
	}
	raw, err := os.ReadFile(existing)
	if err != nil || string(raw) != "keep" {
		t.Fatalf("tmp-named artifact changed: %q %v", raw, err)
	}
}

func TestEmptyConfigAdapterListStaysEmpty(t *testing.T) {
	s := defaultState()
	s.ConfigAdapters = []ConfigAdapter{}
	withTestState(t, s)
	if got := loadState().ConfigAdapters; len(got) != 0 {
		t.Fatalf("empty adapter list was reseeded: %#v", got)
	}
}

func TestConfigAdapterForFileRespectsSearchDirectory(t *testing.T) {
	s := defaultState()
	s.ConfigAdapters = []ConfigAdapter{
		{ID: "download", Name: "Download", AppID: "downloadapp", Enabled: true, Extensions: []string{".foo"}, SearchDirs: []string{"/sdcard/Download"}},
		{ID: "documents", Name: "Documents", AppID: "documentsapp", Enabled: true, Extensions: []string{".bar"}, SearchDirs: []string{"/sdcard/Documents"}},
	}
	withTestState(t, s)
	if _, ok := configAdapterForFileInDir("backup.foo", "/sdcard/Documents"); ok {
		t.Fatal("adapter claimed a file outside its configured search directories")
	}
	adapter, ok := configAdapterForFileInDir("backup.foo", "/sdcard/Download")
	if !ok || adapter.AppID != "downloadapp" {
		t.Fatalf("configured directory adapter not selected: %#v %v", adapter, ok)
	}
}
