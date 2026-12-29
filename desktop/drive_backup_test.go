package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

type memoryDriveSecrets struct {
	mu   sync.Mutex
	data map[string]string
}

func newMemoryDriveSecrets() *memoryDriveSecrets {
	return &memoryDriveSecrets{data: map[string]string{}}
}

func (m *memoryDriveSecrets) Get(key string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	v, ok := m.data[key]
	if !ok {
		return "", os.ErrNotExist
	}
	return v, nil
}

func (m *memoryDriveSecrets) Set(key, value string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.data[key] = value
	return nil
}

func (m *memoryDriveSecrets) Delete(key string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.data, key)
	return nil
}

// mockDriveServer simulates Google OAuth2 token endpoint and Drive v3 API + resumable upload.
type mockDriveServer struct {
	mu            sync.Mutex
	server        *httptest.Server
	files         map[string]*mockDriveFile
	sessions      map[string]*mockUploadSession
	nextID        int
	uploadCount   int
	failNextQuery bool
	failUpload    bool
}

type mockDriveFile struct {
	ID            string
	Name          string
	MimeType      string
	ParentID      string
	AppProperties map[string]string
	Content       []byte
}

type mockUploadSession struct {
	Name          string
	ParentID      string
	MimeType      string
	AppProperties map[string]string
	Total         int64
	Buf           bytes.Buffer
	Chunks        int
}

func newMockDriveServer(t *testing.T) *mockDriveServer {
	t.Helper()
	m := &mockDriveServer{
		files:    map[string]*mockDriveFile{},
		sessions: map[string]*mockUploadSession{},
	}
	m.server = httptest.NewServer(http.HandlerFunc(m.handle))
	t.Cleanup(m.server.Close)
	return m
}

func (m *mockDriveServer) newClient(t *testing.T, secrets *memoryDriveSecrets) *GoogleDriveClient {
	t.Helper()
	cfgPath := filepath.Join(t.TempDir(), "google_drive.json")
	c := NewGoogleDriveClient(cfgPath, secrets)
	c.authURL = m.server.URL + "/oauth/auth"
	c.tokenURL = m.server.URL + "/oauth/token"
	c.apiBaseURL = m.server.URL + "/drive/v3"
	c.uploadBaseURL = m.server.URL + "/upload/drive/v3"
	c.httpClient = m.server.Client()
	c.openBrowser = func(string) error { return nil }
	return c
}

func (m *mockDriveServer) handle(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.URL.Path == "/oauth/token" && r.Method == http.MethodPost:
		m.handleToken(w, r)
	case r.URL.Path == "/drive/v3/files" && r.Method == http.MethodGet:
		m.handleListFiles(w, r)
	case r.URL.Path == "/drive/v3/files" && r.Method == http.MethodPost:
		m.handleCreateMetadata(w, r)
	case strings.HasPrefix(r.URL.Path, "/drive/v3/files/") && r.Method == http.MethodGet:
		m.handleDownloadFile(w, r)
	case r.URL.Path == "/upload/drive/v3/files" && r.Method == http.MethodPost:
		m.handleInitResumable(w, r)
	case strings.HasPrefix(r.URL.Path, "/upload/session/") && r.Method == http.MethodPut:
		m.handleUploadChunk(w, r)
	case strings.HasPrefix(r.URL.Path, "/upload/drive/v3/files/") && r.Method == http.MethodPatch:
		m.handlePatchMedia(w, r)
	default:
		http.NotFound(w, r)
	}
}

func (m *mockDriveServer) handleToken(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	grant := r.FormValue("grant_type")
	if grant == "authorization_code" {
		if r.FormValue("code") == "" || r.FormValue("code_verifier") == "" {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"invalid_grant"}`))
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token":  "mock-access-token",
			"expires_in":    3600,
			"refresh_token": "mock-refresh-token",
			"token_type":    "Bearer",
		})
		return
	}
	if grant == "refresh_token" {
		if r.FormValue("refresh_token") == "" {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"invalid_grant"}`))
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token": "mock-access-token-refreshed",
			"expires_in":   3600,
			"token_type":   "Bearer",
		})
		return
	}
	w.WriteHeader(http.StatusBadRequest)
}

func (m *mockDriveServer) handleListFiles(w http.ResponseWriter, r *http.Request) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.failNextQuery {
		m.failNextQuery = false
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	q := r.URL.Query().Get("q")
	var matched []DriveFile
	for _, f := range m.files {
		if strings.Contains(q, "application/vnd.google-apps.folder") {
			if f.MimeType == "application/vnd.google-apps.folder" && strings.Contains(q, fmt.Sprintf("name='%s'", f.Name)) {
				matched = append(matched, DriveFile{ID: f.ID, Name: f.Name, MimeType: f.MimeType})
			}
			continue
		}
		if strings.Contains(q, "muse_tv_sha256") {
			if h := f.AppProperties["muse_tv_sha256"]; h != "" && strings.Contains(q, h) {
				matched = append(matched, DriveFile{ID: f.ID, Name: f.Name, AppProperties: f.AppProperties})
			}
			continue
		}
		if strings.Contains(q, fmt.Sprintf("name='%s'", f.Name)) {
			matched = append(matched, DriveFile{ID: f.ID, Name: f.Name, MimeType: f.MimeType})
		}
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"files": matched})
}

func (m *mockDriveServer) handleCreateMetadata(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name     string `json:"name"`
		MimeType string `json:"mimeType"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.nextID++
	id := fmt.Sprintf("folder-%d", m.nextID)
	m.files[id] = &mockDriveFile{ID: id, Name: body.Name, MimeType: body.MimeType}
	_ = json.NewEncoder(w).Encode(DriveFile{ID: id, Name: body.Name, MimeType: body.MimeType})
}

func (m *mockDriveServer) handleDownloadFile(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, "/drive/v3/files/")
	m.mu.Lock()
	f, ok := m.files[id]
	m.mu.Unlock()
	if !ok {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(f.Content)
}

func (m *mockDriveServer) handleInitResumable(w http.ResponseWriter, r *http.Request) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var meta struct {
		Name          string            `json:"name"`
		Parents       []string          `json:"parents"`
		AppProperties map[string]string `json:"appProperties"`
	}
	if err := json.NewDecoder(r.Body).Decode(&meta); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	if m.failUpload && meta.Name != driveSyncFileName {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	var total int64
	_, _ = fmt.Sscanf(r.Header.Get("X-Upload-Content-Length"), "%d", &total)
	parent := ""
	if len(meta.Parents) > 0 {
		parent = meta.Parents[0]
	}
	m.nextID++
	sessID := fmt.Sprintf("sess-%d", m.nextID)
	m.sessions[sessID] = &mockUploadSession{
		Name:          meta.Name,
		ParentID:      parent,
		MimeType:      r.Header.Get("X-Upload-Content-Type"),
		AppProperties: meta.AppProperties,
		Total:         total,
	}
	w.Header().Set("Location", m.server.URL+"/upload/session/"+sessID)
	w.WriteHeader(http.StatusOK)
}

func (m *mockDriveServer) handleUploadChunk(w http.ResponseWriter, r *http.Request) {
	sessID := strings.TrimPrefix(r.URL.Path, "/upload/session/")
	chunk, err := io.ReadAll(r.Body)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	sess, ok := m.sessions[sessID]
	if !ok {
		http.NotFound(w, r)
		return
	}
	sess.Chunks++
	_, _ = sess.Buf.Write(chunk)
	if int64(sess.Buf.Len()) < sess.Total {
		w.WriteHeader(http.StatusPermanentRedirect) // 308 Resume Incomplete
		return
	}
	m.nextID++
	id := fmt.Sprintf("file-%d", m.nextID)
	m.uploadCount++
	m.files[id] = &mockDriveFile{
		ID:            id,
		Name:          sess.Name,
		MimeType:      sess.MimeType,
		ParentID:      sess.ParentID,
		AppProperties: sess.AppProperties,
		Content:       append([]byte(nil), sess.Buf.Bytes()...),
	}
	delete(m.sessions, sessID)
	_ = json.NewEncoder(w).Encode(DriveFile{
		ID:            id,
		Name:          sess.Name,
		MimeType:      sess.MimeType,
		AppProperties: sess.AppProperties,
	})
}

func (m *mockDriveServer) handlePatchMedia(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, "/upload/drive/v3/files/")
	data, err := io.ReadAll(r.Body)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	f, ok := m.files[id]
	if !ok {
		http.NotFound(w, r)
		return
	}
	f.Content = data
	_ = json.NewEncoder(w).Encode(DriveFile{ID: f.ID, Name: f.Name})
}

func TestDriveConfigureValidationAndSecretIsolation(t *testing.T) {
	srv := newMockDriveServer(t)
	secrets := newMemoryDriveSecrets()
	client := srv.newClient(t, secrets)

	if _, err := client.Configure("", "", ""); err == nil {
		t.Fatal("expected error for empty client_id")
	}
	if _, err := client.Configure("bad client id", "", ""); err == nil {
		t.Fatal("expected error for whitespace client_id")
	}
	if _, err := client.Configure("valid-client.apps.googleusercontent.com", "", "bad/folder"); err == nil {
		t.Fatal("expected error for slash in folder name")
	}

	cfg, err := client.Configure("valid-client.apps.googleusercontent.com", "super-secret-xyz", "MuseTV")
	if err != nil {
		t.Fatalf("unexpected configure error: %v", err)
	}
	if cfg.ClientID != "valid-client.apps.googleusercontent.com" || cfg.FolderName != "MuseTV" {
		t.Fatalf("unexpected config: %+v", cfg)
	}
	if !client.HasClientSecret() {
		t.Fatal("expected client_secret to be stored in secret store")
	}

	raw, err := os.ReadFile(client.configPath)
	if err != nil {
		t.Fatalf("read config file: %v", err)
	}
	if strings.Contains(string(raw), "super-secret-xyz") {
		t.Fatal("client_secret leaked into plaintext google_drive.json")
	}
	info, err := os.Stat(client.configPath)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		if perm := info.Mode().Perm(); perm != 0o600 {
			t.Fatalf("expected 0600 permissions on google_drive.json, got %o", perm)
		}
	}
}

func TestDrivePKCELoopbackLoginAndStateCheck(t *testing.T) {
	srv := newMockDriveServer(t)
	secrets := newMemoryDriveSecrets()
	client := srv.newClient(t, secrets)

	if _, err := client.Configure("client-123.apps.googleusercontent.com", "sec-123", "MuseTV"); err != nil {
		t.Fatal(err)
	}

	done := make(chan error, 1)
	authURL, err := client.BeginLogin(func(err error) { done <- err })
	if err != nil {
		t.Fatalf("BeginLogin failed: %v", err)
	}

	parsed, err := url.Parse(authURL)
	if err != nil {
		t.Fatalf("parse authURL: %v", err)
	}
	q := parsed.Query()
	if q.Get("scope") != driveScope {
		t.Fatalf("unexpected scope: %s", q.Get("scope"))
	}
	if q.Get("code_challenge_method") != "S256" || q.Get("code_challenge") == "" {
		t.Fatal("missing PKCE S256 challenge")
	}
	redirectURI := q.Get("redirect_uri")
	state := q.Get("state")

	// Simulate valid callback from Google
	cbResp, err := http.Get(fmt.Sprintf("%s?code=auth-code-99&state=%s", redirectURI, url.QueryEscape(state)))
	if err != nil {
		t.Fatalf("callback request failed: %v", err)
	}
	_ = cbResp.Body.Close()
	if cbResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 callback, got %d", cbResp.StatusCode)
	}

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("login callback error: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for login completion")
	}

	if !client.IsAuthorized() {
		t.Fatal("expected client to be authorized after callback")
	}
	if tok, err := secrets.Get(driveRefreshTokenKey); err != nil || tok != "mock-refresh-token" {
		t.Fatalf("expected refresh_token in secret store, got %q (%v)", tok, err)
	}
}

func TestDriveResumableUploadAndHashDedup(t *testing.T) {
	srv := newMockDriveServer(t)
	secrets := newMemoryDriveSecrets()
	_ = secrets.Set(driveRefreshTokenKey, "mock-refresh-token")
	client := srv.newClient(t, secrets)
	client.chunkSize = 1024 // small chunks to exercise 308 Resume Incomplete
	if _, err := client.Configure("client-123.apps.googleusercontent.com", "", "MuseTV"); err != nil {
		t.Fatal(err)
	}

	store := openTestStore(t, t.TempDir())
	proj, err := store.AddProject("古风短剧", ProjectKindSeries)
	if err != nil {
		t.Fatal(err)
	}

	// Add a multi-chunk video (> 1024 bytes) and a cover image, plus a duplicate video with same content.
	videoData := bytes.Repeat([]byte("MP4DATA!"), 400) // 3200 bytes -> 4 chunks
	coverData := []byte("PNGCOVERDATA")
	if _, err := store.AddAsset(proj.ID, "第一集成片", "video/mp4", videoData, map[string]any{"source": "muse-tv"}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.AddAsset(proj.ID, "第一集封面", "image/png", coverData, map[string]any{"source": "cover"}); err != nil {
		t.Fatal(err)
	}
	// Duplicate rendered file on disk with identical video bytes
	renderDir := filepath.Join(store.Root(), "renders", "r1")
	if err := os.MkdirAll(renderDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(renderDir, "dup.mp4"), videoData, 0o600); err != nil {
		t.Fatal(err)
	}

	svc := NewDriveBackupService(store, client)
	if _, err := svc.StartBackup(); err != nil {
		t.Fatalf("StartBackup failed: %v", err)
	}
	svc.WaitBackup()

	st := svc.Status()
	if st.Phase != "done" || st.LastError != "" {
		t.Fatalf("expected clean backup completion, got phase=%s err=%q", st.Phase, st.LastError)
	}
	// 2 unique files (video + cover); dup.mp4 deduplicated before upload
	if st.TotalFiles != 2 || st.UploadedFiles != 2 || st.SkippedFiles != 0 {
		t.Fatalf("unexpected first backup counts: total=%d uploaded=%d skipped=%d", st.TotalFiles, st.UploadedFiles, st.SkippedFiles)
	}

	// Second backup run on a fresh service instance should skip both via remote manifest/hash dedup.
	uploadsAfterFirst := srv.uploadCount
	svc2 := NewDriveBackupService(store, client)
	if _, err := svc2.StartBackup(); err != nil {
		t.Fatalf("second StartBackup failed: %v", err)
	}
	svc2.WaitBackup()

	st2 := svc2.Status()
	if st2.UploadedFiles != 0 || st2.SkippedFiles != 2 {
		t.Fatalf("expected 0 uploaded / 2 skipped on dedup run, got uploaded=%d skipped=%d", st2.UploadedFiles, st2.SkippedFiles)
	}
	if srv.uploadCount != uploadsAfterFirst {
		t.Fatalf("expected no new media uploads on dedup run (before=%d after=%d)", uploadsAfterFirst, srv.uploadCount)
	}
}

func TestDriveSyncProgressDeterministicMerge(t *testing.T) {
	srv := newMockDriveServer(t)
	secrets := newMemoryDriveSecrets()
	_ = secrets.Set(driveRefreshTokenKey, "mock-refresh-token")
	client := srv.newClient(t, secrets)
	if _, err := client.Configure("client-123.apps.googleusercontent.com", "", "MuseTV"); err != nil {
		t.Fatal(err)
	}

	store := openTestStore(t, t.TempDir())
	proj, err := store.AddProject("星际漫游", ProjectKindSeries)
	if err != nil {
		t.Fatal(err)
	}
	ep1, err := store.AddEpisode(EpisodeDraft{ProjectID: proj.ID, Number: 1, Title: "旧标题"})
	if err != nil {
		t.Fatal(err)
	}

	// Seed a remote muse-tv-sync-state.json with a newer timestamp for ep1 and an extra remote episode.
	folderID, err := client.EnsureFolder(context.Background(), "MuseTV")
	if err != nil {
		t.Fatal(err)
	}
	futureTime := time.Now().UTC().Add(2 * time.Hour).Format(time.RFC3339)
	remoteState := DriveSyncState{
		SchemaVersion: 1,
		UpdatedAt:     futureTime,
		Projects: map[string]DriveSyncProject{
			"remote-proj": {ID: "remote-proj", Name: "远端项目", Kind: ProjectKindClip, UpdatedAt: futureTime},
		},
		Episodes: map[string]DriveSyncEpisode{
			ep1.ID: {
				ID:        ep1.ID,
				ProjectID: proj.ID,
				Number:    1,
				Title:     "云端更新标题",
				Status:    "done",
				UpdatedAt: futureTime,
			},
			"remote-ep": {
				ID:        "remote-ep",
				ProjectID: "remote-proj",
				Number:    1,
				Title:     "远端第一集",
				Status:    "making",
				UpdatedAt: futureTime,
			},
		},
		Manifest: map[string]DriveManifestItem{
			"abc123": {SHA256: "abc123", FileID: "f-remote", Name: "clip.mp4", Kind: "video", UploadedAt: futureTime},
		},
	}
	rawRemote, _ := json.Marshal(remoteState)
	if _, err := client.UpsertJSONFile(context.Background(), folderID, "", driveSyncFileName, rawRemote); err != nil {
		t.Fatal(err)
	}

	svc := NewDriveBackupService(store, client)
	res, err := svc.SyncProgress()
	if err != nil {
		t.Fatalf("SyncProgress failed: %v", err)
	}
	if res.ProjectCount != 2 || res.EpisodeCount != 2 || res.ManifestCount != 1 || res.UpdatedEpisodes != 1 {
		t.Fatalf("unexpected sync result: %+v", res)
	}

	updatedEp, err := store.Episode(ep1.ID)
	if err != nil {
		t.Fatal(err)
	}
	if updatedEp.Title != "云端更新标题" || updatedEp.Status != "done" {
		t.Fatalf("expected local episode to be updated non-destructively from newer remote, got title=%q status=%q", updatedEp.Title, updatedEp.Status)
	}
}

func TestDriveErrorHandling(t *testing.T) {
	srv := newMockDriveServer(t)
	secrets := newMemoryDriveSecrets()
	client := srv.newClient(t, secrets)
	store := openTestStore(t, t.TempDir())
	svc := NewDriveBackupService(store, client)

	// Unauthorized backup / sync must fail cleanly
	if _, err := svc.StartBackup(); err == nil {
		t.Fatal("expected error when starting backup without authorization")
	}
	if _, err := svc.SyncProgress(); err == nil {
		t.Fatal("expected error when syncing without authorization")
	}

	// Authorize and simulate server error on folder query
	_, _ = client.Configure("client-123.apps.googleusercontent.com", "", "MuseTV")
	_ = secrets.Set(driveRefreshTokenKey, "mock-refresh-token")
	srv.failNextQuery = true

	if _, err := svc.SyncProgress(); err == nil {
		t.Fatal("expected error on Drive API 500")
	}
	if st := svc.Status(); st.LastError == "" {
		t.Fatal("expected LastError to be populated after failure")
	}

	// Logout clears authorization
	st, err := svc.Logout()
	if err != nil {
		t.Fatalf("Logout failed: %v", err)
	}
	if st.Authorized {
		t.Fatal("expected Authorized=false after Logout")
	}
}

func TestDriveFolderURLHistoryRetryAndPersistence(t *testing.T) {
	srv := newMockDriveServer(t)
	secrets := newMemoryDriveSecrets()
	_ = secrets.Set(driveRefreshTokenKey, "mock-refresh-token")
	client := srv.newClient(t, secrets)
	if _, err := client.Configure("client-123.apps.googleusercontent.com", "secret-val-999", "MuseTV"); err != nil {
		t.Fatal(err)
	}

	store := openTestStore(t, t.TempDir())
	proj, err := store.AddProject("测试短剧", ProjectKindSeries)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.AddAsset(proj.ID, "成片A", "video/mp4", []byte("VIDEO-A-BYTES"), map[string]any{"source": "muse-tv"}); err != nil {
		t.Fatal(err)
	}

	svc := NewDriveBackupService(store, client)
	// Before folder is created, folderUrl is empty and 1 file is not backed up.
	st0 := svc.Status()
	if st0.FolderURL != "" {
		t.Fatalf("expected empty FolderURL before folder creation, got %q", st0.FolderURL)
	}
	if st0.NotBackedUpCount != 1 || st0.BackedUpCount != 0 {
		t.Fatalf("expected 0 backed up / 1 not backed up, got %d / %d", st0.BackedUpCount, st0.NotBackedUpCount)
	}

	// Simulate upload failure -> failures list populated, retryable.
	srv.failUpload = true
	if _, err := svc.StartBackup(); err != nil {
		t.Fatalf("StartBackup failed: %v", err)
	}
	svc.WaitBackup()

	stFail := svc.Status()
	if stFail.FolderID == "" || stFail.FolderURL != "https://drive.google.com/drive/folders/"+stFail.FolderID {
		t.Fatalf("expected valid FolderURL, got id=%q url=%q", stFail.FolderID, stFail.FolderURL)
	}
	if stFail.FailedFiles != 1 || len(stFail.Failures) != 1 {
		t.Fatalf("expected 1 failure, got failedFiles=%d failures=%+v", stFail.FailedFiles, stFail.Failures)
	}
	if len(stFail.History) != 1 || stFail.History[0].Status != "partial" || stFail.History[0].Action != "backup" {
		t.Fatalf("unexpected history after failed backup: %+v", stFail.History)
	}

	// Retry failed items after server recovers.
	srv.failUpload = false
	if _, err := svc.RetryFailed(); err != nil {
		t.Fatalf("RetryFailed failed: %v", err)
	}
	svc.WaitBackup()

	stRetry := svc.Status()
	if stRetry.FailedFiles != 0 || len(stRetry.Failures) != 0 || stRetry.UploadedFiles != 1 {
		t.Fatalf("expected retry to succeed cleanly, got failed=%d uploaded=%d failures=%+v", stRetry.FailedFiles, stRetry.UploadedFiles, stRetry.Failures)
	}
	if stRetry.BackedUpCount != 1 || stRetry.NotBackedUpCount != 0 {
		t.Fatalf("expected 1 backed up / 0 not backed up, got %d / %d", stRetry.BackedUpCount, stRetry.NotBackedUpCount)
	}
	if stRetry.LastBackupAt == "" || stRetry.LastSyncAt == "" || stRetry.LastSyncSummary == "" {
		t.Fatalf("expected persisted timestamps & sync summary, got backup=%q sync=%q summary=%q", stRetry.LastBackupAt, stRetry.LastSyncAt, stRetry.LastSyncSummary)
	}
	if len(stRetry.History) != 2 || stRetry.History[0].Action != "retry" || stRetry.History[0].Status != "ok" {
		t.Fatalf("expected retry record at history[0], got %+v", stRetry.History)
	}

	// Ring buffer cap at 10 runs + persistence across service restart.
	for i := 0; i < 12; i++ {
		if _, err := svc.SyncProgress(); err != nil {
			t.Fatalf("SyncProgress %d failed: %v", i, err)
		}
	}
	reloaded := NewDriveBackupService(store, client)
	stReloaded := reloaded.Status()
	if len(stReloaded.History) != driveHistoryLimit {
		t.Fatalf("expected history ring buffer capped at %d, got %d", driveHistoryLimit, len(stReloaded.History))
	}
	if stReloaded.LastBackupAt == "" || stReloaded.LastSyncAt == "" || stReloaded.LastSyncSummary == "" {
		t.Fatalf("expected state to persist across restarts: %+v", stReloaded)
	}
	if stReloaded.BackedUpCount != 1 || stReloaded.NotBackedUpCount != 0 {
		t.Fatalf("expected backed-up counts to persist across restarts, got %d / %d", stReloaded.BackedUpCount, stReloaded.NotBackedUpCount)
	}
}

func TestDriveTelemetryAndDiagnosticsRedaction(t *testing.T) {
	srv := newMockDriveServer(t)
	secrets := newMemoryDriveSecrets()
	client := srv.newClient(t, secrets)
	store := openTestStore(t, t.TempDir())
	svc := NewDriveBackupService(store, client)

	var mu sync.Mutex
	var events []DriveTelemetryEvent
	svc.setTelemetryHook(func(ev DriveTelemetryEvent) {
		mu.Lock()
		events = append(events, ev)
		mu.Unlock()
	})

	const (
		secretVal = "TOP-SECRET-CLIENT-999"
		authCode  = "SUPER-SECRET-AUTH-CODE-777"
	)

	// 1. Configure emits drive.config_saved
	if _, err := svc.Configure(DriveConfigureInput{
		ClientID:     "client-123.apps.googleusercontent.com",
		ClientSecret: secretVal,
		FolderName:   "MuseTV",
	}); err != nil {
		t.Fatal(err)
	}

	// 2. Login flow emits drive.login_started + drive.login_succeeded
	loginRes, err := svc.BeginLogin()
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := url.Parse(loginRes.AuthURL)
	if err != nil {
		t.Fatal(err)
	}
	cbURL := fmt.Sprintf("%s?code=%s&state=%s", parsed.Query().Get("redirect_uri"), authCode, url.QueryEscape(parsed.Query().Get("state")))
	resp, err := http.Get(cbURL)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()

	deadline := time.Now().Add(3 * time.Second)
	for !client.IsAuthorized() && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if !client.IsAuthorized() {
		t.Fatal("expected login to succeed")
	}

	// 3. Backup emits drive.backup_started + drive.sync_finished + drive.backup_finished
	if _, err := svc.StartBackup(); err != nil {
		t.Fatal(err)
	}
	svc.WaitBackup()

	// 4. Failed login attempt (unconfigured client) emits drive.login_failed
	client2 := srv.newClient(t, newMemoryDriveSecrets())
	svc2 := NewDriveBackupService(store, client2)
	svc2.setTelemetryHook(func(ev DriveTelemetryEvent) {
		mu.Lock()
		events = append(events, ev)
		mu.Unlock()
	})
	if _, err := svc2.BeginLogin(); err == nil {
		t.Fatal("expected BeginLogin without client_id to fail")
	}

	// Verify all 7 required telemetry event names were emitted
	seen := map[string]bool{}
	mu.Lock()
	evJSON, _ := json.Marshal(events)
	for _, ev := range events {
		seen[ev.Event] = true
	}
	mu.Unlock()
	for _, want := range []string{
		"drive.config_saved",
		"drive.login_started",
		"drive.login_succeeded",
		"drive.login_failed",
		"drive.backup_started",
		"drive.backup_finished",
		"drive.sync_finished",
	} {
		if !seen[want] {
			t.Errorf("missing expected telemetry event %q (got %v)", want, seen)
		}
	}

	// Verify zero secrets in telemetry, persisted config, and feedback diagnostics payload
	if strings.Contains(string(evJSON), secretVal) || strings.Contains(string(evJSON), authCode) || strings.Contains(string(evJSON), "mock-refresh-token") {
		t.Fatalf("secret leaked into telemetry events: %s", string(evJSON))
	}

	rawCfg, err := os.ReadFile(client.configPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(rawCfg), secretVal) || strings.Contains(string(rawCfg), authCode) || strings.Contains(string(rawCfg), "mock-refresh-token") {
		t.Fatalf("secret leaked into google_drive.json: %s", string(rawCfg))
	}

	// Verify feedback diagnostics payload contains Drive health summary and no secrets
	app := &App{engine: &Engine{store: store, drive: svc}}
	fb := app.buildFeedbackPayload("bug", "sync issue", "details", "")
	fbJSON, _ := json.Marshal(fb)
	if strings.Contains(string(fbJSON), secretVal) || strings.Contains(string(fbJSON), authCode) || strings.Contains(string(fbJSON), "mock-refresh-token") {
		t.Fatalf("secret leaked into feedback diagnostics: %s", string(fbJSON))
	}
	diagMap, ok := fb["diagnostics"].(map[string]any)
	if !ok {
		t.Fatalf("expected diagnostics map in feedback payload, got %T", fb["diagnostics"])
	}
	driveDiag, ok := diagMap["drive"].(DriveDiagnostics)
	if !ok {
		t.Fatalf("expected DriveDiagnostics in diagnostics.drive, got %T", diagMap["drive"])
	}
	if !driveDiag.Configured || !driveDiag.Connected || driveDiag.LastBackupAt == "" || driveDiag.LastSyncAt == "" {
		t.Fatalf("unexpected DriveDiagnostics: %+v", driveDiag)
	}

	// Verify redactDriveError scrubs query/secret tokens
	redacted := redactDriveError("oauth failed: client_secret=abc123&refresh_token=xyz&code=999")
	if strings.Contains(redacted, "abc123") || strings.Contains(redacted, "xyz") || strings.Contains(redacted, "999") {
		t.Fatalf("redactDriveError failed to scrub secrets: %q", redacted)
	}
}
