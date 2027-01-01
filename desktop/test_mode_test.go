package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestTestModeKeepsDriveAndTelemetryLocal(t *testing.T) {
	root := t.TempDir()
	configDir := filepath.Join(root, "config")
	t.Setenv("REEL_STUDIO_TEST_MODE", "1")
	t.Setenv("MUSE_TV_CONFIG_DIR", configDir)
	client := NewGoogleDriveClient("", nil)
	if client.configPath != filepath.Join(configDir, "google_drive.json") {
		t.Fatalf("Drive config path = %q", client.configPath)
	}
	if _, ok := client.secrets.(*volatileDriveSecrets); !ok {
		t.Fatalf("Drive secrets use %T in test mode", client.secrets)
	}

	app := NewAppAt(filepath.Join(root, "studio"))
	app.testMode = true
	if _, ok := app.engine.aiSecrets.(*memorySecrets); !ok {
		t.Fatalf("AI secrets use %T in test mode", app.engine.aiSecrets)
	}
	settings, err := app.engine.SaveAISettings(AISettings{BaseURL: "https://api.example.test/v1", Model: "model"}, "isolated-key")
	if err != nil || !settings.HasKey {
		t.Fatalf("save test AI settings = %#v, %v", settings, err)
	}
	if app.GetTelemetryEnabled() {
		t.Fatal("test mode enabled telemetry")
	}
	if err := app.SetTelemetryEnabled(true); err != nil {
		t.Fatal(err)
	}
	app.emitTelemetry("app_open", nil)
	if _, err := os.Stat(filepath.Join(app.engine.store.Root(), telemetrySettingsFile)); !os.IsNotExist(err) {
		t.Fatalf("test mode wrote telemetry settings: %v", err)
	}
	if err := app.engine.ClearAIKey(); err != nil {
		t.Fatalf("clear in-memory AI key: %v", err)
	}
	if err := app.engine.store.Close(); err != nil {
		t.Fatal(err)
	}
}
