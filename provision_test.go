package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParsePackageBackupTracksDisabledPackages(t *testing.T) {
	backup := parsePackageBackup("# gander-package-backup-v1\n# enabled\npackage:com.enabled\n# disabled\npackage:com.disabled\n")
	if !backup.explicit || !backup.all["com.enabled"] || !backup.all["com.disabled"] {
		t.Fatalf("missing packages: %#v", backup)
	}
	if !backup.enabled["com.enabled"] {
		t.Fatal("enabled package was not marked enabled")
	}
	if backup.enabled["com.disabled"] {
		t.Fatal("disabled package was marked enabled")
	}
}

func TestParseLegacyPackageBackup(t *testing.T) {
	backup := parsePackageBackup("package:com.one\npackage:com.two\n")
	if backup.explicit || !backup.enabled["com.one"] || !backup.enabled["com.two"] {
		t.Fatalf("legacy backup did not retain enabled fallback: %#v", backup)
	}
}

func TestPackageBackupsUseOnlyVerifiedSerialIdentity(t *testing.T) {
	old := dataDir
	dataDir = t.TempDir()
	defer func() { dataDir = old }()
	if err := os.MkdirAll(backupDir(), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{
		"unknown-20261220-110000.packages.txt",
		"boot-42-20261220-110000.packages.txt",
		"192_0_2_20_5555-20261220-110000.packages.txt",
	} {
		if err := os.WriteFile(filepath.Join(backupDir(), name), []byte("package:com.example\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	got := packageBackups("boot-42")
	if len(got) != 1 || !strings.Contains(got[0], "boot-42-") {
		t.Fatalf("packageBackups() = %#v", got)
	}
	if got := packageBackups("unknown"); len(got) != 0 {
		t.Fatalf("placeholder serial must not select backups: %#v", got)
	}
	if got := packageBackups(""); len(got) != 0 {
		t.Fatalf("missing serial must not select backups: %#v", got)
	}
}

func TestPackageCommandFailed(t *testing.T) {
	if !packageCommandFailed("Failure [INSTALL_FAILED]") {
		t.Fatal("failure output was not detected")
	}
	if packageCommandFailed("Package com.example installed for user: 0") {
		t.Fatal("successful install-existing output was detected as failure")
	}
}

func TestDebloatCandidatesAreLiveAndConservative(t *testing.T) {
	all := map[string]bool{
		"com.example.user": true, "com.netflix.ninja": true, "com.factory.game": true,
		"com.android.vending": true, "com.android.tv.settings": true, "com.android.settings": true, "com.google.android.apps.tv.launcherx": true,
		"com.google.android.partnersetup": true, "com.onn.tv.setup.customization": true,
		"com.core.system": true,
	}
	user := map[string]bool{"com.example.user": true}
	launchable := map[string]bool{
		"com.example.user": true, "com.netflix.ninja": true, "com.factory.game": true,
		"com.android.vending": true, "com.android.tv.settings": true, "com.android.settings": true, "com.google.android.apps.tv.launcherx": true,
		"com.google.android.partnersetup": true, "com.onn.tv.setup.customization": true,
	}
	got := debloatCandidateList(all, user, launchable, []string{"com.google.android.apps.tv.launcherx"})
	seen := map[string]string{}
	for _, candidate := range got {
		seen[candidate.Package] = candidate.Kind
	}
	if seen["com.example.user"] != "Installed app" {
		t.Fatalf("user app missing or misclassified: %#v", got)
	}
	if seen["com.netflix.ninja"] != "Curated factory bloat" || seen["com.factory.game"] != "Launchable system app" {
		t.Fatalf("factory candidates missing or misclassified: %#v", got)
	}
	for _, blocked := range []string{"com.android.vending", "com.android.tv.settings", "com.android.settings", "com.google.android.apps.tv.launcherx", "com.google.android.partnersetup", "com.onn.tv.setup.customization", "com.core.system"} {
		if seen[blocked] != "" {
			t.Fatalf("protected/nonessential package %s was offered: %#v", blocked, got)
		}
	}
}
