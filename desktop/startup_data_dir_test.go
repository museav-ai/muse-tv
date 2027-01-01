package main

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestTestModeMarkerAndIsolation(t *testing.T) {
	app := t.TempDir()
	executable := filepath.Join(app, "Contents", "MacOS", "muse-tv")
	marker := filepath.Join(app, "Contents", "Resources", testModeMarker)
	if err := os.MkdirAll(filepath.Dir(marker), 0o700); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "darwin" {
		if testModeEnabled(executable, nil) {
			t.Fatal("missing marker enabled test mode")
		}
		if err := os.WriteFile(marker, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		if !testModeEnabled(executable, nil) {
			t.Fatal("bundle marker did not enable test mode")
		}
		if enabled, _, err := resolveStartupDataDir(executable, nil); !enabled || err == nil {
			t.Fatalf("marker without data dir = enabled %v, err %v", enabled, err)
		}
		isolated := filepath.Join(t.TempDir(), "isolated")
		if enabled, got, err := resolveStartupDataDir(executable, []string{"REEL_STUDIO_TEST_MODE=1", "REEL_STUDIO_DATA_DIR=" + isolated}); !enabled || err != nil || got != isolated {
			t.Fatalf("marker with data dir = enabled %v, root %q, err %v", enabled, got, err)
		}
	}
	if !testModeEnabled(executable, []string{"REEL_STUDIO_TEST_MODE=1"}) {
		t.Fatal("environment entry did not enable test mode")
	}
	if enabled, _, err := resolveStartupDataDir(executable, []string{"REEL_STUDIO_TEST_MODE=1"}); !enabled || err == nil {
		t.Fatalf("test mode without data dir = enabled %v, err %v", enabled, err)
	}
	envRoot := filepath.Join(t.TempDir(), "isolated")
	if enabled, got, err := resolveStartupDataDir(executable, []string{"REEL_STUDIO_TEST_MODE=1", "REEL_STUDIO_DATA_DIR=" + envRoot}); !enabled || err != nil || got != envRoot {
		t.Fatalf("environment test mode = enabled %v, root %q, err %v", enabled, got, err)
	}

	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	defaultRoot := filepath.Join(home, ".reel-kit", "studio-desktop")
	for _, root := range []string{defaultRoot, filepath.Join(defaultRoot, "nested")} {
		if _, err := startupStudioRoot("1", root); err == nil {
			t.Fatalf("accepted default or child data root %q", root)
		}
	}
	if err := os.MkdirAll(filepath.Dir(defaultRoot), 0o700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(home, "default-link")
	if err := os.Symlink(filepath.Dir(defaultRoot), link); err != nil {
		t.Fatal(err)
	}
	if _, err := startupStudioRoot("1", filepath.Join(link, filepath.Base(defaultRoot), "nested")); err == nil {
		t.Fatal("accepted symlink into the default workspace")
	}
	if runtime.GOOS == "darwin" {
		caseVariant := filepath.Join(home, ".Reel-Kit", "Studio-Desktop", "nested")
		if _, err := startupStudioRoot("1", caseVariant); err == nil {
			t.Fatal("accepted case-variant path inside the default workspace")
		}
	}
}

func TestStartupStudioRoot(t *testing.T) {
	root := filepath.Join(t.TempDir(), "isolated")
	got, err := startupStudioRoot("1", root)
	if err != nil || got != root {
		t.Fatalf("test mode root = %q, %v", got, err)
	}

	for _, configured := range []string{"", "relative/path"} {
		if _, err := startupStudioRoot("1", configured); err == nil {
			t.Fatalf("test mode accepted data dir %q", configured)
		}
	}
	if _, err := startupStudioRoot("true", root); err == nil {
		t.Fatal("test mode accepted an unsupported value")
	}

	got, err = startupStudioRoot("", root)
	if err != nil || got != root {
		t.Fatalf("normal mode root = %q, %v", got, err)
	}

	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	got, err = startupStudioRoot("", "")
	want := filepath.Join(home, ".reel-kit", "studio-desktop")
	if err != nil || got != want {
		t.Fatalf("normal mode default root = %q, want %q: %v", got, want, err)
	}
}

func TestNewEngineAtUsesConfiguredStudioRoot(t *testing.T) {
	root := filepath.Join(t.TempDir(), "isolated")
	e := NewEngineAt(root)
	if e.store == nil {
		t.Fatal(e.note)
	}
	if got := e.store.Root(); got != root {
		t.Fatalf("store root = %q, want %q", got, root)
	}
	if err := e.store.Close(); err != nil {
		t.Fatal(err)
	}
}
