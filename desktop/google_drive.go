package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	driveScope           = "https://www.googleapis.com/auth/drive.file"
	driveDefaultFolder   = "MuseTV"
	driveSyncFileName    = "muse-tv-sync-state.json"
	driveKeychainService = "muse-tv-google-drive"
	driveSecretKey       = "client_secret"
	driveRefreshTokenKey = "refresh_token"
	driveChunkSize       = 4 * 1024 * 1024 // 4 MiB (multiple of 256 KiB)
	driveLoginTimeout    = 5 * time.Minute
)

// driveConfig stores non-secret Google Drive configuration in ~/.muse-tv/google_drive.json (0600).
// Credentials (client_secret, refresh_token) are NEVER written here.
type driveConfig struct {
	ClientID        string           `json:"client_id"`
	FolderName      string           `json:"folder_name,omitempty"`
	FolderID        string           `json:"folder_id,omitempty"`
	SyncFileID      string           `json:"sync_file_id,omitempty"`
	AccountEmail    string           `json:"account_email,omitempty"`
	UpdatedAt       string           `json:"updated_at,omitempty"`
	LastBackupAt    string           `json:"last_backup_at,omitempty"`
	LastSyncAt      string           `json:"last_sync_at,omitempty"`
	LastSyncSummary string           `json:"last_sync_summary,omitempty"`
	LastError       string           `json:"last_error,omitempty"`
	History         []DriveRunRecord `json:"history,omitempty"`
	BackedUpHashes  []string         `json:"backed_up_hashes,omitempty"`
}

func driveFolderURL(folderID string) string {
	id := strings.TrimSpace(folderID)
	if id == "" {
		return ""
	}
	return "https://drive.google.com/drive/folders/" + url.PathEscape(id)
}

// driveSecretStore abstracts secret persistence (macOS Keychain via /usr/bin/security,
// env fallback, or in-memory test store).
type driveSecretStore interface {
	Get(key string) (string, error)
	Set(key, value string) error
	Delete(key string) error
}

type volatileDriveSecrets struct {
	mu     sync.Mutex
	values map[string]string
}

func (m *volatileDriveSecrets) Get(key string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	value, ok := m.values[key]
	if !ok {
		return "", os.ErrNotExist
	}
	return value, nil
}

func (m *volatileDriveSecrets) Set(key, value string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.values[key] = value
	return nil
}

func (m *volatileDriveSecrets) Delete(key string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.values, key)
	return nil
}

// keychainDriveSecrets stores secrets in macOS Keychain via /usr/bin/security,
// with environment variable fallback for tests/headless environments.
type keychainDriveSecrets struct {
	service string
}

func newKeychainDriveSecrets() driveSecretStore {
	return &keychainDriveSecrets{service: driveKeychainService}
}

func driveEnvFallbackKey(key string) string {
	switch key {
	case driveSecretKey:
		return "MUSE_TV_GDRIVE_CLIENT_SECRET"
	case driveRefreshTokenKey:
		return "MUSE_TV_GDRIVE_REFRESH_TOKEN"
	default:
		return ""
	}
}

func (k *keychainDriveSecrets) Get(key string) (string, error) {
	if runtime.GOOS == "darwin" {
		cmd := exec.Command("/usr/bin/security", "find-generic-password", "-s", k.service, "-a", key, "-w")
		out, err := cmd.Output()
		if err == nil {
			if val := strings.TrimSpace(string(out)); val != "" {
				return val, nil
			}
		}
	}
	if envKey := driveEnvFallbackKey(key); envKey != "" {
		if val := strings.TrimSpace(os.Getenv(envKey)); val != "" {
			return val, nil
		}
	}
	return "", os.ErrNotExist
}

func (k *keychainDriveSecrets) Set(key, value string) error {
	value = strings.TrimSpace(value)
	if value == "" {
		return k.Delete(key)
	}
	if runtime.GOOS == "darwin" {
		cmd := exec.Command("/usr/bin/security", "add-generic-password", "-U", "-s", k.service, "-a", key, "-w", value)
		if out, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("钥匙串写入失败: %s", strings.TrimSpace(string(out)))
		}
		return nil
	}
	if envKey := driveEnvFallbackKey(key); envKey != "" {
		return os.Setenv(envKey, value)
	}
	return errors.New("当前系统不支持钥匙串写入")
}

func (k *keychainDriveSecrets) Delete(key string) error {
	if runtime.GOOS == "darwin" {
		cmd := exec.Command("/usr/bin/security", "delete-generic-password", "-s", k.service, "-a", key)
		_ = cmd.Run()
	}
	if envKey := driveEnvFallbackKey(key); envKey != "" {
		_ = os.Unsetenv(envKey)
	}
	return nil
}

// DriveFile represents a Google Drive v3 file resource.
type DriveFile struct {
	ID            string            `json:"id"`
	Name          string            `json:"name"`
	MimeType      string            `json:"mimeType,omitempty"`
	Size          string            `json:"size,omitempty"`
	ModifiedTime  string            `json:"modifiedTime,omitempty"`
	AppProperties map[string]string `json:"appProperties,omitempty"`
}

// GoogleDriveClient handles Desktop OAuth 2.0 PKCE loopback and Google Drive v3 REST calls.
type GoogleDriveClient struct {
	mu sync.Mutex

	configPath    string
	secrets       driveSecretStore
	httpClient    *http.Client
	authURL       string
	tokenURL      string
	apiBaseURL    string
	uploadBaseURL string
	chunkSize     int
	openBrowser   func(string) error

	accessTokenValue string
	accessTokenExp   time.Time

	loginCancel context.CancelFunc
	loginActive bool
}

// DefaultDriveConfigPath returns ~/.muse-tv/google_drive.json (or MUSE_TV_CONFIG_DIR override).
func DefaultDriveConfigPath() string {
	if dir := strings.TrimSpace(os.Getenv("MUSE_TV_CONFIG_DIR")); dir != "" && filepath.IsAbs(dir) {
		return filepath.Join(dir, "google_drive.json")
	}
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		home = "."
	}
	return filepath.Join(home, ".muse-tv", "google_drive.json")
}

// NewGoogleDriveClient creates a GoogleDriveClient using default Google endpoints and macOS Keychain.
func NewGoogleDriveClient(configPath string, secrets driveSecretStore) *GoogleDriveClient {
	if strings.TrimSpace(configPath) == "" {
		configPath = DefaultDriveConfigPath()
	}
	if secrets == nil {
		if os.Getenv("REEL_STUDIO_TEST_MODE") == "1" {
			secrets = &volatileDriveSecrets{values: map[string]string{}}
		} else {
			secrets = newKeychainDriveSecrets()
		}
	}
	return &GoogleDriveClient{
		configPath:    configPath,
		secrets:       secrets,
		httpClient:    &http.Client{Timeout: 60 * time.Second},
		authURL:       "https://accounts.google.com/o/oauth2/v2/auth",
		tokenURL:      "https://oauth2.googleapis.com/token",
		apiBaseURL:    "https://www.googleapis.com/drive/v3",
		uploadBaseURL: "https://www.googleapis.com/upload/drive/v3",
		chunkSize:     driveChunkSize,
		openBrowser:   openSystemBrowser,
	}
}

func openSystemBrowser(target string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", target)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", target)
	default:
		cmd = exec.Command("xdg-open", target)
	}
	return cmd.Start()
}

// LoadConfig reads non-secret configuration from disk.
func (c *GoogleDriveClient) LoadConfig() (driveConfig, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.loadConfigLocked()
}

func (c *GoogleDriveClient) loadConfigLocked() (driveConfig, error) {
	data, err := os.ReadFile(c.configPath)
	if os.IsNotExist(err) {
		return driveConfig{FolderName: driveDefaultFolder}, nil
	}
	if err != nil {
		return driveConfig{}, fmt.Errorf("读取 Google Drive 配置失败: %w", err)
	}
	var cfg driveConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		return driveConfig{}, fmt.Errorf("Google Drive 配置文件损坏: %w", err)
	}
	if strings.TrimSpace(cfg.FolderName) == "" {
		cfg.FolderName = driveDefaultFolder
	}
	return cfg, nil
}

// SaveConfig atomically writes non-secret configuration with 0600 permissions.
func (c *GoogleDriveClient) SaveConfig(cfg driveConfig) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.saveConfigLocked(cfg)
}

func (c *GoogleDriveClient) saveConfigLocked(cfg driveConfig) error {
	if strings.TrimSpace(cfg.FolderName) == "" {
		cfg.FolderName = driveDefaultFolder
	}
	cfg.UpdatedAt = time.Now().UTC().Format(time.RFC3339)

	dir := filepath.Dir(c.configPath)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("创建配置目录失败: %w", err)
	}
	raw, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".google_drive-*.tmp")
	if err != nil {
		return fmt.Errorf("保存 Google Drive 配置失败: %w", err)
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)

	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(raw); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, c.configPath); err != nil {
		return fmt.Errorf("写入 Google Drive 配置失败: %w", err)
	}
	_ = os.Chmod(c.configPath, 0o600)
	return nil
}

// Configure validates and persists OAuth client_id and optional client_secret (in Keychain).
func (c *GoogleDriveClient) Configure(clientID, clientSecret, folderName string) (driveConfig, error) {
	clientID = strings.TrimSpace(clientID)
	clientSecret = strings.TrimSpace(clientSecret)
	folderName = strings.TrimSpace(folderName)

	if err := validateDriveClientID(clientID); err != nil {
		return driveConfig{}, err
	}
	if folderName == "" {
		folderName = driveDefaultFolder
	}
	if strings.ContainsAny(folderName, `/\`) || len([]rune(folderName)) > 80 {
		return driveConfig{}, errors.New("云端目录名不能包含斜杠且不超过 80 字")
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	cfg, err := c.loadConfigLocked()
	if err != nil {
		return driveConfig{}, err
	}
	clientChanged := cfg.ClientID != "" && cfg.ClientID != clientID
	folderChanged := cfg.FolderName != "" && cfg.FolderName != folderName
	cfg.ClientID = clientID
	cfg.FolderName = folderName
	if folderChanged {
		cfg.FolderID = ""
		cfg.SyncFileID = ""
	}
	if clientSecret != "" {
		if err := c.secrets.Set(driveSecretKey, clientSecret); err != nil {
			return driveConfig{}, err
		}
	}
	if clientChanged {
		c.accessTokenValue = ""
		c.accessTokenExp = time.Time{}
		_ = c.secrets.Delete(driveRefreshTokenKey)
	}
	if err := c.saveConfigLocked(cfg); err != nil {
		return driveConfig{}, err
	}
	return cfg, nil
}

func validateDriveClientID(clientID string) error {
	if clientID == "" {
		return errors.New("请先填写 Google OAuth Client ID")
	}
	if len(clientID) > 256 || strings.ContainsAny(clientID, " \t\r\n") {
		return errors.New("Client ID 格式无效")
	}
	return nil
}

// HasClientSecret reports whether a client_secret is stored in Keychain/env.
func (c *GoogleDriveClient) HasClientSecret() bool {
	val, err := c.secrets.Get(driveSecretKey)
	return err == nil && strings.TrimSpace(val) != ""
}

// IsAuthorized reports whether a refresh_token or valid access_token is present.
func (c *GoogleDriveClient) IsAuthorized() bool {
	c.mu.Lock()
	hasAccess := c.accessTokenValue != "" && time.Now().Before(c.accessTokenExp)
	c.mu.Unlock()
	if hasAccess {
		return true
	}
	tok, err := c.secrets.Get(driveRefreshTokenKey)
	return err == nil && strings.TrimSpace(tok) != ""
}

// IsLoginPending reports whether an OAuth loopback callback server is waiting.
func (c *GoogleDriveClient) IsLoginPending() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.loginActive
}

// Logout clears in-memory access tokens and removes the refresh_token from Keychain.
func (c *GoogleDriveClient) Logout() error {
	c.mu.Lock()
	if c.loginCancel != nil {
		c.loginCancel()
		c.loginCancel = nil
		c.loginActive = false
	}
	c.accessTokenValue = ""
	c.accessTokenExp = time.Time{}
	c.mu.Unlock()
	return c.secrets.Delete(driveRefreshTokenKey)
}

func generatePKCE() (verifier, challenge, state string, err error) {
	vBytes := make([]byte, 32)
	if _, err = rand.Read(vBytes); err != nil {
		return "", "", "", err
	}
	verifier = base64.RawURLEncoding.EncodeToString(vBytes)
	sum := sha256.Sum256([]byte(verifier))
	challenge = base64.RawURLEncoding.EncodeToString(sum[:])

	sBytes := make([]byte, 16)
	if _, err = rand.Read(sBytes); err != nil {
		return "", "", "", err
	}
	state = base64.RawURLEncoding.EncodeToString(sBytes)
	return verifier, challenge, state, nil
}

// BeginLogin starts a 127.0.0.1 loopback HTTP callback server, opens the Google OAuth PKCE URL,
// and finishes the token exchange asynchronously when Google redirects back.
func (c *GoogleDriveClient) BeginLogin(onComplete func(error)) (string, error) {
	cfg, err := c.LoadConfig()
	if err != nil {
		return "", err
	}
	if err := validateDriveClientID(cfg.ClientID); err != nil {
		return "", err
	}

	verifier, challenge, state, err := generatePKCE()
	if err != nil {
		return "", fmt.Errorf("生成 PKCE 参数失败: %w", err)
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", fmt.Errorf("启动本机 OAuth 回调端口失败: %w", err)
	}
	redirectURI := fmt.Sprintf("http://%s/callback", ln.Addr().String())

	params := url.Values{}
	params.Set("client_id", cfg.ClientID)
	params.Set("redirect_uri", redirectURI)
	params.Set("response_type", "code")
	params.Set("scope", driveScope)
	params.Set("code_challenge", challenge)
	params.Set("code_challenge_method", "S256")
	params.Set("state", state)
	params.Set("access_type", "offline")
	params.Set("prompt", "consent")
	authURL := c.authURL + "?" + params.Encode()

	ctx, cancel := context.WithTimeout(context.Background(), driveLoginTimeout)

	c.mu.Lock()
	if c.loginCancel != nil {
		c.loginCancel()
	}
	c.loginCancel = cancel
	c.loginActive = true
	c.mu.Unlock()

	mux := http.NewServeMux()
	srv := &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second}

	doneCh := make(chan error, 1)
	var once sync.Once
	finish := func(err error) {
		once.Do(func() {
			doneCh <- err
		})
	}

	mux.HandleFunc("/callback", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if errMsg := q.Get("error"); errMsg != "" {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte("<h3>Google Drive 授权已取消</h3><p>可关闭此页面并返回 MuseTV。</p>"))
			finish(fmt.Errorf("Google 授权拒绝: %s", errMsg))
			return
		}
		if q.Get("state") != state {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte("<h3>授权状态校验失败</h3><p>请回到 MuseTV 重新发起授权。</p>"))
			finish(errors.New("OAuth state 校验失败"))
			return
		}
		code := strings.TrimSpace(q.Get("code"))
		if code == "" {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte("<h3>缺少授权码</h3>"))
			finish(errors.New("回调缺少授权码"))
			return
		}
		if err := c.exchangeAuthCode(ctx, cfg.ClientID, code, verifier, redirectURI); err != nil {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte("<h3>令牌交换失败</h3><p>请回到 MuseTV 查看错误提示。</p>"))
			finish(err)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte("<h3>MuseTV Google Drive 授权完成</h3><p>现在可以关闭此标签页并返回 MuseTV。</p>"))
		finish(nil)
	})

	go func() {
		_ = srv.Serve(ln)
	}()

	go func() {
		var resultErr error
		select {
		case resultErr = <-doneCh:
		case <-ctx.Done():
			resultErr = errors.New("等待 Google 授权超时或已取消")
		}
		shutCtx, shutCancel := context.WithTimeout(context.Background(), 2*time.Second)
		_ = srv.Shutdown(shutCtx)
		shutCancel()
		cancel()

		c.mu.Lock()
		c.loginActive = false
		c.loginCancel = nil
		c.mu.Unlock()

		if onComplete != nil {
			onComplete(resultErr)
		}
	}()

	if c.openBrowser != nil {
		_ = c.openBrowser(authURL)
	}
	return authURL, nil
}

type tokenResponse struct {
	AccessToken  string `json:"access_token"`
	ExpiresIn    int    `json:"expires_in"`
	RefreshToken string `json:"refresh_token"`
	TokenType    string `json:"token_type"`
	Error        string `json:"error"`
	ErrorDesc    string `json:"error_description"`
}

func (c *GoogleDriveClient) exchangeAuthCode(ctx context.Context, clientID, code, verifier, redirectURI string) error {
	form := url.Values{}
	form.Set("client_id", clientID)
	form.Set("code", code)
	form.Set("code_verifier", verifier)
	form.Set("redirect_uri", redirectURI)
	form.Set("grant_type", "authorization_code")
	if sec, err := c.secrets.Get(driveSecretKey); err == nil && strings.TrimSpace(sec) != "" {
		form.Set("client_secret", strings.TrimSpace(sec))
	}
	tok, err := c.postToken(ctx, form)
	if err != nil {
		return err
	}
	if tok.RefreshToken != "" {
		if err := c.secrets.Set(driveRefreshTokenKey, tok.RefreshToken); err != nil {
			return fmt.Errorf("保存刷新令牌失败: %w", err)
		}
	}
	c.cacheAccessToken(tok)
	return nil
}

func (c *GoogleDriveClient) accessToken(ctx context.Context) (string, error) {
	c.mu.Lock()
	if c.accessTokenValue != "" && time.Now().Add(60*time.Second).Before(c.accessTokenExp) {
		tok := c.accessTokenValue
		c.mu.Unlock()
		return tok, nil
	}
	c.mu.Unlock()

	cfg, err := c.LoadConfig()
	if err != nil {
		return "", err
	}
	if err := validateDriveClientID(cfg.ClientID); err != nil {
		return "", err
	}
	refreshTok, err := c.secrets.Get(driveRefreshTokenKey)
	if err != nil || strings.TrimSpace(refreshTok) == "" {
		return "", errors.New("尚未授权 Google Drive，请先点击登录授权")
	}

	form := url.Values{}
	form.Set("client_id", cfg.ClientID)
	form.Set("refresh_token", strings.TrimSpace(refreshTok))
	form.Set("grant_type", "refresh_token")
	if sec, err := c.secrets.Get(driveSecretKey); err == nil && strings.TrimSpace(sec) != "" {
		form.Set("client_secret", strings.TrimSpace(sec))
	}
	tok, err := c.postToken(ctx, form)
	if err != nil {
		return "", err
	}
	if tok.RefreshToken != "" {
		_ = c.secrets.Set(driveRefreshTokenKey, tok.RefreshToken)
	}
	c.cacheAccessToken(tok)
	return tok.AccessToken, nil
}

func (c *GoogleDriveClient) cacheAccessToken(tok tokenResponse) {
	ttl := tok.ExpiresIn
	if ttl <= 0 {
		ttl = 3600
	}
	c.mu.Lock()
	c.accessTokenValue = tok.AccessToken
	c.accessTokenExp = time.Now().Add(time.Duration(ttl) * time.Second)
	c.mu.Unlock()
}

func (c *GoogleDriveClient) postToken(ctx context.Context, form url.Values) (tokenResponse, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.tokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return tokenResponse{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return tokenResponse{}, fmt.Errorf("请求 Google OAuth 失败: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return tokenResponse{}, err
	}
	var tr tokenResponse
	_ = json.Unmarshal(body, &tr)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 || tr.Error != "" {
		if tr.Error != "" {
			return tokenResponse{}, fmt.Errorf("Google OAuth 错误: %s", tr.Error)
		}
		return tokenResponse{}, fmt.Errorf("Google OAuth 返回 HTTP %d", resp.StatusCode)
	}
	if strings.TrimSpace(tr.AccessToken) == "" {
		return tokenResponse{}, errors.New("Google OAuth 未返回访问令牌")
	}
	return tr, nil
}

func (c *GoogleDriveClient) doAuthedJSON(ctx context.Context, method, rawURL string, payload any, out any) error {
	tok, err := c.accessToken(ctx)
	if err != nil {
		return err
	}
	var body io.Reader
	if payload != nil {
		b, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, rawURL, body)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+tok)
	if payload != nil {
		req.Header.Set("Content-Type", "application/json; charset=UTF-8")
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("Google Drive API 返回 HTTP %d", resp.StatusCode)
	}
	if out != nil && len(raw) > 0 {
		if err := json.Unmarshal(raw, out); err != nil {
			return fmt.Errorf("解析 Google Drive 响应失败: %w", err)
		}
	}
	return nil
}

func escapeDriveQuery(val string) string {
	val = strings.ReplaceAll(val, `\`, `\\`)
	return strings.ReplaceAll(val, `'`, `\'`)
}

// EnsureFolder finds or creates the target folder (default "MuseTV") in Drive and caches its ID.
func (c *GoogleDriveClient) EnsureFolder(ctx context.Context, folderName string) (string, error) {
	cfg, err := c.LoadConfig()
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(folderName) == "" {
		folderName = cfg.FolderName
	}
	if strings.TrimSpace(folderName) == "" {
		folderName = driveDefaultFolder
	}
	if cfg.FolderID != "" && cfg.FolderName == folderName {
		return cfg.FolderID, nil
	}

	q := fmt.Sprintf("name='%s' and mimeType='application/vnd.google-apps.folder' and trashed=false", escapeDriveQuery(folderName))
	listURL := fmt.Sprintf("%s/files?q=%s&fields=files(id,name)&spaces=drive&pageSize=1", c.apiBaseURL, url.QueryEscape(q))
	var listResp struct {
		Files []DriveFile `json:"files"`
	}
	if err := c.doAuthedJSON(ctx, http.MethodGet, listURL, nil, &listResp); err != nil {
		return "", fmt.Errorf("查询 Drive 目录失败: %w", err)
	}
	var folderID string
	if len(listResp.Files) > 0 {
		folderID = listResp.Files[0].ID
	} else {
		createURL := fmt.Sprintf("%s/files?fields=id,name", c.apiBaseURL)
		var created DriveFile
		err := c.doAuthedJSON(ctx, http.MethodPost, createURL, map[string]any{
			"name":     folderName,
			"mimeType": "application/vnd.google-apps.folder",
		}, &created)
		if err != nil {
			return "", fmt.Errorf("创建 Drive 目录失败: %w", err)
		}
		folderID = created.ID
	}
	if folderID == "" {
		return "", errors.New("Google Drive 未返回目录 ID")
	}
	cfg.FolderName = folderName
	cfg.FolderID = folderID
	_ = c.SaveConfig(cfg)
	return folderID, nil
}

// FindFileByHash searches for an existing non-trashed file in folderID with matching muse_tv_sha256 appProperty.
func (c *GoogleDriveClient) FindFileByHash(ctx context.Context, folderID, sha256Hex string) (*DriveFile, error) {
	if folderID == "" || sha256Hex == "" {
		return nil, nil
	}
	q := fmt.Sprintf("'%s' in parents and trashed=false and appProperties has { key='muse_tv_sha256' and value='%s' }",
		escapeDriveQuery(folderID), escapeDriveQuery(sha256Hex))
	u := fmt.Sprintf("%s/files?q=%s&fields=files(id,name,size,modifiedTime,appProperties)&spaces=drive&pageSize=1",
		c.apiBaseURL, url.QueryEscape(q))
	var resp struct {
		Files []DriveFile `json:"files"`
	}
	if err := c.doAuthedJSON(ctx, http.MethodGet, u, nil, &resp); err != nil {
		return nil, err
	}
	if len(resp.Files) == 0 {
		return nil, nil
	}
	f := resp.Files[0]
	return &f, nil
}

// FindFileByName searches for a non-trashed file by exact name inside folderID.
func (c *GoogleDriveClient) FindFileByName(ctx context.Context, folderID, name string) (*DriveFile, error) {
	q := fmt.Sprintf("'%s' in parents and name='%s' and trashed=false",
		escapeDriveQuery(folderID), escapeDriveQuery(name))
	u := fmt.Sprintf("%s/files?q=%s&fields=files(id,name,size,modifiedTime)&spaces=drive&pageSize=1",
		c.apiBaseURL, url.QueryEscape(q))
	var resp struct {
		Files []DriveFile `json:"files"`
	}
	if err := c.doAuthedJSON(ctx, http.MethodGet, u, nil, &resp); err != nil {
		return nil, err
	}
	if len(resp.Files) == 0 {
		return nil, nil
	}
	f := resp.Files[0]
	return &f, nil
}

// ResumableUploadOpts configures a Drive v3 resumable upload.
type ResumableUploadOpts struct {
	FolderID      string
	Name          string
	FilePath      string
	MIME          string
	AppProperties map[string]string
	OnProgress    func(uploaded, total int64)
}

// ResumableUpload uploads a local file to Google Drive via Drive v3 resumable upload protocol.
func (c *GoogleDriveClient) ResumableUpload(ctx context.Context, opts ResumableUploadOpts) (*DriveFile, error) {
	info, err := os.Stat(opts.FilePath)
	if err != nil {
		return nil, fmt.Errorf("读取待上传文件失败: %w", err)
	}
	total := info.Size()
	mimeType := strings.TrimSpace(opts.MIME)
	if mimeType == "" {
		mimeType = detectDriveMIME(opts.FilePath)
	}

	tok, err := c.accessToken(ctx)
	if err != nil {
		return nil, err
	}

	meta := map[string]any{
		"name":    opts.Name,
		"parents": []string{opts.FolderID},
	}
	if len(opts.AppProperties) > 0 {
		meta["appProperties"] = opts.AppProperties
	}
	metaBytes, err := json.Marshal(meta)
	if err != nil {
		return nil, err
	}

	initURL := fmt.Sprintf("%s/files?uploadType=resumable&fields=id,name,size,modifiedTime,appProperties", c.uploadBaseURL)
	initReq, err := http.NewRequestWithContext(ctx, http.MethodPost, initURL, bytes.NewReader(metaBytes))
	if err != nil {
		return nil, err
	}
	initReq.Header.Set("Authorization", "Bearer "+tok)
	initReq.Header.Set("Content-Type", "application/json; charset=UTF-8")
	initReq.Header.Set("X-Upload-Content-Type", mimeType)
	initReq.Header.Set("X-Upload-Content-Length", strconv.FormatInt(total, 10))

	initResp, err := c.httpClient.Do(initReq)
	if err != nil {
		return nil, fmt.Errorf("初始化断点续传失败: %w", err)
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(initResp.Body, 64<<10))
	_ = initResp.Body.Close()

	if initResp.StatusCode < 200 || initResp.StatusCode >= 300 {
		return nil, fmt.Errorf("初始化断点续传失败: HTTP %d", initResp.StatusCode)
	}
	sessionURI := strings.TrimSpace(initResp.Header.Get("Location"))
	if sessionURI == "" {
		return nil, errors.New("Google Drive 未返回断点续传会话地址")
	}

	f, err := os.Open(opts.FilePath)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	if total == 0 {
		req, err := http.NewRequestWithContext(ctx, http.MethodPut, sessionURI, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", mimeType)
		req.Header.Set("Content-Length", "0")
		resp, err := c.httpClient.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return nil, fmt.Errorf("上传空文件失败: HTTP %d", resp.StatusCode)
		}
		var out DriveFile
		if err := json.Unmarshal(raw, &out); err != nil {
			return nil, err
		}
		if opts.OnProgress != nil {
			opts.OnProgress(0, 0)
		}
		return &out, nil
	}

	chunkSize := c.chunkSize
	if chunkSize <= 0 {
		chunkSize = driveChunkSize
	}
	buf := make([]byte, chunkSize)
	var offset int64
	for offset < total {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		remain := total - offset
		toRead := int64(len(buf))
		if remain < toRead {
			toRead = remain
		}
		n, readErr := io.ReadFull(f, buf[:toRead])
		if readErr != nil && !errors.Is(readErr, io.EOF) && !errors.Is(readErr, io.ErrUnexpectedEOF) {
			return nil, readErr
		}
		if n == 0 {
			break
		}
		end := offset + int64(n) - 1
		req, err := http.NewRequestWithContext(ctx, http.MethodPut, sessionURI, bytes.NewReader(buf[:n]))
		if err != nil {
			return nil, err
		}
		req.ContentLength = int64(n)
		req.Header.Set("Content-Type", mimeType)
		req.Header.Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", offset, end, total))

		resp, err := c.httpClient.Do(req)
		if err != nil {
			return nil, fmt.Errorf("上传分片失败: %w", err)
		}
		raw, readRespErr := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		_ = resp.Body.Close()
		if readRespErr != nil {
			return nil, readRespErr
		}

		offset += int64(n)
		if opts.OnProgress != nil {
			opts.OnProgress(offset, total)
		}

		if resp.StatusCode == http.StatusPermanentRedirect { // 308 Resume Incomplete
			continue
		}
		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			var out DriveFile
			if err := json.Unmarshal(raw, &out); err != nil {
				return nil, fmt.Errorf("解析上传结果失败: %w", err)
			}
			return &out, nil
		}
		return nil, fmt.Errorf("上传分片失败: HTTP %d", resp.StatusCode)
	}
	return nil, errors.New("上传未收到 Google Drive 完成确认")
}

// DownloadFile downloads a small file (such as muse-tv-sync-state.json) by Drive file ID.
func (c *GoogleDriveClient) DownloadFile(ctx context.Context, fileID string) ([]byte, error) {
	tok, err := c.accessToken(ctx)
	if err != nil {
		return nil, err
	}
	u := fmt.Sprintf("%s/files/%s?alt=media", c.apiBaseURL, url.PathEscape(fileID))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+tok)
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("下载同步文件失败: HTTP %d", resp.StatusCode)
	}
	return data, nil
}

// UpsertJSONFile creates or updates a JSON file in folderID.
func (c *GoogleDriveClient) UpsertJSONFile(ctx context.Context, folderID, existingID, name string, payload []byte) (*DriveFile, error) {
	tok, err := c.accessToken(ctx)
	if err != nil {
		return nil, err
	}

	if existingID != "" {
		u := fmt.Sprintf("%s/files/%s?uploadType=media&fields=id,name,modifiedTime", c.uploadBaseURL, url.PathEscape(existingID))
		req, err := http.NewRequestWithContext(ctx, http.MethodPatch, u, bytes.NewReader(payload))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", "Bearer "+tok)
		req.Header.Set("Content-Type", "application/json; charset=UTF-8")
		resp, err := c.httpClient.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			var out DriveFile
			if err := json.Unmarshal(raw, &out); err != nil {
				return nil, err
			}
			return &out, nil
		}
		if resp.StatusCode != http.StatusNotFound {
			return nil, fmt.Errorf("更新同步文件失败: HTTP %d", resp.StatusCode)
		}
	}

	// Create new via resumable upload using a temp file so the exact same resumable path is used.
	tmp, err := os.CreateTemp("", "muse-tv-sync-*.json")
	if err != nil {
		return nil, err
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	if _, err := tmp.Write(payload); err != nil {
		_ = tmp.Close()
		return nil, err
	}
	if err := tmp.Close(); err != nil {
		return nil, err
	}
	return c.ResumableUpload(ctx, ResumableUploadOpts{
		FolderID: folderID,
		Name:     name,
		FilePath: tmpPath,
		MIME:     "application/json",
	})
}

func detectDriveMIME(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".mp4":
		return "video/mp4"
	case ".mov":
		return "video/quicktime"
	case ".webm":
		return "video/webm"
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".webp":
		return "image/webp"
	case ".json":
		return "application/json"
	}
	if detected := mime.TypeByExtension(filepath.Ext(path)); detected != "" {
		return detected
	}
	return "application/octet-stream"
}
