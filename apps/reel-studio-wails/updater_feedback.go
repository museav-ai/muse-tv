package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const (
	museTVVersion  = "0.2.0"
	museTVRepoAPI  = "https://api.github.com/repos/museav-ai/muse-tv/releases/latest"
	museTVFeedback = "https://api.webkubor.online/v1/feedback/submit"
)

// SubmitFeedback 提交应用内问题反馈到 CS 统一反馈 API。
func (a *App) SubmitFeedback(kind, title, body, contact string) (map[string]any, error) {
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
			Name string `json:"name"`
			URL  string `json:"browser_download_url"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&rel); err != nil {
		return nil, err
	}
	latest := strings.TrimPrefix(rel.TagName, "v")
	assetURL := ""
	for _, asset := range rel.Assets {
		lower := strings.ToLower(asset.Name)
		if runtime.GOOS == "darwin" && (strings.HasSuffix(lower, ".zip") || strings.HasSuffix(lower, ".dmg")) {
			assetURL = asset.URL
			break
		}
		if runtime.GOOS == "windows" && (strings.HasSuffix(lower, ".exe") || strings.HasSuffix(lower, ".msi")) {
			assetURL = asset.URL
			break
		}
	}
	return map[string]any{
		"current":          museTVVersion,
		"latest":           latest,
		"update_available": compareSemver(museTVVersion, latest) < 0,
		"release_url":      rel.HTMLURL,
		"asset_url":        assetURL,
		"notes":            rel.Body,
	}, nil
}

// InstallUpdate 下载更新包并热替换当前应用后重启。
func (a *App) InstallUpdate(assetURL string) error {
	if strings.TrimSpace(assetURL) == "" {
		return fmt.Errorf("未找到当前平台安装包")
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
	ext := ".zip"
	lower := strings.ToLower(assetURL)
	if strings.Contains(lower, ".dmg") {
		ext = ".dmg"
	} else if strings.Contains(lower, ".exe") {
		ext = ".exe"
	} else if strings.Contains(lower, ".msi") {
		ext = ".msi"
	}
	tmp, err := os.CreateTemp("", "musetv-update-*"+ext)
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	if _, err := io.Copy(tmp, resp.Body); err != nil {
		tmp.Close()
		return err
	}
	tmp.Close()

	if runtime.GOOS != "darwin" {
		if err := exec.Command("cmd", "/C", "start", "", tmpPath).Start(); err != nil {
			return err
		}
		os.Exit(0)
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	idx := strings.Index(exe, ".app/")
	if idx == -1 {
		return exec.Command("open", tmpPath).Start()
	}
	currentApp := exe[:idx+4]
	stageDir, err := os.MkdirTemp("", "musetv-stage-*")
	if err != nil {
		return err
	}
	if ext == ".zip" {
		if out, err := exec.Command("ditto", "-xk", tmpPath, stageDir).CombinedOutput(); err != nil {
			return fmt.Errorf("解压失败: %v (%s)", err, string(out))
		}
	} else if ext == ".dmg" {
		mnt := filepath.Join(stageDir, "mnt")
		_ = os.MkdirAll(mnt, 0755)
		if out, err := exec.Command("hdiutil", "attach", tmpPath, "-nobrowse", "-quiet", "-mountpoint", mnt).CombinedOutput(); err != nil {
			return fmt.Errorf("挂载失败: %v (%s)", err, string(out))
		}
		defer exec.Command("hdiutil", "detach", mnt, "-quiet").Run()
		stageDir = mnt
	}
	matches, _ := filepath.Glob(filepath.Join(stageDir, "*.app"))
	if len(matches) == 0 {
		return fmt.Errorf("安装包内未找到 .app")
	}
	backup := currentApp + ".bak"
	_ = os.RemoveAll(backup)
	if err := os.Rename(currentApp, backup); err != nil {
		return fmt.Errorf("备份旧版本失败: %w", err)
	}
	if out, err := exec.Command("ditto", matches[0], currentApp).CombinedOutput(); err != nil {
		_ = os.Rename(backup, currentApp)
		return fmt.Errorf("写入新版本失败: %v (%s)", err, string(out))
	}
	_ = os.RemoveAll(backup)
	_ = exec.Command("open", "-n", currentApp).Start()
	os.Exit(0)
	return nil
}
