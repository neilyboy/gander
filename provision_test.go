package main

import "testing"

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

func TestPackageCommandFailed(t *testing.T) {
	if !packageCommandFailed("Failure [INSTALL_FAILED]") {
		t.Fatal("failure output was not detected")
	}
	if packageCommandFailed("Package com.example installed for user: 0") {
		t.Fatal("successful install-existing output was detected as failure")
	}
}
