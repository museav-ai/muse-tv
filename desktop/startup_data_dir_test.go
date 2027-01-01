package main

import (
	"path/filepath"
	"testing"
)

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
