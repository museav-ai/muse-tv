package main

import (
	"archive/zip"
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
	if err := os.WriteFile(filepath.Join(pkg, "muse-tv.app", "Contents", "Info.plist"), []byte("plist"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(marker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(pkg, "muse-tv-1.0.0-darwin-arm64.zip")
	writeReleaseArchive(t, archive, "muse-tv.app/Contents/Resources/"+testModeMarker)
	if err := checkReleasePackage(pkg); err == nil {
		t.Fatal("release package check accepted app test marker")
	}
	if err := os.Remove(marker); err != nil {
		t.Fatal(err)
	}
	if err := checkReleasePackage(pkg); err == nil {
		t.Fatal("release package check accepted ZIP test marker")
	}
	writeReleaseArchive(t, archive, "muse-tv.app/Contents/Info.plist")
	if err := checkReleasePackage(pkg); err != nil {
		t.Fatalf("release package without test marker rejected: %v", err)
	}
}

func checkReleasePackage(pkg string) error {
	return exec.Command("bash", "scripts/check-release-package.sh", pkg).Run()
}

func writeReleaseArchive(t *testing.T, path, member string) {
	t.Helper()
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	writer := zip.NewWriter(file)
	entry, err := writer.Create(member)
	if err != nil {
		t.Fatal(err)
	}
	_, writeErr := entry.Write(nil)
	closeErr := writer.Close()
	fileErr := file.Close()
	if writeErr != nil || closeErr != nil || fileErr != nil {
		t.Fatalf("write release archive failed: %v, %v, %v", writeErr, closeErr, fileErr)
	}
}
