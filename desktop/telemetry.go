package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
)

const (
	telemetrySettingsFile = "telemetry-settings.json"
	telemetryTimeout      = 5 * time.Second
	featureStoryboard     = "storyboard_generate"
	featureImageGenerate  = "image_generate"
	featureShotGenerate   = "shot_generate"
	featureVideoCompose   = "video_compose"
	featureVideoExport    = "video_export"
)

var museTVAnalyticsEndpoint = "https://api.webkubor.online/v1/analytics/events"
var telemetryRequestID atomic.Uint64

type telemetrySettings struct {
	Enabled bool `json:"enabled"`
}

func buildTelemetryPayload(event string, properties map[string]string) (map[string]any, error) {
	clean := map[string]string{}
	switch event {
	case "app_open":
		if len(properties) != 0 {
			return nil, fmt.Errorf("app_open 不接受事件属性")
		}
	case "feature_used":
		feature := properties["feature"]
		if !validTelemetryFeature(feature) || len(properties) != 1 {
			return nil, fmt.Errorf("feature_used 功能值无效")
		}
		clean["feature"] = feature
	case "feature_failed":
		feature, reason := properties["feature"], properties["reason"]
		if !validTelemetryFeature(feature) || !validTelemetryReason(reason) || len(properties) != 2 {
			return nil, fmt.Errorf("feature_failed 功能或原因值无效")
		}
		clean["feature"] = feature
		clean["reason"] = reason
	default:
		return nil, fmt.Errorf("不支持的埋点事件")
	}
	payload := map[string]any{
		"project":    "muse-tv",
		"event_id":   uuid.NewString(),
		"event":      event,
		"properties": clean,
	}
	if os.Getenv("CS_TELEMETRY_PROBE") == "1" {
		payload["is_probe"] = true
	}
	return payload, nil
}

func validTelemetryFeature(feature string) bool {
	switch feature {
	case featureStoryboard, featureImageGenerate, featureShotGenerate, featureVideoCompose, featureVideoExport:
		return true
	default:
		return false
	}
}

func validTelemetryReason(reason string) bool {
	switch reason {
	case "network", "auth", "quota", "invalid_input", "unknown":
		return true
	default:
		return false
	}
}

func classifyTelemetryFailure(err error) string {
	if err == nil {
		return "unknown"
	}
	var urlErr *url.Error
	var netErr net.Error
	if errors.As(err, &urlErr) || errors.As(err, &netErr) {
		return "network"
	}
	message := strings.ToLower(err.Error())
	switch {
	case strings.Contains(message, "401"), strings.Contains(message, "403"), strings.Contains(message, "unauthorized"), strings.Contains(message, "forbidden"), strings.Contains(message, "api key"), strings.Contains(message, "密钥"), strings.Contains(message, "授权"):
		return "auth"
	case strings.Contains(message, "quota"), strings.Contains(message, "额度"), strings.Contains(message, "配额"):
		return "quota"
	case strings.Contains(message, "invalid"), strings.Contains(message, "required"), strings.Contains(message, "无效"), strings.Contains(message, "不能为空"), strings.Contains(message, "不支持"):
		return "invalid_input"
	default:
		return "unknown"
	}
}

func telemetryEnabled(root string) (bool, error) {
	if os.Getenv("DO_NOT_TRACK") == "1" {
		return false, nil
	}
	return readTelemetryEnabled(root)
}

func readTelemetryEnabled(root string) (bool, error) {
	data, err := os.ReadFile(filepath.Join(root, telemetrySettingsFile))
	if os.IsNotExist(err) {
		return true, nil
	}
	if err != nil {
		return false, fmt.Errorf("读取匿名统计设置失败")
	}
	var settings telemetrySettings
	if err := json.Unmarshal(data, &settings); err != nil {
		return false, fmt.Errorf("匿名统计设置损坏")
	}
	return settings.Enabled, nil
}

func writeTelemetryEnabled(root string, enabled bool) error {
	if err := os.MkdirAll(root, 0o700); err != nil {
		return fmt.Errorf("保存匿名统计设置失败")
	}
	data, err := json.Marshal(telemetrySettings{Enabled: enabled})
	if err != nil {
		return fmt.Errorf("保存匿名统计设置失败")
	}
	tmp, err := os.CreateTemp(root, ".telemetry-settings-*")
	if err != nil {
		return fmt.Errorf("保存匿名统计设置失败")
	}
	name := tmp.Name()
	defer os.Remove(name)
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("保存匿名统计设置失败")
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("保存匿名统计设置失败")
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("保存匿名统计设置失败")
	}
	if err := os.Rename(name, filepath.Join(root, telemetrySettingsFile)); err != nil {
		return fmt.Errorf("保存匿名统计设置失败")
	}
	return nil
}

func sendTelemetry(ctx context.Context, endpoint string, payload map[string]any) {
	data, err := json.Marshal(payload)
	if err != nil {
		return
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(string(data)))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "application/json")
	client := &http.Client{Timeout: telemetryTimeout}
	resp, err := client.Do(req)
	if err != nil {
		return
	}
	_ = resp.Body.Close()
}

func (a *App) telemetryRoot() string {
	if a == nil || a.engine == nil || a.engine.store == nil {
		return ""
	}
	return a.engine.store.Root()
}

func (a *App) GetTelemetryEnabled() bool {
	if a.isTestMode() {
		return false
	}
	if a.telemetryRoot() == "" {
		return false
	}
	enabled, err := telemetryEnabled(a.telemetryRoot())
	return err == nil && enabled
}

func (a *App) SetTelemetryEnabled(enabled bool) error {
	if a.isTestMode() {
		return nil
	}
	root := a.telemetryRoot()
	if root == "" {
		return errNoStore
	}
	a.telemetryMu.Lock()
	defer a.telemetryMu.Unlock()
	if err := writeTelemetryEnabled(root, enabled); err != nil {
		return err
	}
	if !enabled {
		for id, cancel := range a.telemetryCancels {
			cancel()
			delete(a.telemetryCancels, id)
		}
	}
	return nil
}

func (a *App) emitTelemetry(event string, properties map[string]string) {
	if a.isTestMode() {
		return
	}
	root := a.telemetryRoot()
	if root == "" {
		return
	}
	enabled, err := telemetryEnabled(root)
	if err != nil || !enabled {
		return
	}
	payload, err := buildTelemetryPayload(event, properties)
	if err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), telemetryTimeout)
	id := telemetryRequestID.Add(1)
	if a.registerTelemetryCancel(id, cancel) {
		return
	}
	go func() {
		defer a.unregisterTelemetryCancel(id)
		sendTelemetry(ctx, museTVAnalyticsEndpoint, payload)
	}()
}

func (a *App) registerTelemetryCancel(id uint64, cancel context.CancelFunc) bool {
	a.telemetryMu.Lock()
	defer a.telemetryMu.Unlock()
	enabled, err := telemetryEnabled(a.telemetryRoot())
	if err != nil || !enabled {
		cancel()
		return true
	}
	if a.telemetryCancels == nil {
		a.telemetryCancels = make(map[uint64]context.CancelFunc)
	}
	a.telemetryCancels[id] = cancel
	return false
}

func (a *App) unregisterTelemetryCancel(id uint64) {
	a.telemetryMu.Lock()
	defer a.telemetryMu.Unlock()
	if cancel, ok := a.telemetryCancels[id]; ok {
		delete(a.telemetryCancels, id)
		cancel()
	}
}

func (a *App) TrackFeature(feature string, result error) {
	if !validTelemetryFeature(feature) {
		return
	}
	if errors.Is(result, context.Canceled) {
		return
	}
	if result == nil {
		a.emitTelemetry("feature_used", map[string]string{"feature": feature})
		return
	}
	a.emitTelemetry("feature_failed", map[string]string{"feature": feature, "reason": classifyTelemetryFailure(result)})
}
