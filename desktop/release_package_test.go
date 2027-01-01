package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestReleasePackageRejectsTestMarker(t *testing.T) {
	pkg := t.TempDir()
	marker := filepath.Join(pkg, "muse-tv.app", "Contents", "Resources", testModeMarker)
	if err := os.MkdirAll(filepath.Dir(marker), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(marker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := exec.Command("bash", "scripts/check-release-package.sh", pkg).Run(); err == nil {
		t.Fatal("release package check accepted test marker")
	}
	if err := os.Remove(marker); err != nil {
		t.Fatal(err)
	}
	if err := exec.Command("bash", "scripts/check-release-package.sh", pkg).Run(); err != nil {
		t.Fatalf("release package without test marker rejected: %v", err)
	}
}
