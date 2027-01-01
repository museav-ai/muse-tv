package main

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

const updateDownloadIdleTimeout = 45 * time.Second
const updateDownloadAttempts = 6

var museTVRepoAPI = "https://api.github.com/repos/museav-ai/muse-tv/releases/latest"

var museTVFeedback = "https://api.webkubor.online/v1/feedback/submit"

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
	if os.Getenv("CS_TELEMETRY_PROBE") == "1" {
		payload["is_probe"] = true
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
		return nil, fmt.Errorf("网络连接失败，请检查网络后重试")
	}
	defer resp.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return out, fmt.Errorf("反馈提交未成功（HTTP %d）", resp.StatusCode)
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
			Size   int64  `json:"size"`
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
	var assetSize int64
	filename := fmt.Sprintf("muse-tv-%s-%s-%s.zip", latest, runtime.GOOS, runtime.GOARCH)
	for _, asset := range rel.Assets {
		if runtime.GOOS == "darwin" && asset.Name == filename && asset.URL == "https://github.com/museav-ai/muse-tv/releases/download/"+rel.TagName+"/"+filename && strings.HasPrefix(asset.Digest, "sha256:") {
			assetURL, digest = asset.URL, asset.Digest
			assetSize = asset.Size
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
		"asset_size":       assetSize,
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
	assetSize, ok := info["asset_size"].(int64)
	if !ok || assetSize <= 0 {
		return fmt.Errorf("发布信息缺少安装包大小，请打开发布页手动下载")
	}
	assetDigest, ok := info["asset_digest"].(string)
	if !ok || !strings.HasPrefix(assetDigest, "sha256:") {
		return fmt.Errorf("发布信息缺少 SHA256，请打开发布页手动下载")
	}
	progress := func(done, total int64) {
		if a.ctx != nil {
			wailsruntime.EventsEmit(a.ctx, "update:progress", map[string]int64{"done": done, "total": total})
		}
	}
	tmpPath, err := downloadUpdate(assetURL, assetSize, strings.TrimPrefix(assetDigest, "sha256:"), updateDownloadIdleTimeout, updateDownloadAttempts, progress)
	if err != nil {
		return fmt.Errorf("更新下载失败：%w", err)
	}
	defer os.Remove(tmpPath)
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	currentApp := filepath.Dir(filepath.Dir(filepath.Dir(exe)))
	if filepath.Base(currentApp) != "muse-tv.app" {
		return fmt.Errorf("请从 muse-tv.app 内运行更新")
	}
	if err := applyUpdateArchive(tmpPath, currentApp, func(next string) error {
		if err := exec.Command("codesign", "--verify", "--deep", "--strict", next).Run(); err != nil {
			return fmt.Errorf("应用签名校验失败：%w", err)
		}
		return nil
	}, func(app string) error {
		args := updaterLaunchArgs(app, a.isTestMode(), a.testDataDir)
		return exec.Command(args[0], args[1:]...).Run()
	}); err != nil {
		return err
	}
	_ = os.Remove(tmpPath)
	os.Exit(0)
	return nil
}

func updaterLaunchArgs(app string, testMode bool, dataDir string) []string {
	args := []string{"open", "-n"}
	if testMode {
		args = append(args, "--env", "REEL_STUDIO_TEST_MODE=1")
		args = append(args, "--env", "REEL_STUDIO_DATA_DIR="+dataDir)
	}
	return append(args, app)
}

func applyUpdateArchive(archivePath, currentApp string, verify func(string) error, launch func(string) error) error {
	stageDir, err := os.MkdirTemp(filepath.Dir(currentApp), ".musetv-stage-*")
	if err != nil {
		return fmt.Errorf("创建临时安装目录失败：%w", err)
	}
	defer func() {
		if stageDir != "" {
			os.RemoveAll(stageDir)
		}
	}()
	if out, err := exec.Command("ditto", "-xk", archivePath, stageDir).CombinedOutput(); err != nil {
		return fmt.Errorf("解压失败: %v (%s)", err, string(out))
	}
	next := filepath.Join(stageDir, "muse-tv.app")
	if verify != nil {
		if err := verify(next); err != nil {
			return err
		}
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
	if launch != nil {
		if err := launch(currentApp); err != nil {
			stageDir = ""
			return fmt.Errorf("无法启动新版本，原应用保留在 %s: %w", backup, err)
		}
	}
	if launch == nil {
		stageDir = ""
		return fmt.Errorf("缺少启动新版本的操作，原应用保留在 %s", backup)
	}
	os.RemoveAll(stageDir)
	return nil
}

type idleTimeoutConn struct {
	net.Conn
	timeout time.Duration
}

func (c idleTimeoutConn) Read(p []byte) (int, error) {
	if err := c.Conn.SetReadDeadline(time.Now().Add(c.timeout)); err != nil {
		return 0, err
	}
	return c.Conn.Read(p)
}

func downloadUpdate(assetURL string, expectedSize int64, expectedSHA string, idleTimeout time.Duration, maxAttempts int, progress func(done, total int64)) (string, error) {
	if expectedSize <= 0 || idleTimeout <= 0 || maxAttempts <= 0 {
		return "", fmt.Errorf("发布信息无效")
	}
	tmp, err := os.CreateTemp("", "musetv-update-*.zip")
	if err != nil {
		return "", fmt.Errorf("创建临时下载文件失败：%w", err)
	}
	tmpPath := tmp.Name()
	if err := tmp.Close(); err != nil {
		os.Remove(tmpPath)
		return "", fmt.Errorf("关闭临时下载文件失败：%w", err)
	}
	keep := false
	defer func() {
		if !keep {
			os.Remove(tmpPath)
		}
	}()

	dialer := &net.Dialer{Timeout: 20 * time.Second, KeepAlive: 30 * time.Second}
	transport := &http.Transport{
		DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
			conn, err := dialer.DialContext(ctx, network, address)
			if err != nil {
				return nil, err
			}
			return idleTimeoutConn{Conn: conn, timeout: idleTimeout}, nil
		},
		TLSHandshakeTimeout:   20 * time.Second,
		ResponseHeaderTimeout: 20 * time.Second,
	}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport}
	var lastErr error
	for attempt := 0; attempt < maxAttempts; attempt++ {
		file, err := os.OpenFile(tmpPath, os.O_WRONLY|os.O_APPEND, 0o600)
		if err != nil {
			return "", fmt.Errorf("打开临时下载文件失败：%w", err)
		}
		offset, err := file.Seek(0, io.SeekEnd)
		if err != nil {
			file.Close()
			return "", fmt.Errorf("读取续传位置失败：%w", err)
		}
		if offset > expectedSize {
			file.Close()
			return "", fmt.Errorf("下载大小异常：已收到 %d 字节，发布记录为 %d 字节", offset, expectedSize)
		}
		req, err := http.NewRequest(http.MethodGet, assetURL, nil)
		if err != nil {
			file.Close()
			return "", fmt.Errorf("安装包地址无效：%w", err)
		}
		req.Header.Set("User-Agent", "muse-tv-updater")
		if offset > 0 {
			req.Header.Set("Range", fmt.Sprintf("bytes=%d-", offset))
		}
		resp, requestErr := client.Do(req)
		if requestErr != nil {
			file.Close()
			lastErr = requestErr
		} else {
			if offset > 0 && resp.StatusCode == http.StatusOK {
				if err := file.Truncate(0); err != nil {
					resp.Body.Close()
					file.Close()
					return "", fmt.Errorf("重置不支持续传的下载失败：%w", err)
				}
				if _, err := file.Seek(0, io.SeekStart); err != nil {
					resp.Body.Close()
					file.Close()
					return "", fmt.Errorf("重置下载位置失败：%w", err)
				}
				offset = 0
			}
			if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusPartialContent {
				lastErr = fmt.Errorf("发布站点返回 HTTP %d", resp.StatusCode)
				resp.Body.Close()
				file.Close()
			} else if resp.StatusCode == http.StatusPartialContent && !strings.HasPrefix(resp.Header.Get("Content-Range"), fmt.Sprintf("bytes %d-", offset)) {
				lastErr = fmt.Errorf("续传响应位置不匹配")
				resp.Body.Close()
				file.Close()
			} else {
				writer := progressWriter{file: file, done: offset, total: expectedSize, report: progress}
				_, copyErr := io.Copy(&writer, resp.Body)
				resp.Body.Close()
				closeErr := file.Close()
				if copyErr != nil {
					lastErr = copyErr
				} else if closeErr != nil {
					return "", fmt.Errorf("写入安装包失败：%w", closeErr)
				} else if writer.done != expectedSize {
					lastErr = fmt.Errorf("连接提前结束：收到 %d/%d 字节", writer.done, expectedSize)
				} else {
					actualSHA, err := fileSHA256(tmpPath)
					if err != nil {
						return "", fmt.Errorf("计算安装包 SHA256 失败：%w", err)
					}
					if actualSHA != expectedSHA {
						return "", fmt.Errorf("安装包 SHA256 不匹配，文件未替换")
					}
					keep = true
					return tmpPath, nil
				}
			}
		}
		if attempt+1 < maxAttempts {
			time.Sleep(time.Duration(1<<min(attempt, 4)) * 250 * time.Millisecond)
		}
	}
	return "", fmt.Errorf("连续 %d 次下载未完成，最后原因：%w", maxAttempts, lastErr)
}

type progressWriter struct {
	file   *os.File
	done   int64
	total  int64
	report func(done, total int64)
}

func (w *progressWriter) Write(p []byte) (int, error) {
	n, err := w.file.Write(p)
	w.done += int64(n)
	if w.report != nil {
		w.report(w.done, w.total)
	}
	if w.done > w.total {
		return n, fmt.Errorf("下载大小超过发布记录：收到超过 %d 字节", w.total)
	}
	return n, err
}
