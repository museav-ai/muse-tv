package main

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const (
	museTVRepoAPI  = "https://api.github.com/repos/museav-ai/muse-tv/releases/latest"
	museTVFeedback = "https://api.webkubor.online/v1/feedback/submit"
)

//go:embed wails.json
var desktopConfig []byte

var museTVVersion = func() string {
	var cfg struct {
		Info struct{ ProductVersion string }
	}
	if err := json.Unmarshal(desktopConfig, &cfg); err != nil || cfg.Info.ProductVersion == "" {
		panic("wails.json 缺少桌面版本")
	}
	return cfg.Info.ProductVersion
}()

func (a *App) buildFeedbackPayload(kind, title, body, contact string) map[string]any {
	if kind != "bug" && kind != "request" && kind != "question" {
		kind = "request"
	}
	payload := map[string]any{
		"project":     "muse-tv",
		"kind":        kind,
		"app_version": museTVVersion,
		"title":       strings.TrimSpace(title),
		"body":        strings.TrimSpace(body),
		"page_url":    "wails://muse-tv.desktop",
	}
	if c := strings.TrimSpace(contact); c != "" {
		payload["contact"] = c
	}
	if a != nil && a.engine != nil {
		payload["diagnostics"] = map[string]any{
			"drive": a.engine.DriveDiagnostics(),
		}
	}
	return payload
}

// SubmitFeedback 提交应用内问题反馈到 CS 统一反馈 API。
func (a *App) SubmitFeedback(kind, title, body, contact string) (map[string]any, error) {
	payload := a.buildFeedbackPayload(kind, title, body, contact)
	raw, _ := json.Marshal(payload)
	req, _ := http.NewRequest("POST", museTVFeedback, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", fmt.Sprintf("musetv-%d", time.Now().UnixNano()))
	cli := &http.Client{Timeout: 12 * time.Second}
	resp, err := cli.Do(req)
	if err != nil {
		return nil, fmt.Errorf("提交反馈失败: %w", err)
	}
	defer resp.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return out, fmt.Errorf("反馈服务返回 HTTP %d", resp.StatusCode)
	}
	return out, nil
}

func compareSemver(a, b string) int {
	parse := func(s string) [3]int {
		s = strings.TrimPrefix(strings.TrimSpace(s), "v")
		parts := strings.Split(s, ".")
		var res [3]int
		for i := 0; i < 3 && i < len(parts); i++ {
			p := strings.Split(parts[i], "-")[0]
			res[i], _ = strconv.Atoi(p)
		}
		return res
	}
	pa, pb := parse(a), parse(b)
	for i := 0; i < 3; i++ {
		if pa[i] < pb[i] {
			return -1
		}
		if pa[i] > pb[i] {
			return 1
		}
	}
	return 0
}

var desktopTag = regexp.MustCompile(`^app-v([0-9]+[.][0-9]+[.][0-9]+)$`)

func releaseVersion(tag string) (string, error) {
	match := desktopTag.FindStringSubmatch(tag)
	if match == nil {
		return "", fmt.Errorf("无法识别桌面版本 %q", tag)
	}
	return match[1], nil
}

// CheckUpdate 检查 GitHub Releases 最新版本。
func (a *App) CheckUpdate() (map[string]any, error) {
	req, _ := http.NewRequest("GET", museTVRepoAPI, nil)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "muse-tv-updater")
	cli := &http.Client{Timeout: 12 * time.Second}
	resp, err := cli.Do(req)
	if err != nil {
		return nil, fmt.Errorf("检查更新失败: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("GitHub 返回 HTTP %d", resp.StatusCode)
	}
	var rel struct {
		TagName string `json:"tag_name"`
		HTMLURL string `json:"html_url"`
		Body    string `json:"body"`
		Assets  []struct {
			Name   string `json:"name"`
			Digest string `json:"digest"`
			URL    string `json:"browser_download_url"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&rel); err != nil {
		return nil, err
	}
	latest, err := releaseVersion(rel.TagName)
	if err != nil {
		return nil, err
	}
	assetURL, digest := "", ""
	filename := fmt.Sprintf("muse-tv-%s-%s-%s.zip", latest, runtime.GOOS, runtime.GOARCH)
	for _, asset := range rel.Assets {
		if runtime.GOOS == "darwin" && asset.Name == filename && asset.URL == "https://github.com/museav-ai/muse-tv/releases/download/"+rel.TagName+"/"+filename && strings.HasPrefix(asset.Digest, "sha256:") {
			assetURL, digest = asset.URL, asset.Digest
			break
		}
	}
	return map[string]any{
		"current":          museTVVersion,
		"latest":           latest,
		"update_available": compareSemver(museTVVersion, latest) < 0,
		"release_url":      rel.HTMLURL,
		"asset_url":        assetURL,
		"asset_digest":     digest,
		"notes":            rel.Body,
	}, nil
}

// InstallUpdate 下载更新包并热替换当前应用后重启。
func (a *App) InstallUpdate(assetURL string) error {
	if strings.TrimSpace(assetURL) == "" {
		return fmt.Errorf("未找到当前平台安装包")
	}
	info, err := a.CheckUpdate()
	if err != nil {
		return err
	}
	if runtime.GOOS != "darwin" || info["update_available"] != true || info["asset_url"] != assetURL {
		return fmt.Errorf("安装包已变更，请重新检查更新")
	}
	cli := &http.Client{Timeout: 5 * time.Minute}
	resp, err := cli.Get(assetURL)
	if err != nil {
		return fmt.Errorf("下载更新失败: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("下载更新返回 HTTP %d", resp.StatusCode)
	}
	tmp, err := os.CreateTemp("", "musetv-update-*.zip")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	hash := sha256.New()
	_, err = io.Copy(io.MultiWriter(tmp, hash), resp.Body)
	closeErr := tmp.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if info["asset_digest"] != fmt.Sprintf("sha256:%x", hash.Sum(nil)) {
		return fmt.Errorf("安装包校验失败，请重新检查更新")
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	currentApp := filepath.Dir(filepath.Dir(filepath.Dir(exe)))
	if filepath.Base(currentApp) != "muse-tv.app" {
		return fmt.Errorf("请从 muse-tv.app 内运行更新")
	}
	stageDir, err := os.MkdirTemp(filepath.Dir(currentApp), ".musetv-stage-*")
	if err != nil {
		return err
	}
	defer func() {
		if stageDir != "" {
			os.RemoveAll(stageDir)
		}
	}()
	if out, err := exec.Command("ditto", "-xk", tmpPath, stageDir).CombinedOutput(); err != nil {
		return fmt.Errorf("解压失败: %v (%s)", err, string(out))
	}
	next := filepath.Join(stageDir, "muse-tv.app")
	if err := exec.Command("codesign", "--verify", "--deep", "--strict", next).Run(); err != nil {
		return fmt.Errorf("应用签名校验失败: %w", err)
	}
	backup := filepath.Join(stageDir, "previous.app")
	if err := os.Rename(currentApp, backup); err != nil {
		return fmt.Errorf("备份旧版本失败: %w", err)
	}
	if err := os.Rename(next, currentApp); err != nil {
		if restore := os.Rename(backup, currentApp); restore != nil {
			stageDir = ""
			return fmt.Errorf("恢复失败，原应用保留在 %s: %w", backup, restore)
		}
		return fmt.Errorf("写入新版本失败: %w", err)
	}
	if err := exec.Command("open", "-n", currentApp).Run(); err != nil {
		stageDir = ""
		return fmt.Errorf("无法启动新版本，原应用保留在 %s: %w", backup, err)
	}
	os.RemoveAll(stageDir)
	os.Remove(tmpPath)
	os.Exit(0)
	return nil
}
