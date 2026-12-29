package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

const driveHistoryLimit = 10

// DriveFailure records a single failed file during a backup run.
type DriveFailure struct {
	File   string `json:"file"`
	Reason string `json:"reason"`
}

// DriveRunRecord stores one backup/sync run in the local non-secret ring buffer (max 10).
type DriveRunRecord struct {
	Timestamp  string `json:"timestamp"`
	Action     string `json:"action"` // backup | sync | retry
	Status     string `json:"status"` // ok | partial | error | stopped
	Uploaded   int    `json:"uploaded"`
	Skipped    int    `json:"skipped"`
	Failed     int    `json:"failed"`
	Merged     int    `json:"merged"`
	Bytes      int64  `json:"bytes"`
	DurationMS int64  `json:"duration_ms"`
	Error      string `json:"error,omitempty"`
}

// DriveTelemetryEvent is a structured non-secret log/telemetry event for Drive operations.
type DriveTelemetryEvent struct {
	Event      string `json:"event"`
	Timestamp  string `json:"ts"`
	DurationMS int64  `json:"duration_ms,omitempty"`
	Uploaded   int    `json:"uploaded,omitempty"`
	Skipped    int    `json:"skipped,omitempty"`
	Failed     int    `json:"failed,omitempty"`
	Merged     int    `json:"merged,omitempty"`
	Bytes      int64  `json:"bytes,omitempty"`
	ErrorCode  string `json:"error_code,omitempty"`
}

// DriveDiagnostics is a non-secret health summary attached to diagnostics/feedback payloads.
type DriveDiagnostics struct {
	Configured   bool   `json:"configured"`
	Connected    bool   `json:"connected"`
	BackedUp     int    `json:"backed_up"`
	NotBackedUp  int    `json:"not_backed_up"`
	LastBackupAt string `json:"last_backup_at,omitempty"`
	LastSyncAt   string `json:"last_sync_at,omitempty"`
	LastError    string `json:"last_error,omitempty"`
}

// DriveStatus reports Google Drive configuration, authorization, backup progress, and sync state.
type DriveStatus struct {
	Configured       bool             `json:"configured"`
	ClientID         string           `json:"clientId"`
	HasClientSecret  bool             `json:"hasClientSecret"`
	Authorized       bool             `json:"authorized"`
	LoginPending     bool             `json:"loginPending"`
	FolderName       string           `json:"folderName"`
	FolderID         string           `json:"folderId"`
	FolderURL        string           `json:"folderUrl"`
	Running          bool             `json:"running"`
	Phase            string           `json:"phase"`
	CurrentFile      string           `json:"currentFile"`
	CurrentFileSent  int64            `json:"currentFileSent"`
	CurrentFileSize  int64            `json:"currentFileSize"`
	TotalFiles       int              `json:"totalFiles"`
	ProcessedFiles   int              `json:"processedFiles"`
	UploadedFiles    int              `json:"uploadedFiles"`
	SkippedFiles     int              `json:"skippedFiles"`
	FailedFiles      int              `json:"failedFiles"`
	BytesUploaded    int64            `json:"bytesUploaded"`
	BytesTotal       int64            `json:"bytesTotal"`
	BackedUpCount    int              `json:"backedUpCount"`
	NotBackedUpCount int              `json:"notBackedUpCount"`
	LastBackupAt     string           `json:"lastBackupAt"`
	LastSyncAt       string           `json:"lastSyncAt"`
	LastSyncSummary  string           `json:"lastSyncSummary"`
	LastError        string           `json:"lastError"`
	Failures         []DriveFailure   `json:"failures"`
	History          []DriveRunRecord `json:"history"`
}

// DriveConfigureInput is the payload from the UI to save Google Drive OAuth settings.
type DriveConfigureInput struct {
	ClientID     string `json:"clientId"`
	ClientSecret string `json:"clientSecret"`
	FolderName   string `json:"folderName"`
}

// DriveLoginResult is returned by DriveBeginLogin.
type DriveLoginResult struct {
	AuthURL string `json:"authUrl"`
	Status  string `json:"status"`
}

// DriveSyncResult summarizes a cloud progress sync operation.
type DriveSyncResult struct {
	SyncedAt        string `json:"syncedAt"`
	ProjectCount    int    `json:"projectCount"`
	EpisodeCount    int    `json:"episodeCount"`
	ManifestCount   int    `json:"manifestCount"`
	UpdatedEpisodes int    `json:"updatedEpisodes"`
}

// DriveSyncState is the non-secret JSON document stored as muse-tv-sync-state.json in Drive.
type DriveSyncState struct {
	SchemaVersion int                          `json:"schema_version"`
	UpdatedAt     string                       `json:"updated_at"`
	Projects      map[string]DriveSyncProject  `json:"projects"`
	Episodes      map[string]DriveSyncEpisode  `json:"episodes"`
	Manifest      map[string]DriveManifestItem `json:"manifest"`
}

// DriveSyncProject is non-secret project progress metadata.
type DriveSyncProject struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Kind          string `json:"kind,omitempty"`
	WorkspaceID   string `json:"workspace_id,omitempty"`
	WorkspaceName string `json:"workspace_name,omitempty"`
	CreatedAt     string `json:"created_at,omitempty"`
	UpdatedAt     string `json:"updated_at"`
}

// DriveSyncEpisode is non-secret episode progress metadata.
type DriveSyncEpisode struct {
	ID              string `json:"id"`
	ProjectID       string `json:"project_id"`
	Number          int    `json:"number"`
	Title           string `json:"title"`
	Summary         string `json:"summary,omitempty"`
	Status          string `json:"status,omitempty"`
	ShotCount       int    `json:"shot_count"`
	DoneShotCount   int    `json:"done_shot_count"`
	PublishPlatform string `json:"publish_platform,omitempty"`
	PublishURL      string `json:"publish_url,omitempty"`
	UpdatedAt       string `json:"updated_at"`
}

// DriveManifestItem records a backed-up media file keyed by SHA-256 content hash.
type DriveManifestItem struct {
	SHA256       string `json:"sha256"`
	FileID       string `json:"file_id"`
	Name         string `json:"name"`
	RelativePath string `json:"relative_path,omitempty"`
	ProjectID    string `json:"project_id,omitempty"`
	AssetID      string `json:"asset_id,omitempty"`
	Kind         string `json:"kind"` // video | cover
	Size         int64  `json:"size"`
	MIME         string `json:"mime"`
	UploadedAt   string `json:"uploaded_at"`
}

type backupCandidate struct {
	Path         string
	Name         string
	RelativePath string
	ProjectID    string
	AssetID      string
	Kind         string // video | cover
	MIME         string
	Size         int64
	SHA256       string
}

type cachedFileHash struct {
	size        int64
	modUnixNano int64
	sha256      string
}

// DriveBackupService coordinates Google Drive media backups and cloud progress sync.
type DriveBackupService struct {
	mu sync.Mutex

	store   *StudioStore
	client  *GoogleDriveClient
	emit    func(DriveStatus)
	onEvent func(DriveTelemetryEvent)

	cancel context.CancelFunc
	doneCh chan struct{}

	phase           string
	currentFile     string
	currentFileSent int64
	currentFileSize int64
	totalFiles      int
	uploadedFiles   int
	skippedFiles    int
	failedFiles     int
	bytesUploaded   int64
	bytesTotal      int64
	lastBackupAt    string
	lastSyncAt      string
	lastSyncSummary string
	lastError       string
	failures        []DriveFailure
	history         []DriveRunRecord
	manifest        map[string]DriveManifestItem
	backedUpHashes  map[string]bool
	hashCache       map[string]cachedFileHash
}

// NewDriveBackupService creates a backup service bound to a StudioStore and GoogleDriveClient.
func NewDriveBackupService(store *StudioStore, client *GoogleDriveClient) *DriveBackupService {
	if client == nil {
		client = NewGoogleDriveClient("", nil)
	}
	svc := &DriveBackupService{
		store:          store,
		client:         client,
		phase:          "idle",
		manifest:       map[string]DriveManifestItem{},
		backedUpHashes: map[string]bool{},
		hashCache:      map[string]cachedFileHash{},
	}
	if cfg, err := client.LoadConfig(); err == nil {
		svc.lastBackupAt = cfg.LastBackupAt
		svc.lastSyncAt = cfg.LastSyncAt
		svc.lastSyncSummary = cfg.LastSyncSummary
		svc.lastError = redactDriveError(cfg.LastError)
		if len(cfg.History) > 0 {
			limit := len(cfg.History)
			if limit > driveHistoryLimit {
				limit = driveHistoryLimit
			}
			svc.history = append([]DriveRunRecord(nil), cfg.History[:limit]...)
		}
		for _, h := range cfg.BackedUpHashes {
			if strings.TrimSpace(h) != "" {
				svc.backedUpHashes[h] = true
			}
		}
	}
	return svc
}

func (s *DriveBackupService) setEmitter(fn func(DriveStatus)) {
	s.mu.Lock()
	s.emit = fn
	s.mu.Unlock()
}

func (s *DriveBackupService) setTelemetryHook(fn func(DriveTelemetryEvent)) {
	s.mu.Lock()
	s.onEvent = fn
	s.mu.Unlock()
}

func (s *DriveBackupService) emitTelemetry(ev DriveTelemetryEvent) {
	if ev.Timestamp == "" {
		ev.Timestamp = nowISO()
	}
	if raw, err := json.Marshal(ev); err == nil {
		log.Printf("[drive] %s", string(raw))
	}
	s.mu.Lock()
	hook := s.onEvent
	s.mu.Unlock()
	if hook != nil {
		hook(ev)
	}
}

var driveSecretParamRe = regexp.MustCompile(`(?i)(client_secret|refresh_token|access_token|authorization|code_verifier|code)=([^&\s"']+)`)

func redactDriveError(msg string) string {
	msg = strings.TrimSpace(msg)
	if msg == "" {
		return ""
	}
	msg = driveSecretParamRe.ReplaceAllString(msg, "$1=[REDACTED]")
	if len(msg) > 240 {
		msg = msg[:240] + "…"
	}
	return msg
}

func classifyDriveError(err error) string {
	if err == nil {
		return ""
	}
	if errors.Is(err, context.Canceled) {
		return "canceled"
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "timeout"
	}
	lower := strings.ToLower(err.Error())
	switch {
	case strings.Contains(lower, "invalid_grant") || strings.Contains(lower, "401") || strings.Contains(lower, "授权") || strings.Contains(lower, "token"):
		return "auth_error"
	case strings.Contains(lower, "client id") || strings.Contains(lower, "目录名"):
		return "config_invalid"
	case strings.Contains(lower, "500") || strings.Contains(lower, "502") || strings.Contains(lower, "503") || strings.Contains(lower, "429") || strings.Contains(lower, "http "):
		return "api_error"
	case strings.Contains(lower, "dial") || strings.Contains(lower, "timeout") || strings.Contains(lower, "connection") || strings.Contains(lower, "eof"):
		return "network_error"
	default:
		return "internal_error"
	}
}

func (s *DriveBackupService) recordHistoryLocked(rec DriveRunRecord) {
	if rec.Timestamp == "" {
		rec.Timestamp = nowISO()
	}
	rec.Error = redactDriveError(rec.Error)
	next := make([]DriveRunRecord, 0, driveHistoryLimit)
	next = append(next, rec)
	for i := 0; i < len(s.history) && len(next) < driveHistoryLimit; i++ {
		next = append(next, s.history[i])
	}
	s.history = next
}

func (s *DriveBackupService) persistLocalState() {
	cfg, err := s.client.LoadConfig()
	if err != nil {
		return
	}
	s.mu.Lock()
	cfg.LastBackupAt = s.lastBackupAt
	cfg.LastSyncAt = s.lastSyncAt
	cfg.LastSyncSummary = s.lastSyncSummary
	cfg.LastError = redactDriveError(s.lastError)
	if len(s.history) > 0 {
		cfg.History = append([]DriveRunRecord(nil), s.history...)
	} else {
		cfg.History = nil
	}
	hashes := make([]string, 0, len(s.backedUpHashes)+len(s.manifest))
	seen := make(map[string]bool, len(s.backedUpHashes)+len(s.manifest))
	for h := range s.backedUpHashes {
		if h != "" && !seen[h] {
			seen[h] = true
			hashes = append(hashes, h)
		}
	}
	for h := range s.manifest {
		if h != "" && !seen[h] {
			seen[h] = true
			hashes = append(hashes, h)
		}
	}
	sort.Strings(hashes)
	cfg.BackedUpHashes = hashes
	s.mu.Unlock()
	_ = s.client.SaveConfig(cfg)
}

func (s *DriveBackupService) computeBackupCounts() (backedUp, notBackedUp int) {
	if s.store == nil {
		return 0, 0
	}
	candidates, err := s.collectBackupCandidates()
	if err != nil {
		return 0, 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, c := range candidates {
		if _, ok := s.manifest[c.SHA256]; ok || s.backedUpHashes[c.SHA256] {
			backedUp++
		} else {
			notBackedUp++
		}
	}
	return backedUp, notBackedUp
}

func (s *DriveBackupService) notify() {
	st := s.Status()
	s.mu.Lock()
	fn := s.emit
	s.mu.Unlock()
	if fn != nil {
		fn(st)
	}
}

// Diagnostics returns a non-secret health summary for diagnostics/feedback payloads.
func (s *DriveBackupService) Diagnostics() DriveDiagnostics {
	st := s.Status()
	return DriveDiagnostics{
		Configured:   st.Configured,
		Connected:    st.Authorized,
		BackedUp:     st.BackedUpCount,
		NotBackedUp:  st.NotBackedUpCount,
		LastBackupAt: st.LastBackupAt,
		LastSyncAt:   st.LastSyncAt,
		LastError:    redactDriveError(st.LastError),
	}
}

// Status returns a snapshot of Google Drive state and active backup progress.
func (s *DriveBackupService) Status() DriveStatus {
	cfg, cfgErr := s.client.LoadConfig()
	if cfgErr != nil {
		cfg = driveConfig{FolderName: driveDefaultFolder}
	}
	backedUp, notBackedUp := s.computeBackupCounts()

	s.mu.Lock()
	defer s.mu.Unlock()
	lastErr := s.lastError
	if cfgErr != nil && lastErr == "" {
		lastErr = redactDriveError(cfgErr.Error())
	}
	failures := make([]DriveFailure, len(s.failures))
	copy(failures, s.failures)
	history := make([]DriveRunRecord, len(s.history))
	copy(history, s.history)
	processed := s.uploadedFiles + s.skippedFiles + s.failedFiles

	return DriveStatus{
		Configured:       strings.TrimSpace(cfg.ClientID) != "",
		ClientID:         cfg.ClientID,
		HasClientSecret:  s.client.HasClientSecret(),
		Authorized:       s.client.IsAuthorized(),
		LoginPending:     s.client.IsLoginPending(),
		FolderName:       cfg.FolderName,
		FolderID:         cfg.FolderID,
		FolderURL:        driveFolderURL(cfg.FolderID),
		Running:          s.cancel != nil,
		Phase:            s.phase,
		CurrentFile:      s.currentFile,
		CurrentFileSent:  s.currentFileSent,
		CurrentFileSize:  s.currentFileSize,
		TotalFiles:       s.totalFiles,
		ProcessedFiles:   processed,
		UploadedFiles:    s.uploadedFiles,
		SkippedFiles:     s.skippedFiles,
		FailedFiles:      s.failedFiles,
		BytesUploaded:    s.bytesUploaded,
		BytesTotal:       s.bytesTotal,
		BackedUpCount:    backedUp,
		NotBackedUpCount: notBackedUp,
		LastBackupAt:     s.lastBackupAt,
		LastSyncAt:       s.lastSyncAt,
		LastSyncSummary:  s.lastSyncSummary,
		LastError:        lastErr,
		Failures:         failures,
		History:          history,
	}
}

// Configure saves OAuth client_id, optional client_secret (Keychain), and target folder name.
func (s *DriveBackupService) Configure(in DriveConfigureInput) (DriveStatus, error) {
	started := time.Now()
	if _, err := s.client.Configure(in.ClientID, in.ClientSecret, in.FolderName); err != nil {
		s.emitTelemetry(DriveTelemetryEvent{
			Event:      "drive.config_saved",
			DurationMS: time.Since(started).Milliseconds(),
			ErrorCode:  classifyDriveError(err),
		})
		return s.Status(), err
	}
	s.mu.Lock()
	s.lastError = ""
	s.mu.Unlock()
	s.persistLocalState()
	s.emitTelemetry(DriveTelemetryEvent{
		Event:      "drive.config_saved",
		DurationMS: time.Since(started).Milliseconds(),
	})
	st := s.Status()
	s.notify()
	return st, nil
}

// BeginLogin starts the PKCE loopback OAuth flow.
func (s *DriveBackupService) BeginLogin() (DriveLoginResult, error) {
	started := time.Now()
	s.emitTelemetry(DriveTelemetryEvent{Event: "drive.login_started"})
	authURL, err := s.client.BeginLogin(func(cbErr error) {
		dur := time.Since(started).Milliseconds()
		s.mu.Lock()
		if cbErr != nil {
			s.lastError = redactDriveError(cbErr.Error())
		} else {
			s.lastError = ""
		}
		s.mu.Unlock()
		s.persistLocalState()
		if cbErr != nil {
			s.emitTelemetry(DriveTelemetryEvent{
				Event:      "drive.login_failed",
				DurationMS: dur,
				ErrorCode:  classifyDriveError(cbErr),
			})
		} else {
			s.emitTelemetry(DriveTelemetryEvent{
				Event:      "drive.login_succeeded",
				DurationMS: dur,
			})
		}
		s.notify()
	})
	if err != nil {
		s.mu.Lock()
		s.lastError = redactDriveError(err.Error())
		s.mu.Unlock()
		s.persistLocalState()
		s.emitTelemetry(DriveTelemetryEvent{
			Event:      "drive.login_failed",
			DurationMS: time.Since(started).Milliseconds(),
			ErrorCode:  classifyDriveError(err),
		})
		return DriveLoginResult{}, err
	}
	s.notify()
	return DriveLoginResult{
		AuthURL: authURL,
		Status:  "已在浏览器打开 Google 授权页，请在浏览器中完成授权",
	}, nil
}

// Logout revokes local authorization state and stops any active backup.
func (s *DriveBackupService) Logout() (DriveStatus, error) {
	s.StopBackup()
	if err := s.client.Logout(); err != nil {
		return s.Status(), err
	}
	s.mu.Lock()
	s.lastError = ""
	s.phase = "idle"
	s.mu.Unlock()
	s.persistLocalState()
	st := s.Status()
	s.notify()
	return st, nil
}

// StartBackup launches an asynchronous non-destructive backup of videos and covers to Google Drive.
func (s *DriveBackupService) StartBackup() (DriveStatus, error) {
	return s.startBackupWithAction("backup")
}

// RetryFailed re-runs backup focusing on previously failed items (already-uploaded items are skipped via hash dedup).
func (s *DriveBackupService) RetryFailed() (DriveStatus, error) {
	return s.startBackupWithAction("retry")
}

func (s *DriveBackupService) startBackupWithAction(action string) (DriveStatus, error) {
	if s.store == nil {
		return s.Status(), errNoStore
	}
	if !s.client.IsAuthorized() {
		return s.Status(), errors.New("请先完成 Google Drive 授权登录")
	}

	s.mu.Lock()
	if s.cancel != nil {
		s.mu.Unlock()
		return s.Status(), errors.New("已有云备份任务正在进行")
	}
	ctx, cancel := context.WithCancel(context.Background())
	doneCh := make(chan struct{})
	s.cancel = cancel
	s.doneCh = doneCh
	s.phase = "scanning"
	s.currentFile = ""
	s.currentFileSent = 0
	s.currentFileSize = 0
	s.totalFiles = 0
	s.uploadedFiles = 0
	s.skippedFiles = 0
	s.failedFiles = 0
	s.bytesUploaded = 0
	s.bytesTotal = 0
	s.failures = nil
	s.lastError = ""
	s.mu.Unlock()

	s.emitTelemetry(DriveTelemetryEvent{Event: "drive.backup_started"})
	s.notify()
	go func() {
		defer close(doneCh)
		s.runBackup(ctx, action)
	}()
	return s.Status(), nil
}

// StopBackup cancels an in-progress backup and waits briefly for cleanup.
func (s *DriveBackupService) StopBackup() DriveStatus {
	s.mu.Lock()
	cancel := s.cancel
	doneCh := s.doneCh
	s.mu.Unlock()

	if cancel != nil {
		cancel()
		if doneCh != nil {
			select {
			case <-doneCh:
			case <-time.After(3 * time.Second):
			}
		}
	}
	return s.Status()
}

// WaitBackup blocks until the current background backup finishes (useful for tests).
func (s *DriveBackupService) WaitBackup() {
	s.mu.Lock()
	doneCh := s.doneCh
	s.mu.Unlock()
	if doneCh != nil {
		<-doneCh
	}
}

func (s *DriveBackupService) runBackup(ctx context.Context, action string) {
	started := time.Now()
	var mergedCount int
	var runErr error

	defer func() {
		dur := time.Since(started).Milliseconds()
		s.mu.Lock()
		s.cancel = nil
		s.currentFile = ""
		s.currentFileSent = 0
		s.currentFileSize = 0
		status := "ok"
		errCode := ""
		errMsg := s.lastError
		switch s.phase {
		case "stopped":
			status = "stopped"
			errCode = "canceled"
		case "error":
			status = "error"
			errCode = classifyDriveError(runErr)
			if errCode == "" {
				errCode = "api_error"
			}
		default:
			if s.failedFiles > 0 {
				status = "partial"
				errCode = "partial_failure"
			}
		}
		rec := DriveRunRecord{
			Timestamp:  nowISO(),
			Action:     action,
			Status:     status,
			Uploaded:   s.uploadedFiles,
			Skipped:    s.skippedFiles,
			Failed:     s.failedFiles,
			Merged:     mergedCount,
			Bytes:      s.bytesUploaded,
			DurationMS: dur,
			Error:      errMsg,
		}
		s.recordHistoryLocked(rec)
		uploaded := s.uploadedFiles
		skipped := s.skippedFiles
		failed := s.failedFiles
		bytesDone := s.bytesUploaded
		s.mu.Unlock()

		s.persistLocalState()
		s.emitTelemetry(DriveTelemetryEvent{
			Event:      "drive.backup_finished",
			DurationMS: dur,
			Uploaded:   uploaded,
			Skipped:    skipped,
			Failed:     failed,
			Merged:     mergedCount,
			Bytes:      bytesDone,
			ErrorCode:  errCode,
		})
		s.notify()
	}()

	candidates, err := s.collectBackupCandidates()
	if err != nil {
		runErr = err
		s.failBackup(err)
		return
	}

	var totalBytes int64
	for _, c := range candidates {
		totalBytes += c.Size
	}

	s.mu.Lock()
	s.totalFiles = len(candidates)
	s.bytesTotal = totalBytes
	s.phase = "uploading"
	s.mu.Unlock()
	s.notify()

	folderID, err := s.client.EnsureFolder(ctx, "")
	if err != nil {
		runErr = err
		s.failBackup(err)
		return
	}

	// Pull existing remote manifest first so dedup works across devices.
	if remote, _, err := s.loadRemoteSyncState(ctx, folderID); err == nil && remote != nil {
		s.mu.Lock()
		for hash, item := range remote.Manifest {
			if _, exists := s.manifest[hash]; !exists {
				s.manifest[hash] = item
			}
			s.backedUpHashes[hash] = true
		}
		s.mu.Unlock()
	}

	var completedBytes int64
	for _, cand := range candidates {
		if err := ctx.Err(); err != nil {
			runErr = err
			s.mu.Lock()
			s.phase = "stopped"
			s.lastError = "已手动停止备份"
			s.mu.Unlock()
			return
		}

		s.mu.Lock()
		s.currentFile = cand.Name
		s.currentFileSent = 0
		s.currentFileSize = cand.Size
		_, inLocalManifest := s.manifest[cand.SHA256]
		s.mu.Unlock()
		s.notify()

		if inLocalManifest {
			completedBytes += cand.Size
			s.mu.Lock()
			s.skippedFiles++
			s.bytesUploaded = completedBytes
			s.currentFileSent = cand.Size
			s.backedUpHashes[cand.SHA256] = true
			s.mu.Unlock()
			s.notify()
			continue
		}

		existing, findErr := s.client.FindFileByHash(ctx, folderID, cand.SHA256)
		if findErr != nil {
			if errors.Is(findErr, context.Canceled) {
				runErr = findErr
				s.mu.Lock()
				s.phase = "stopped"
				s.lastError = "已手动停止备份"
				s.mu.Unlock()
				return
			}
			reason := redactDriveError(findErr.Error())
			s.mu.Lock()
			s.failedFiles++
			s.failures = append(s.failures, DriveFailure{File: cand.Name, Reason: reason})
			s.lastError = reason
			s.mu.Unlock()
			s.notify()
			continue
		}
		if existing != nil {
			completedBytes += cand.Size
			s.mu.Lock()
			s.manifest[cand.SHA256] = DriveManifestItem{
				SHA256:       cand.SHA256,
				FileID:       existing.ID,
				Name:         existing.Name,
				RelativePath: cand.RelativePath,
				ProjectID:    cand.ProjectID,
				AssetID:      cand.AssetID,
				Kind:         cand.Kind,
				Size:         cand.Size,
				MIME:         cand.MIME,
				UploadedAt:   nowISO(),
			}
			s.backedUpHashes[cand.SHA256] = true
			s.skippedFiles++
			s.bytesUploaded = completedBytes
			s.currentFileSent = cand.Size
			s.mu.Unlock()
			s.notify()
			continue
		}

		baseBytes := completedBytes
		uploaded, upErr := s.client.ResumableUpload(ctx, ResumableUploadOpts{
			FolderID: folderID,
			Name:     cand.Name,
			FilePath: cand.Path,
			MIME:     cand.MIME,
			AppProperties: map[string]string{
				"muse_tv_sha256":  cand.SHA256,
				"muse_tv_kind":    cand.Kind,
				"muse_tv_project": cand.ProjectID,
			},
			OnProgress: func(done, total int64) {
				s.mu.Lock()
				s.bytesUploaded = baseBytes + done
				s.currentFileSent = done
				if total > 0 {
					s.currentFileSize = total
				}
				s.mu.Unlock()
				s.notify()
			},
		})
		if upErr != nil {
			if errors.Is(upErr, context.Canceled) {
				runErr = upErr
				s.mu.Lock()
				s.phase = "stopped"
				s.lastError = "已手动停止备份"
				s.mu.Unlock()
				return
			}
			reason := redactDriveError(upErr.Error())
			s.mu.Lock()
			s.failedFiles++
			s.failures = append(s.failures, DriveFailure{File: cand.Name, Reason: reason})
			s.lastError = reason
			s.mu.Unlock()
			s.notify()
			continue
		}

		completedBytes += cand.Size
		s.mu.Lock()
		s.manifest[cand.SHA256] = DriveManifestItem{
			SHA256:       cand.SHA256,
			FileID:       uploaded.ID,
			Name:         uploaded.Name,
			RelativePath: cand.RelativePath,
			ProjectID:    cand.ProjectID,
			AssetID:      cand.AssetID,
			Kind:         cand.Kind,
			Size:         cand.Size,
			MIME:         cand.MIME,
			UploadedAt:   nowISO(),
		}
		s.backedUpHashes[cand.SHA256] = true
		s.uploadedFiles++
		s.bytesUploaded = completedBytes
		s.currentFileSent = cand.Size
		s.mu.Unlock()
		s.notify()
	}

	s.mu.Lock()
	s.phase = "syncing"
	s.currentFile = ""
	s.currentFileSent = 0
	s.currentFileSize = 0
	s.mu.Unlock()
	s.notify()

	syncRes, syncErr := s.syncProgressWithContext(ctx)
	if syncErr != nil && !errors.Is(syncErr, context.Canceled) {
		runErr = syncErr
		s.failBackup(syncErr)
		return
	}
	mergedCount = syncRes.ProjectCount + syncRes.EpisodeCount

	s.mu.Lock()
	s.phase = "done"
	if s.failedFiles == 0 {
		s.lastError = ""
	}
	s.lastBackupAt = nowISO()
	s.mu.Unlock()
}

func (s *DriveBackupService) failBackup(err error) {
	s.mu.Lock()
	if errors.Is(err, context.Canceled) {
		s.phase = "stopped"
		s.lastError = "已手动停止备份"
	} else {
		s.phase = "error"
		s.lastError = redactDriveError(err.Error())
	}
	s.mu.Unlock()
}

func (s *DriveBackupService) collectBackupCandidates() ([]backupCandidate, error) {
	if s.store == nil {
		return nil, errNoStore
	}
	st := s.store.State()
	seenHashes := map[string]bool{}
	seenPaths := map[string]bool{}
	var out []backupCandidate

	addFile := func(fullPath, name, projectID, assetID, kind, mimeType string) {
		clean := filepath.Clean(fullPath)
		if seenPaths[clean] {
			return
		}
		info, err := os.Stat(clean)
		if err != nil || info.IsDir() {
			return
		}
		hash, err := s.cachedFileSHA256(clean, info)
		if err != nil || hash == "" {
			return
		}
		seenPaths[clean] = true
		if seenHashes[hash] {
			return
		}
		seenHashes[hash] = true

		if mimeType == "" {
			mimeType = detectDriveMIME(clean)
		}
		rel, err := filepath.Rel(s.store.Root(), clean)
		if err != nil {
			rel = filepath.Base(clean)
		}
		out = append(out, backupCandidate{
			Path:         clean,
			Name:         sanitizeDriveFilename(name, filepath.Ext(clean)),
			RelativePath: filepath.ToSlash(rel),
			ProjectID:    projectID,
			AssetID:      assetID,
			Kind:         kind,
			MIME:         mimeType,
			Size:         info.Size(),
			SHA256:       hash,
		})
	}

	for _, a := range st.Assets {
		if a == nil || strings.TrimSpace(a.File) == "" {
			continue
		}
		p := s.store.Path(a)
		ext := strings.ToLower(filepath.Ext(p))
		if isBackupVideoExt(ext) || strings.HasPrefix(strings.ToLower(a.MIME), "video/") {
			addFile(p, a.Name, a.ProjectID, a.ID, "video", a.MIME)
			continue
		}
		if isCoverAsset(a, ext) {
			addFile(p, a.Name, a.ProjectID, a.ID, "cover", a.MIME)
		}
	}

	// Also scan rendered videos & covers under <studioRoot>/renders/
	rendersDir := filepath.Join(s.store.Root(), "renders")
	_ = filepath.WalkDir(rendersDir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		ext := strings.ToLower(filepath.Ext(path))
		if isBackupVideoExt(ext) {
			addFile(path, strings.TrimSuffix(filepath.Base(path), ext), "", "", "video", detectDriveMIME(path))
		} else if isCoverFilename(filepath.Base(path), ext) {
			addFile(path, strings.TrimSuffix(filepath.Base(path), ext), "", "", "cover", detectDriveMIME(path))
		}
		return nil
	})

	return out, nil
}

func isBackupVideoExt(ext string) bool {
	return ext == ".mp4" || ext == ".mov" || ext == ".webm"
}

func isBackupImageExt(ext string) bool {
	return ext == ".png" || ext == ".jpg" || ext == ".jpeg" || ext == ".webp"
}

func isCoverAsset(a *Asset, ext string) bool {
	if !isBackupImageExt(ext) && !strings.HasPrefix(strings.ToLower(a.MIME), "image/") {
		return false
	}
	lowerName := strings.ToLower(a.Name)
	lowerSource := strings.ToLower(a.Source)
	if strings.Contains(lowerSource, "cover") || strings.Contains(lowerSource, "thumb") {
		return true
	}
	for _, kw := range []string{"cover", "thumb", "thumbnail", "poster", "封面", "缩略图", "海报"} {
		if strings.Contains(lowerName, kw) {
			return true
		}
	}
	return false
}

func isCoverFilename(base, ext string) bool {
	if !isBackupImageExt(ext) {
		return false
	}
	lower := strings.ToLower(base)
	for _, kw := range []string{"cover", "thumb", "thumbnail", "poster", "封面", "缩略图", "海报"} {
		if strings.Contains(lower, kw) {
			return true
		}
	}
	return false
}

func sanitizeDriveFilename(name, ext string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		name = "muse-tv-media"
	}
	name = strings.NewReplacer("/", "_", "\\", "_", "\n", " ", "\r", " ").Replace(name)
	if ext != "" && !strings.HasSuffix(strings.ToLower(name), strings.ToLower(ext)) {
		name += ext
	}
	return name
}

func (s *DriveBackupService) cachedFileSHA256(path string, info os.FileInfo) (string, error) {
	mod := info.ModTime().UnixNano()
	sz := info.Size()
	s.mu.Lock()
	if c, ok := s.hashCache[path]; ok && c.size == sz && c.modUnixNano == mod && c.sha256 != "" {
		s.mu.Unlock()
		return c.sha256, nil
	}
	s.mu.Unlock()

	h, err := fileSHA256(path)
	if err != nil {
		return "", err
	}
	s.mu.Lock()
	s.hashCache[path] = cachedFileHash{size: sz, modUnixNano: mod, sha256: h}
	s.mu.Unlock()
	return h, nil
}

func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// SyncProgress pulls muse-tv-sync-state.json from Drive, merges deterministically by updated_at,
// applies newer non-destructive episode progress locally, and pushes the merged state back.
func (s *DriveBackupService) SyncProgress() (DriveSyncResult, error) {
	started := time.Now()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	res, err := s.syncProgressWithContext(ctx)
	dur := time.Since(started).Milliseconds()
	if err != nil {
		errMsg := redactDriveError(err.Error())
		s.mu.Lock()
		s.lastError = errMsg
		s.recordHistoryLocked(DriveRunRecord{
			Timestamp:  nowISO(),
			Action:     "sync",
			Status:     "error",
			DurationMS: dur,
			Error:      errMsg,
		})
		s.mu.Unlock()
		s.persistLocalState()
		s.notify()
		return DriveSyncResult{}, err
	}
	s.mu.Lock()
	s.recordHistoryLocked(DriveRunRecord{
		Timestamp:  nowISO(),
		Action:     "sync",
		Status:     "ok",
		Merged:     res.ProjectCount + res.EpisodeCount,
		DurationMS: dur,
	})
	s.mu.Unlock()
	s.persistLocalState()
	s.notify()
	return res, nil
}

func (s *DriveBackupService) syncProgressWithContext(ctx context.Context) (DriveSyncResult, error) {
	started := time.Now()
	if s.store == nil {
		return DriveSyncResult{}, errNoStore
	}
	if !s.client.IsAuthorized() {
		err := errors.New("请先完成 Google Drive 授权登录")
		s.emitTelemetry(DriveTelemetryEvent{
			Event:      "drive.sync_finished",
			DurationMS: time.Since(started).Milliseconds(),
			ErrorCode:  classifyDriveError(err),
		})
		return DriveSyncResult{}, err
	}

	folderID, err := s.client.EnsureFolder(ctx, "")
	if err != nil {
		s.emitTelemetry(DriveTelemetryEvent{
			Event:      "drive.sync_finished",
			DurationMS: time.Since(started).Milliseconds(),
			ErrorCode:  classifyDriveError(err),
		})
		return DriveSyncResult{}, err
	}

	localState := s.buildLocalSyncState()
	remoteState, remoteFileID, err := s.loadRemoteSyncState(ctx, folderID)
	if err != nil {
		s.emitTelemetry(DriveTelemetryEvent{
			Event:      "drive.sync_finished",
			DurationMS: time.Since(started).Milliseconds(),
			ErrorCode:  classifyDriveError(err),
		})
		return DriveSyncResult{}, err
	}

	merged := localState
	if remoteState != nil {
		merged = MergeDriveSyncStates(localState, *remoteState)
	}
	merged.UpdatedAt = nowISO()

	updatedEpisodes := s.applyMergedEpisodesNonDestructive(merged)

	payload, err := json.MarshalIndent(merged, "", "  ")
	if err != nil {
		return DriveSyncResult{}, err
	}
	upFile, err := s.client.UpsertJSONFile(ctx, folderID, remoteFileID, driveSyncFileName, payload)
	if err != nil {
		s.emitTelemetry(DriveTelemetryEvent{
			Event:      "drive.sync_finished",
			DurationMS: time.Since(started).Milliseconds(),
			ErrorCode:  classifyDriveError(err),
		})
		return DriveSyncResult{}, err
	}

	if upFile != nil && upFile.ID != "" {
		if cfg, err := s.client.LoadConfig(); err == nil {
			cfg.SyncFileID = upFile.ID
			_ = s.client.SaveConfig(cfg)
		}
	}

	summary := fmt.Sprintf("%d 项目 · %d 集 · %d 媒体", len(merged.Projects), len(merged.Episodes), len(merged.Manifest))
	if updatedEpisodes > 0 {
		summary += fmt.Sprintf("（更新 %d 集）", updatedEpisodes)
	}

	s.mu.Lock()
	for hash, item := range merged.Manifest {
		s.manifest[hash] = item
		s.backedUpHashes[hash] = true
	}
	s.lastSyncAt = merged.UpdatedAt
	s.lastSyncSummary = summary
	if s.failedFiles == 0 {
		s.lastError = ""
	}
	s.mu.Unlock()

	s.emitTelemetry(DriveTelemetryEvent{
		Event:      "drive.sync_finished",
		DurationMS: time.Since(started).Milliseconds(),
		Merged:     len(merged.Projects) + len(merged.Episodes),
	})

	return DriveSyncResult{
		SyncedAt:        merged.UpdatedAt,
		ProjectCount:    len(merged.Projects),
		EpisodeCount:    len(merged.Episodes),
		ManifestCount:   len(merged.Manifest),
		UpdatedEpisodes: updatedEpisodes,
	}, nil
}

func (s *DriveBackupService) loadRemoteSyncState(ctx context.Context, folderID string) (*DriveSyncState, string, error) {
	cfg, _ := s.client.LoadConfig()
	fileID := cfg.SyncFileID
	if fileID == "" {
		found, err := s.client.FindFileByName(ctx, folderID, driveSyncFileName)
		if err != nil {
			return nil, "", fmt.Errorf("查询云端进度文件失败: %w", err)
		}
		if found == nil {
			return nil, "", nil
		}
		fileID = found.ID
	}

	raw, err := s.client.DownloadFile(ctx, fileID)
	if err != nil {
		// If cached fileID was deleted remotely, retry lookup by name once.
		if cfg.SyncFileID != "" {
			found, findErr := s.client.FindFileByName(ctx, folderID, driveSyncFileName)
			if findErr != nil || found == nil {
				return nil, "", nil
			}
			fileID = found.ID
			raw, err = s.client.DownloadFile(ctx, fileID)
		}
		if err != nil {
			return nil, "", err
		}
	}
	var st DriveSyncState
	if err := json.Unmarshal(raw, &st); err != nil {
		return nil, fileID, fmt.Errorf("云端进度文件格式无效: %w", err)
	}
	return &st, fileID, nil
}

func (s *DriveBackupService) buildLocalSyncState() DriveSyncState {
	st := s.store.State()
	out := DriveSyncState{
		SchemaVersion: 1,
		UpdatedAt:     nowISO(),
		Projects:      map[string]DriveSyncProject{},
		Episodes:      map[string]DriveSyncEpisode{},
		Manifest:      map[string]DriveManifestItem{},
	}

	shotCounts := map[string]int{}
	doneShotCounts := map[string]int{}
	for _, sh := range st.Shots {
		if sh == nil {
			continue
		}
		shotCounts[sh.EpisodeID]++
		if sh.Status == "done" {
			doneShotCounts[sh.EpisodeID]++
		}
	}

	projectUpdated := map[string]string{}
	for _, ep := range st.Episodes {
		if ep == nil {
			continue
		}
		upd := ep.UpdatedAt
		if upd == "" {
			upd = ep.CreatedAt
		}
		if isNewerTimestamp(upd, projectUpdated[ep.ProjectID]) {
			projectUpdated[ep.ProjectID] = upd
		}
		out.Episodes[ep.ID] = DriveSyncEpisode{
			ID:              ep.ID,
			ProjectID:       ep.ProjectID,
			Number:          ep.Number,
			Title:           ep.Title,
			Summary:         ep.Summary,
			Status:          ep.Status,
			ShotCount:       shotCounts[ep.ID],
			DoneShotCount:   doneShotCounts[ep.ID],
			PublishPlatform: ep.PublishPlatform,
			PublishURL:      ep.PublishURL,
			UpdatedAt:       upd,
		}
	}

	for _, p := range st.Projects {
		if p == nil {
			continue
		}
		upd := projectUpdated[p.ID]
		if upd == "" {
			upd = p.CreatedAt
		}
		out.Projects[p.ID] = DriveSyncProject{
			ID:            p.ID,
			Name:          p.Name,
			Kind:          p.Kind,
			WorkspaceID:   p.WorkspaceID,
			WorkspaceName: p.WorkspaceName,
			CreatedAt:     p.CreatedAt,
			UpdatedAt:     upd,
		}
	}

	s.mu.Lock()
	for hash, item := range s.manifest {
		out.Manifest[hash] = item
	}
	s.mu.Unlock()
	return out
}

func (s *DriveBackupService) applyMergedEpisodesNonDestructive(merged DriveSyncState) int {
	updated := 0
	for _, remoteEp := range merged.Episodes {
		localEp, err := s.store.Episode(remoteEp.ID)
		if err != nil || localEp == nil {
			continue
		}
		if !isNewerTimestamp(remoteEp.UpdatedAt, localEp.UpdatedAt) {
			continue
		}
		_, err = s.store.UpdateEpisode(localEp.ID, func(e *Episode) {
			if remoteEp.Title != "" {
				e.Title = remoteEp.Title
			}
			if remoteEp.Summary != "" {
				e.Summary = remoteEp.Summary
			}
			if remoteEp.Status != "" {
				e.Status = remoteEp.Status
			}
			if remoteEp.PublishPlatform != "" {
				e.PublishPlatform = remoteEp.PublishPlatform
			}
			if remoteEp.PublishURL != "" {
				e.PublishURL = remoteEp.PublishURL
			}
		})
		if err == nil {
			updated++
		}
	}
	return updated
}

// MergeDriveSyncStates deterministically merges two DriveSyncState snapshots by updated_at.
// It is strictly non-destructive: union of all keys, newer timestamp wins on conflict.
func MergeDriveSyncStates(local, remote DriveSyncState) DriveSyncState {
	merged := DriveSyncState{
		SchemaVersion: 1,
		UpdatedAt:     local.UpdatedAt,
		Projects:      map[string]DriveSyncProject{},
		Episodes:      map[string]DriveSyncEpisode{},
		Manifest:      map[string]DriveManifestItem{},
	}
	if isNewerTimestamp(remote.UpdatedAt, merged.UpdatedAt) {
		merged.UpdatedAt = remote.UpdatedAt
	}

	for id, p := range local.Projects {
		merged.Projects[id] = p
	}
	for id, rp := range remote.Projects {
		lp, exists := merged.Projects[id]
		if !exists || isNewerTimestamp(rp.UpdatedAt, lp.UpdatedAt) {
			merged.Projects[id] = rp
		}
	}

	for id, e := range local.Episodes {
		merged.Episodes[id] = e
	}
	for id, re := range remote.Episodes {
		le, exists := merged.Episodes[id]
		if !exists {
			merged.Episodes[id] = re
			continue
		}
		if isNewerTimestamp(re.UpdatedAt, le.UpdatedAt) {
			merged.Episodes[id] = re
		} else if !isNewerTimestamp(le.UpdatedAt, re.UpdatedAt) && re.DoneShotCount > le.DoneShotCount {
			merged.Episodes[id] = re
		}
	}

	for hash, item := range local.Manifest {
		merged.Manifest[hash] = item
	}
	for hash, ritem := range remote.Manifest {
		litem, exists := merged.Manifest[hash]
		if !exists || isNewerTimestamp(ritem.UploadedAt, litem.UploadedAt) {
			merged.Manifest[hash] = ritem
		}
	}

	return merged
}

func isNewerTimestamp(candidate, baseline string) bool {
	c := strings.TrimSpace(candidate)
	b := strings.TrimSpace(baseline)
	if c == "" {
		return false
	}
	if b == "" {
		return true
	}
	ct, cErr := time.Parse(time.RFC3339Nano, c)
	bt, bErr := time.Parse(time.RFC3339Nano, b)
	if cErr == nil && bErr == nil {
		return ct.After(bt)
	}
	return c > b
}
