package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

func TestBuildTelemetryPayloadUsesOnlyRegisteredSafeFields(t *testing.T) {
	t.Setenv("CS_TELEMETRY_PROBE", "")

	payload, err := buildTelemetryPayload("feature_used", map[string]string{"feature": "image_generate"})
	if err != nil {
		t.Fatal(err)
	}
	if payload["project"] != "muse-tv" || payload["event"] != "feature_used" {
		t.Fatalf("unexpected event envelope: %#v", payload)
	}
	if payload["event_id"] == "" {
		t.Fatalf("missing event id: %#v", payload)
	}
	if _, ok := payload["is_probe"]; ok {
		t.Fatalf("normal event unexpectedly has is_probe: %#v", payload)
	}
	properties, ok := payload["properties"].(map[string]string)
	if !ok || len(properties) != 1 || properties["feature"] != "image_generate" {
		t.Fatalf("unexpected properties: %#v", payload["properties"])
	}

	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{"email", "account", "filename", "content", "reason_text", "device_id"} {
		if containsJSONKey(raw, forbidden) {
			t.Fatalf("payload contains forbidden key %q: %s", forbidden, raw)
		}
	}
}

func TestBuildTelemetryPayloadProbeOnlyWhenRequested(t *testing.T) {
	t.Setenv("CS_TELEMETRY_PROBE", "1")
	payload, err := buildTelemetryPayload("app_open", nil)
	if err != nil {
		t.Fatal(err)
	}
	if payload["is_probe"] != true {
		t.Fatalf("probe event missing top-level is_probe: %#v", payload)
	}
}

func TestBuildTelemetryPayloadRejectsUnknownEnums(t *testing.T) {
	t.Setenv("CS_TELEMETRY_PROBE", "")
	for _, properties := range []map[string]string{
		{"feature": "user supplied value"},
		{"feature": "image_generate", "reason": "raw error text"},
	} {
		if _, err := buildTelemetryPayload("feature_failed", properties); err == nil {
			t.Fatalf("accepted unregistered telemetry values: %#v", properties)
		}
	}
}

func TestTelemetryFeatureAndReasonClassifiersStayCoarse(t *testing.T) {
	for kind, want := range map[string]string{
		"storyboard": "storyboard_generate", "line-images": "image_generate", "text-shot": "image_generate",
		"character-video": "shot_generate", "product-shot": "shot_generate", "episode": "video_compose",
		"product-film": "video_compose", "unknown": "",
	} {
		if got := featureForJobKind(kind); got != want {
			t.Errorf("featureForJobKind(%q) = %q, want %q", kind, got, want)
		}
	}
	for message, want := range map[string]string{
		"HTTP 403 forbidden": "auth", "额度不足": "quota", "invalid input": "invalid_input", "something broke": "unknown",
	} {
		if got := classifyTelemetryFailure(fmt.Errorf("%s", message)); got != want {
			t.Errorf("classifyTelemetryFailure(%q) = %q, want %q", message, got, want)
		}
	}
}

func TestTelemetryPreferencePersistsAndDoNotTrackWins(t *testing.T) {
	root := t.TempDir()
	t.Setenv("DO_NOT_TRACK", "")
	if enabled, err := readTelemetryEnabled(root); err != nil || !enabled {
		t.Fatalf("default telemetry state = %t, %v; want enabled", enabled, err)
	}
	if err := writeTelemetryEnabled(root, false); err != nil {
		t.Fatal(err)
	}
	if enabled, err := readTelemetryEnabled(root); err != nil || enabled {
		t.Fatalf("saved telemetry state = %t, %v; want disabled", enabled, err)
	}
	if _, err := os.Stat(filepath.Join(root, telemetrySettingsFile)); err != nil {
		t.Fatalf("setting was not persisted: %v", err)
	}
	t.Setenv("DO_NOT_TRACK", "1")
	if enabled, err := telemetryEnabled(root); err != nil || enabled {
		t.Fatalf("DO_NOT_TRACK did not disable telemetry: %t, %v", enabled, err)
	}
}

func TestFeedbackPayloadMarksProbeWithoutChangingNormalPayload(t *testing.T) {
	app := &App{}
	t.Setenv("CS_TELEMETRY_PROBE", "")
	normal := app.buildFeedbackPayload("bug", "title", "body", "")
	if _, ok := normal["is_probe"]; ok {
		t.Fatalf("normal feedback unexpectedly has is_probe: %#v", normal)
	}
	t.Setenv("CS_TELEMETRY_PROBE", "1")
	probe := app.buildFeedbackPayload("bug", "title", "body", "")
	if probe["is_probe"] != true {
		t.Fatalf("probe feedback missing is_probe: %#v", probe)
	}
	if probe["app_version"] != museTVVersion {
		t.Fatalf("feedback app version = %#v, want %q", probe["app_version"], museTVVersion)
	}
}

func TestSendTelemetryMakesOneBestEffortRequest(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer server.Close()

	ctx, cancel := context.WithTimeout(context.Background(), telemetryTimeout)
	defer cancel()
	sendTelemetry(ctx, server.URL, map[string]any{"project": "muse-tv", "event": "app_open"})
	time.Sleep(20 * time.Millisecond)
	if requests.Load() != 1 {
		t.Fatalf("best-effort telemetry made %d requests, want exactly one", requests.Load())
	}
}

func TestSubmitFeedbackReturnsReceiptAndSendsProbe(t *testing.T) {
	t.Setenv("CS_TELEMETRY_PROBE", "1")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/feedback/submit" {
			t.Errorf("unexpected feedback request: %s %s", r.Method, r.URL.Path)
		}
		var payload map[string]any
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Error(err)
		}
		if payload["is_probe"] != true || payload["app_version"] != museTVVersion {
			t.Errorf("feedback probe or version missing: %#v", payload)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"item":{"seq":1234}}`)
	}))
	defer server.Close()
	previous := museTVFeedback
	museTVFeedback = server.URL + "/v1/feedback/submit"
	defer func() { museTVFeedback = previous }()

	out, err := (&App{}).SubmitFeedback("bug", "[probe] UI submit", "test body", "")
	if err != nil {
		t.Fatal(err)
	}
	if out["item"].(map[string]any)["seq"] != float64(1234) {
		t.Fatalf("feedback receipt missing: %#v", out)
	}
}

func containsJSONKey(raw []byte, key string) bool {
	var value any
	if err := json.Unmarshal(raw, &value); err != nil {
		return false
	}
	return jsonContainsKey(value, key)
}

func jsonContainsKey(value any, key string) bool {
	switch typed := value.(type) {
	case map[string]any:
		for current, child := range typed {
			if current == key || jsonContainsKey(child, key) {
				return true
			}
		}
	case []any:
		for _, child := range typed {
			if jsonContainsKey(child, key) {
				return true
			}
		}
	}
	return false
}
