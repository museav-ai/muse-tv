package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// DriveStatus reports Google Drive configuration, authorization, backup progress, and sync state.
type DriveStatus struct {
	Configured      bool   `json:"configured"`
	ClientID        string `json:"clientId"`
	HasClientSecret bool   `json:"hasClientSecret"`
	Authorized      bool   `json:"authorized"`
	LoginPending    bool   `json:"loginPending"`
	FolderName      string `json:"folderName"`
	FolderID        string `json:"folderId"`
	Running         bool   `json:"running"`
	Phase           string `json:"phase"`
	CurrentFile     string `json:"currentFile"`
	TotalFiles      int    `json:"totalFiles"`
	UploadedFiles   int    `json:"uploadedFiles"`
	SkippedFiles    int    `json:"skippedFiles"`
	FailedFiles     int    `json:"failedFiles"`
	BytesUploaded   int64  `json:"bytesUploaded"`
	BytesTotal      int64  `json:"bytesTotal"`
	LastBackupAt    string `json:"lastBackupAt"`
	LastSyncAt      string `json:"lastSyncAt"`
	LastError       string `json:"lastError"`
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

// DriveBackupService coordinates Google Drive media backups and cloud progress sync.
type DriveBackupService struct {
	mu sync.Mutex

	store  *StudioStore
	client *GoogleDriveClient
	emit   func(DriveStatus)

	cancel context.CancelFunc
	doneCh chan struct{}

	phase         string
	currentFile   string
	totalFiles    int
	uploadedFiles int
	skippedFiles  int
	failedFiles   int
	bytesUploaded int64
	bytesTotal    int64
	lastBackupAt  string
	lastSyncAt    string
	lastError     string
	manifest      map[string]DriveManifestItem
}

// NewDriveBackupService creates a backup service bound to a StudioStore and GoogleDriveClient.
func NewDriveBackupService(store *StudioStore, client *GoogleDriveClient) *DriveBackupService {
	if client == nil {
		client = NewGoogleDriveClient("", nil)
	}
	return &DriveBackupService{
		store:    store,
		client:   client,
		phase:    "idle",
		manifest: map[string]DriveManifestItem{},
	}
}

func (s *DriveBackupService) setEmitter(fn func(DriveStatus)) {
	s.mu.Lock()
	s.emit = fn
	s.mu.Unlock()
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

// Status returns a snapshot of Google Drive state and active backup progress.
func (s *DriveBackupService) Status() DriveStatus {
	cfg, cfgErr := s.client.LoadConfig()
	if cfgErr != nil {
		cfg = driveConfig{FolderName: driveDefaultFolder}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	lastErr := s.lastError
	if cfgErr != nil && lastErr == "" {
		lastErr = cfgErr.Error()
	}
	return DriveStatus{
		Configured:      strings.TrimSpace(cfg.ClientID) != "",
		ClientID:        cfg.ClientID,
		HasClientSecret: s.client.HasClientSecret(),
		Authorized:      s.client.IsAuthorized(),
		LoginPending:    s.client.IsLoginPending(),
		FolderName:      cfg.FolderName,
		FolderID:        cfg.FolderID,
		Running:         s.cancel != nil,
		Phase:           s.phase,
		CurrentFile:     s.currentFile,
		TotalFiles:      s.totalFiles,
		UploadedFiles:   s.uploadedFiles,
		SkippedFiles:    s.skippedFiles,
		FailedFiles:     s.failedFiles,
		BytesUploaded:   s.bytesUploaded,
		BytesTotal:      s.bytesTotal,
		LastBackupAt:    s.lastBackupAt,
		LastSyncAt:      s.lastSyncAt,
		LastError:       lastErr,
	}
}

// Configure saves OAuth client_id, optional client_secret (Keychain), and target folder name.
func (s *DriveBackupService) Configure(in DriveConfigureInput) (DriveStatus, error) {
	if _, err := s.client.Configure(in.ClientID, in.ClientSecret, in.FolderName); err != nil {
		return s.Status(), err
	}
	s.mu.Lock()
	s.lastError = ""
	s.mu.Unlock()
	st := s.Status()
	s.notify()
	return st, nil
}

// BeginLogin starts the PKCE loopback OAuth flow.
func (s *DriveBackupService) BeginLogin() (DriveLoginResult, error) {
	authURL, err := s.client.BeginLogin(func(cbErr error) {
		s.mu.Lock()
		if cbErr != nil {
			s.lastError = cbErr.Error()
		} else {
			s.lastError = ""
		}
		s.mu.Unlock()
		s.notify()
	})
	if err != nil {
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
	st := s.Status()
	s.notify()
	return st, nil
}

// StartBackup launches an asynchronous non-destructive backup of videos and covers to Google Drive.
func (s *DriveBackupService) StartBackup() (DriveStatus, error) {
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
	s.totalFiles = 0
	s.uploadedFiles = 0
	s.skippedFiles = 0
	s.failedFiles = 0
	s.bytesUploaded = 0
	s.bytesTotal = 0
	s.lastError = ""
	s.mu.Unlock()

	s.notify()
	go func() {
		defer close(doneCh)
		s.runBackup(ctx)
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

func (s *DriveBackupService) runBackup(ctx context.Context) {
	defer func() {
		s.mu.Lock()
		s.cancel = nil
		s.currentFile = ""
		s.mu.Unlock()
		s.notify()
	}()

	candidates, err := s.collectBackupCandidates()
	if err != nil {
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
		}
		s.mu.Unlock()
	}

	var completedBytes int64
	for _, cand := range candidates {
		if err := ctx.Err(); err != nil {
			s.mu.Lock()
			s.phase = "stopped"
			s.lastError = "已手动停止备份"
			s.mu.Unlock()
			return
		}

		s.mu.Lock()
		s.currentFile = cand.Name
		_, inLocalManifest := s.manifest[cand.SHA256]
		s.mu.Unlock()
		s.notify()

		if inLocalManifest {
			completedBytes += cand.Size
			s.mu.Lock()
			s.skippedFiles++
			s.bytesUploaded = completedBytes
			s.mu.Unlock()
			s.notify()
			continue
		}

		existing, findErr := s.client.FindFileByHash(ctx, folderID, cand.SHA256)
		if findErr != nil {
			if errors.Is(findErr, context.Canceled) {
				s.mu.Lock()
				s.phase = "stopped"
				s.lastError = "已手动停止备份"
				s.mu.Unlock()
				return
			}
			s.mu.Lock()
			s.failedFiles++
			s.lastError = findErr.Error()
			s.mu.Unlock()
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
			s.skippedFiles++
			s.bytesUploaded = completedBytes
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
			OnProgress: func(done, _ int64) {
				s.mu.Lock()
				s.bytesUploaded = baseBytes + done
				s.mu.Unlock()
				s.notify()
			},
		})
		if upErr != nil {
			if errors.Is(upErr, context.Canceled) {
				s.mu.Lock()
				s.phase = "stopped"
				s.lastError = "已手动停止备份"
				s.mu.Unlock()
				return
			}
			s.mu.Lock()
			s.failedFiles++
			s.lastError = upErr.Error()
			s.mu.Unlock()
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
		s.uploadedFiles++
		s.bytesUploaded = completedBytes
		s.mu.Unlock()
		s.notify()
	}

	s.mu.Lock()
	s.phase = "syncing"
	s.mu.Unlock()
	s.notify()

	if _, err := s.syncProgressWithContext(ctx); err != nil && !errors.Is(err, context.Canceled) {
		s.failBackup(err)
		return
	}

	s.mu.Lock()
	if s.failedFiles > 0 {
		s.phase = "done"
	} else {
		s.phase = "done"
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
		s.lastError = err.Error()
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
		hash, err := fileSHA256(clean)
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
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	res, err := s.syncProgressWithContext(ctx)
	if err != nil {
		s.mu.Lock()
		s.lastError = err.Error()
		s.mu.Unlock()
		s.notify()
		return DriveSyncResult{}, err
	}
	s.notify()
	return res, nil
}

func (s *DriveBackupService) syncProgressWithContext(ctx context.Context) (DriveSyncResult, error) {
	if s.store == nil {
		return DriveSyncResult{}, errNoStore
	}
	if !s.client.IsAuthorized() {
		return DriveSyncResult{}, errors.New("请先完成 Google Drive 授权登录")
	}

	folderID, err := s.client.EnsureFolder(ctx, "")
	if err != nil {
		return DriveSyncResult{}, err
	}

	localState := s.buildLocalSyncState()
	remoteState, remoteFileID, err := s.loadRemoteSyncState(ctx, folderID)
	if err != nil {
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
		return DriveSyncResult{}, err
	}

	if upFile != nil && upFile.ID != "" {
		if cfg, err := s.client.LoadConfig(); err == nil {
			cfg.SyncFileID = upFile.ID
			_ = s.client.SaveConfig(cfg)
		}
	}

	s.mu.Lock()
	for hash, item := range merged.Manifest {
		s.manifest[hash] = item
	}
	s.lastSyncAt = merged.UpdatedAt
	s.lastError = ""
	s.mu.Unlock()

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
