package backups

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/BalangodaUC/uspb_backend/internal/config"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jmoiron/sqlx"
	"github.com/robfig/cron/v3"
)

const (
	backupAdvisoryLockKey        int64 = 88421001
	alertThrottleWindow                = 6 * time.Hour
	maxOffsiteAttemptsBeforeFail       = 3
	maintenanceTickerInterval          = 15 * time.Minute
	diskWarningPercent                 = 80.0
	diskCriticalPercent                = 90.0
	defaultMaxUploadMB                 = 500
	defaultStaleAlertHours             = 26
	restoreConfirmationToken           = "RESTORE"
	scheduledBackupTimeout             = time.Hour
)

var (
	// ErrBusy indicates another backup, restore, verify, sync, or retention operation holds the lock.
	ErrBusy = errors.New("another backup or restore operation is already in progress")
	// ErrInvalidPassword indicates admin password re-authentication failed.
	ErrInvalidPassword = errors.New("invalid admin password")
	// ErrSafetyFloor indicates deleting the target would leave zero local verified backups.
	ErrSafetyFloor = errors.New("cannot delete the last local verified backup")
	// ErrSchemaTooNew indicates a snapshot contains migrations newer than this application build.
	ErrSchemaTooNew = errors.New("backup schema is newer than this application version")
	// ErrSchemaUpgradeRequired indicates a snapshot is older and requires explicit upgrade_schema=true.
	ErrSchemaUpgradeRequired = errors.New("backup schema is older and requires upgrade_schema confirmation")
	// ErrNotConfigured indicates a required key or integration is not configured.
	ErrNotConfigured = errors.New("feature is not configured")
	// ErrBadConfirmation indicates confirmation text or required acknowledgments were missing/incorrect.
	ErrBadConfirmation = errors.New("confirmation text must be exactly RESTORE and downtime must be acknowledged")
)

var standardCronParser = cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow)

// Service orchestrates encrypted backups, off-site replication, GFS retention,
// schema compatibility checks, safe restore, health reporting, and scheduling.
type Service struct {
	cfg      *config.Config
	repo     Repository
	pg       PGRunner
	offsite  OffsiteStore
	notifier Notifier
	db       *sqlx.DB

	// Optional hook used by tests to verify forward migrations without a live PostgreSQL instance.
	migrateFn func(ctx context.Context, migrationsDir string, filenames []string) error

	nowFn     func() time.Time
	startedAt time.Time

	opMu        sync.Mutex
	maintenance atomic.Bool

	cronMu      sync.Mutex
	cronInst    *cron.Cron
	cronEntryID cron.EntryID
	cronExpr    string
	cronEnabled bool
	schedCtx    context.Context
	schedCancel context.CancelFunc
	schedWG     sync.WaitGroup
}

// NewService constructs a backup engine Service.
func NewService(cfg *config.Config, repo Repository, pg PGRunner, offsite OffsiteStore, notifier Notifier) *Service {
	if cfg == nil {
		cfg = &config.Config{}
	}
	now := time.Now().UTC()
	return &Service{
		cfg:       cfg,
		repo:      repo,
		pg:        pg,
		offsite:   offsite,
		notifier:  notifier,
		nowFn:     time.Now,
		startedAt: now,
	}
}

// SetDB attaches the live *sqlx.DB pool used by ApplyForwardMigrations after RestoreBackup.
func (s *Service) SetDB(db *sqlx.DB) {
	s.db = db
}

// IsMaintenanceActive reports whether a restore operation has enabled maintenance mode.
func (s *Service) IsMaintenanceActive() bool {
	return s.maintenance.Load()
}

func (s *Service) setMaintenance(active bool) {
	s.maintenance.Store(active)
}

// ListBackups returns all non-deleted backup records ordered newest-first.
func (s *Service) ListBackups(ctx context.Context) ([]BackupRecord, error) {
	return s.repo.ListRecords(ctx, false)
}

// GetSettings returns the singleton backup_settings configuration.
func (s *Service) GetSettings(ctx context.Context) (*BackupSettings, error) {
	return s.repo.GetSettings(ctx)
}

// UpdateSettings validates partial updates, persists them, dynamically reloads cron, and logs an audit entry.
func (s *Service) UpdateSettings(ctx context.Context, actorID int, req UpdateSettingsRequest, ip string) (*BackupSettings, error) {
	if req.CronExpr != nil {
		expr := strings.TrimSpace(*req.CronExpr)
		if _, err := standardCronParser.Parse(expr); err != nil {
			return nil, fmt.Errorf("invalid cron expression %q: %w", expr, err)
		}
		req.CronExpr = &expr
	}
	if req.DailyKeep != nil && (*req.DailyKeep < 1 || *req.DailyKeep > 90) {
		return nil, errors.New("daily_keep must be between 1 and 90")
	}
	if req.WeeklyKeep != nil && (*req.WeeklyKeep < 0 || *req.WeeklyKeep > 52) {
		return nil, errors.New("weekly_keep must be between 0 and 52")
	}
	if req.MonthlyKeep != nil && (*req.MonthlyKeep < 0 || *req.MonthlyKeep > 36) {
		return nil, errors.New("monthly_keep must be between 0 and 36")
	}
	if req.MinKeep != nil && (*req.MinKeep < 1 || *req.MinKeep > 30) {
		return nil, errors.New("min_keep must be between 1 and 30")
	}
	if req.AlertStaleHours != nil && (*req.AlertStaleHours < 6 || *req.AlertStaleHours > 168) {
		return nil, errors.New("alert_stale_hours must be between 6 and 168")
	}
	if req.OffsiteEnabled != nil && *req.OffsiteEnabled && s.offsite == nil {
		return nil, fmt.Errorf("%w: off-site S3 storage is not configured", ErrNotConfigured)
	}

	updated, err := s.repo.UpdateSettings(ctx, actorID, req)
	if err != nil {
		return nil, err
	}

	if err := s.reloadCronFromSettings(updated); err != nil {
		return nil, fmt.Errorf("reload backup schedule: %w", err)
	}

	var actorPtr *int
	if actorID > 0 {
		id := actorID
		actorPtr = &id
	}
	_ = s.repo.WriteAuditLog(ctx, actorPtr, "BACKUP_SETTINGS_UPDATED", "1", ip, map[string]any{
		"schedule_enabled":    updated.ScheduleEnabled,
		"cron_expr":           updated.CronExpr,
		"daily_keep":          updated.DailyKeep,
		"weekly_keep":         updated.WeeklyKeep,
		"monthly_keep":        updated.MonthlyKeep,
		"min_keep":            updated.MinKeep,
		"offsite_enabled":     updated.OffsiteEnabled,
		"alert_email_enabled": updated.AlertEmailEnabled,
		"alert_stale_hours":   updated.AlertStaleHours,
	})
	return updated, nil
}

// CreateBackup runs dump -> verify -> bundle -> encrypt -> atomic move -> sidecar -> DB record -> optional off-site upload.
func (s *Service) CreateBackup(ctx context.Context, triggerType string, actorID *int, ip string) (*BackupRecord, error) {
	release, err := s.acquireOpLock(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	return s.createBackupLocked(ctx, triggerType, actorID, ip)
}

func (s *Service) createBackupLocked(ctx context.Context, triggerType string, actorID *int, ip string) (*BackupRecord, error) {
	if len(s.cfg.BackupEncryptionKey) != aes256KeySize {
		return nil, fmt.Errorf("%w: BACKUP_ENCRYPTION_KEY is not configured", ErrNotConfigured)
	}
	if strings.TrimSpace(s.cfg.BackupLocalDir) == "" {
		return nil, fmt.Errorf("%w: BACKUP_LOCAL_DIR is not configured", ErrNotConfigured)
	}
	if s.pg == nil {
		return nil, fmt.Errorf("%w: PostgreSQL backup runner is not configured", ErrNotConfigured)
	}
	dumpOK, restoreOK := s.pg.ToolsAvailable()
	if !dumpOK || !restoreOK {
		return nil, errors.New("required PostgreSQL tools (pg_dump and pg_restore) are not available")
	}

	triggerType = normalizeTriggerType(triggerType)

	tmpDir, err := s.ensureDirs()
	if err != nil {
		return nil, err
	}

	now := s.nowFn().UTC()
	filename, err := GenerateBackupFilename(now)
	if err != nil {
		return nil, err
	}
	finalEncPath, err := SafeJoinBackupDir(s.cfg.BackupLocalDir, filename)
	if err != nil {
		return nil, err
	}

	settings, _ := s.repo.GetSettings(ctx)
	offsiteStatus := OffsiteDisabled
	if settings != nil && settings.OffsiteEnabled && s.offsite != nil {
		offsiteStatus = OffsitePending
	}

	pgVersion, _ := s.repo.PGVersion(ctx)
	migrations, err := s.repo.ListSchemaMigrations(ctx)
	if err != nil {
		return nil, fmt.Errorf("list applied schema migrations: %w", err)
	}

	rec := &BackupRecord{
		ID:             uuid.New(),
		Filename:       filename,
		TriggerType:    triggerType,
		Status:         StatusRunning,
		Encrypted:      true,
		KeyFingerprint: KeyFingerprint(s.cfg.BackupEncryptionKey),
		PGVersion:      pgVersion,
		LocalPresent:   false,
		OffsiteStatus:  offsiteStatus,
		CreatedBy:      actorID,
		CreatedAt:      now,
	}
	if err := s.repo.CreateRecord(ctx, rec); err != nil {
		return nil, err
	}

	encCommitted := false
	markFailed := func(opErr error) (*BackupRecord, error) {
		if encCommitted {
			_ = os.Remove(finalEncPath)
			_ = os.Remove(finalEncPath + ".meta.json")
		}
		completed := s.nowFn().UTC()
		rec.Status = StatusFailed
		rec.LocalPresent = false
		rec.LastError = truncateError(opErr.Error(), 1000)
		rec.CompletedAt = &completed
		_ = s.repo.UpdateRecord(ctx, rec)
		_ = s.repo.WriteAuditLog(ctx, actorID, "BACKUP_FAILED", rec.ID.String(), ip, map[string]any{
			"filename":     rec.Filename,
			"trigger_type": rec.TriggerType,
			"error":        rec.LastError,
		})
		s.sendThrottledAlert(ctx, "backup-failed", "Backup Failed", "CRITICAL",
			fmt.Sprintf("Backup %s (%s) failed: %s", rec.Filename, rec.TriggerType, rec.LastError))
		return nil, opErr
	}

	dumpTmpPath, err := createTempPlaceholder(tmpDir, "dump-*.pg")
	if err != nil {
		return markFailed(fmt.Errorf("create temp dump file: %w", err))
	}
	defer os.Remove(dumpTmpPath)

	payloadTmpPath, err := createTempPlaceholder(tmpDir, "payload-*.tmp")
	if err != nil {
		return markFailed(fmt.Errorf("create temp payload file: %w", err))
	}
	defer os.Remove(payloadTmpPath)

	encTmp, err := os.CreateTemp(tmpDir, "enc-*.tmp")
	if err != nil {
		return markFailed(fmt.Errorf("create temp encrypted file: %w", err))
	}
	encTmpPath := encTmp.Name()
	defer os.Remove(encTmpPath)

	if err := encTmp.Chmod(0o600); err != nil {
		_ = encTmp.Close()
		return markFailed(fmt.Errorf("chmod temp encrypted file: %w", err))
	}

	if err := s.pg.Dump(ctx, dumpTmpPath); err != nil {
		_ = encTmp.Close()
		return markFailed(err)
	}

	tableCount, err := s.pg.VerifyArchive(ctx, dumpTmpPath)
	if err != nil {
		_ = encTmp.Close()
		return markFailed(fmt.Errorf("verify pg_dump archive: %w", err))
	}

	includesFiles, err := BundleWithExtraDirs(dumpTmpPath, s.cfg.BackupExtraDirs, payloadTmpPath)
	if err != nil {
		_ = encTmp.Close()
		return markFailed(fmt.Errorf("bundle backup payload: %w", err))
	}

	payloadFile, err := os.Open(payloadTmpPath)
	if err != nil {
		_ = encTmp.Close()
		return markFailed(fmt.Errorf("open bundled payload: %w", err))
	}
	plainBytes, encBytes, plainSHA, encErr := EncryptStream(payloadFile, encTmp, s.cfg.BackupEncryptionKey, DefaultChunkSize)
	_ = payloadFile.Close()
	if encErr != nil {
		_ = encTmp.Close()
		return markFailed(fmt.Errorf("encrypt backup stream: %w", encErr))
	}
	if err := encTmp.Sync(); err != nil {
		_ = encTmp.Close()
		return markFailed(fmt.Errorf("sync encrypted backup file: %w", err))
	}
	if err := encTmp.Close(); err != nil {
		return markFailed(fmt.Errorf("close encrypted backup file: %w", err))
	}

	encSHA, encSize, err := SHA256File(encTmpPath)
	if err != nil {
		return markFailed(fmt.Errorf("hash encrypted backup file: %w", err))
	}
	if encSize != encBytes {
		return markFailed(fmt.Errorf("encrypted backup size mismatch: wrote %d bytes, hashed %d", encBytes, encSize))
	}

	if err := os.Rename(encTmpPath, finalEncPath); err != nil {
		return markFailed(fmt.Errorf("finalize encrypted backup file: %w", err))
	}
	encCommitted = true

	completed := s.nowFn().UTC()
	meta := BackupSidecarMeta{
		ID:                rec.ID,
		Filename:          rec.Filename,
		TriggerType:       rec.TriggerType,
		Encrypted:         true,
		KeyFingerprint:    rec.KeyFingerprint,
		PlainSizeBytes:    plainBytes,
		EncSizeBytes:      encSize,
		PlainSHA256:       plainSHA,
		EncSHA256:         encSHA,
		IncludesFiles:     includesFiles,
		PGVersion:         pgVersion,
		SchemaTableCount:  tableCount,
		SchemaVersion:     schemaVersionFromMigrations(migrations),
		AppliedMigrations: append([]string(nil), migrations...),
		VerifiedAt:        &completed,
		CreatedAt:         rec.CreatedAt,
		CompletedAt:       &completed,
	}
	if err := WriteSidecarAtomic(finalEncPath, meta); err != nil {
		return markFailed(fmt.Errorf("write backup sidecar manifest: %w", err))
	}

	rec.Status = StatusVerified
	rec.PlainSizeBytes = plainBytes
	rec.EncSizeBytes = encSize
	rec.PlainSHA256 = plainSHA
	rec.EncSHA256 = encSHA
	rec.IncludesFiles = includesFiles
	rec.SchemaTableCount = tableCount
	rec.LocalPresent = true
	rec.LastError = ""
	rec.VerifiedAt = &completed
	rec.CompletedAt = &completed
	if err := s.repo.UpdateRecord(ctx, rec); err != nil {
		return markFailed(fmt.Errorf("persist verified backup record: %w", err))
	}

	_ = s.repo.WriteAuditLog(ctx, actorID, "BACKUP_CREATED", rec.ID.String(), ip, map[string]any{
		"filename":           rec.Filename,
		"trigger_type":       rec.TriggerType,
		"enc_size_bytes":     rec.EncSizeBytes,
		"includes_files":     rec.IncludesFiles,
		"schema_table_count": rec.SchemaTableCount,
		"offsite_status":     rec.OffsiteStatus,
	})

	// Off-site outage must never fail a locally verified backup.
	// Skip inline off-site upload during PRE_RESTORE so maintenance mode and emergency restore never stall on S3.
	if rec.OffsiteStatus == OffsitePending && s.offsite != nil && triggerType != TriggerPreRestore {
		if err := s.uploadRecordToOffsite(ctx, rec, finalEncPath, &meta); err != nil {
			log.Printf("[WARN] Off-site upload deferred for %s: %v", rec.Filename, err)
		}
	}

	return rec, nil
}

// VerifyBackup checks SHA-256 checksums, decrypts every AES-256-GCM chunk, validates archive entries,
// and executes pg_restore --list on the extracted custom-format dump.
func (s *Service) VerifyBackup(ctx context.Context, id uuid.UUID, actorID int, ip string) (*BackupRecord, error) {
	if len(s.cfg.BackupEncryptionKey) != aes256KeySize {
		return nil, fmt.Errorf("%w: BACKUP_ENCRYPTION_KEY is not configured", ErrNotConfigured)
	}
	release, err := s.acquireOpLock(ctx)
	if err != nil {
		return nil, err
	}
	defer release()

	rec, err := s.repo.GetRecordByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if !rec.LocalPresent {
		return nil, errors.New("backup archive is not present on local disk")
	}

	tmpDir, err := s.ensureDirs()
	if err != nil {
		return nil, err
	}
	encPath, err := SafeJoinBackupDir(s.cfg.BackupLocalDir, rec.Filename)
	if err != nil {
		return nil, err
	}

	actorPtr := actorID
	failVerify := func(vErr error) (*BackupRecord, error) {
		rec.Status = StatusFailed
		rec.LastError = truncateError(vErr.Error(), 1000)
		_ = s.repo.UpdateRecord(ctx, rec)
		_ = s.repo.WriteAuditLog(ctx, &actorPtr, "BACKUP_VERIFY_FAILED", rec.ID.String(), ip, map[string]any{
			"filename": rec.Filename,
			"error":    rec.LastError,
		})
		return nil, vErr
	}

	encSHA, encSize, err := SHA256File(encPath)
	if err != nil {
		return failVerify(err)
	}
	if rec.EncSHA256 != "" && encSHA != rec.EncSHA256 {
		return failVerify(errors.New("encrypted archive SHA-256 checksum mismatch"))
	}
	if rec.EncSizeBytes > 0 && encSize != rec.EncSizeBytes {
		return failVerify(fmt.Errorf("encrypted archive size mismatch: got %d, expected %d", encSize, rec.EncSizeBytes))
	}

	payloadTmpPath, err := createTempPlaceholder(tmpDir, "verify-payload-*.tmp")
	if err != nil {
		return nil, err
	}
	defer os.Remove(payloadTmpPath)

	dumpTmpPath, err := createTempPlaceholder(tmpDir, "verify-dump-*.pg")
	if err != nil {
		return nil, err
	}
	defer os.Remove(dumpTmpPath)

	plainBytes, plainSHA, err := s.decryptFileToPath(encPath, payloadTmpPath)
	if err != nil {
		return failVerify(err)
	}
	if rec.PlainSHA256 != "" && plainSHA != rec.PlainSHA256 {
		return failVerify(errors.New("decrypted payload SHA-256 checksum mismatch"))
	}
	if rec.PlainSizeBytes > 0 && plainBytes != rec.PlainSizeBytes {
		return failVerify(fmt.Errorf("decrypted payload size mismatch: got %d, expected %d", plainBytes, rec.PlainSizeBytes))
	}

	if _, err := UnbundleBackupPayload(payloadTmpPath, dumpTmpPath, ""); err != nil {
		return failVerify(fmt.Errorf("unbundle backup payload: %w", err))
	}

	tableCount, err := s.pg.VerifyArchive(ctx, dumpTmpPath)
	if err != nil {
		return failVerify(err)
	}

	now := s.nowFn().UTC()
	rec.VerifiedAt = &now
	rec.LastError = ""
	if rec.Status == StatusFailed {
		rec.Status = StatusVerified
	}
	if rec.SchemaTableCount == 0 {
		rec.SchemaTableCount = tableCount
	}
	if err := s.repo.UpdateRecord(ctx, rec); err != nil {
		return nil, err
	}

	_ = s.repo.WriteAuditLog(ctx, &actorPtr, "BACKUP_VERIFIED", rec.ID.String(), ip, map[string]any{
		"filename":           rec.Filename,
		"schema_table_count": tableCount,
	})
	return rec, nil
}

// SyncPendingOffsite retries uploading locally present PENDING/FAILED backups to append-only S3 storage.
func (s *Service) SyncPendingOffsite(ctx context.Context) (synced, failed int, err error) {
	if s.offsite == nil {
		return 0, 0, nil
	}
	settings, err := s.repo.GetSettings(ctx)
	if err != nil {
		return 0, 0, err
	}
	if !settings.OffsiteEnabled {
		return 0, 0, nil
	}

	release, err := s.acquireOpLock(ctx)
	if err != nil {
		return 0, 0, err
	}
	defer release()

	pending, err := s.repo.ListPendingOffsite(ctx, 20)
	if err != nil {
		return 0, 0, err
	}
	for i := range pending {
		rec := &pending[i]
		encPath, pathErr := SafeJoinBackupDir(s.cfg.BackupLocalDir, rec.Filename)
		if pathErr != nil {
			failed++
			continue
		}
		meta, _ := ReadSidecar(encPath)
		if uploadErr := s.uploadRecordToOffsite(ctx, rec, encPath, meta); uploadErr != nil {
			failed++
			if rec.OffsiteStatus == OffsiteFailed {
				s.sendThrottledAlert(ctx, "offsite-upload-failed", "Off-site Backup Upload Failed", "WARNING",
					fmt.Sprintf("Off-site upload for %s failed after %d attempts: %s", rec.Filename, rec.OffsiteAttempts, rec.LastError))
			}
			continue
		}
		synced++
	}
	return synced, failed, nil
}

func (s *Service) uploadRecordToOffsite(ctx context.Context, rec *BackupRecord, encPath string, meta *BackupSidecarMeta) error {
	info, err := os.Stat(encPath)
	if err != nil {
		return s.recordOffsiteFailure(ctx, rec, err)
	}

	archiveKey := rec.Filename
	sidecarKey := rec.Filename + ".meta.json"
	fullArchiveKey := s.offsite.Prefix() + archiveKey

	existingSize, exists, headErr := s.offsite.HeadObject(ctx, archiveKey)
	if headErr != nil {
		return s.recordOffsiteFailure(ctx, rec, headErr)
	}
	if !exists || existingSize != info.Size() {
		f, openErr := os.Open(encPath)
		if openErr != nil {
			return s.recordOffsiteFailure(ctx, rec, openErr)
		}
		putErr := s.offsite.PutObject(ctx, archiveKey, "application/octet-stream", f, info.Size())
		_ = f.Close()
		if putErr != nil {
			return s.recordOffsiteFailure(ctx, rec, putErr)
		}
	}

	// Best-effort upload sidecar manifest before marking synced so off-site copies remain self-describing.
	sidecarPath := encPath + ".meta.json"
	if meta != nil {
		updatedMeta := *meta
		updatedMeta.OffsiteKey = fullArchiveKey
		if err := WriteSidecarAtomic(encPath, updatedMeta); err == nil {
			meta = &updatedMeta
		}
	}
	if sf, serr := os.Open(sidecarPath); serr == nil {
		if sinfo, ierr := sf.Stat(); ierr == nil {
			putErr := s.offsite.PutObject(ctx, sidecarKey, "application/json", sf, sinfo.Size())
			_ = sf.Close()
			if putErr != nil {
				return s.recordOffsiteFailure(ctx, rec, putErr)
			}
		} else {
			_ = sf.Close()
		}
	}

	rec.OffsiteStatus = OffsiteSynced
	rec.OffsiteKey = fullArchiveKey
	rec.OffsiteAttempts++
	rec.LastError = ""
	return s.repo.UpdateRecord(ctx, rec)
}

func (s *Service) recordOffsiteFailure(ctx context.Context, rec *BackupRecord, err error) error {
	rec.OffsiteAttempts++
	rec.LastError = truncateError(err.Error(), 1000)
	if rec.OffsiteAttempts >= maxOffsiteAttemptsBeforeFail {
		rec.OffsiteStatus = OffsiteFailed
	} else {
		rec.OffsiteStatus = OffsitePending
	}
	_ = s.repo.UpdateRecord(ctx, rec)
	return err
}

// RunRetentionCleanup deletes redundant local backup copies according to the GFS policy.
// Off-site S3 objects are never deleted.
func (s *Service) RunRetentionCleanup(ctx context.Context, actorID *int, ip string) (deleted []string, skippedReason string, err error) {
	release, err := s.acquireOpLock(ctx)
	if err != nil {
		return nil, "", err
	}
	defer release()

	settings, err := s.repo.GetSettings(ctx)
	if err != nil {
		return nil, "", err
	}
	records, err := s.repo.ListRecords(ctx, false)
	if err != nil {
		return nil, "", err
	}

	toDelete := PlanRetentionPruning(records, *settings, s.nowFn())
	if len(toDelete) == 0 {
		return []string{}, "no backups exceeded retention policy", nil
	}

	deleted = make([]string, 0, len(toDelete))
	for _, rec := range toDelete {
		encPath, pathErr := SafeJoinBackupDir(s.cfg.BackupLocalDir, rec.Filename)
		if pathErr != nil {
			return deleted, "", pathErr
		}
		if err := removeLocalArchiveAndSidecar(encPath); err != nil {
			return deleted, "", err
		}
		softDeleteRow := rec.OffsiteStatus != OffsiteSynced
		if err := s.repo.MarkLocalDeleted(ctx, rec.ID, softDeleteRow); err != nil {
			return deleted, "", err
		}
		deleted = append(deleted, rec.Filename)
		_ = s.repo.WriteAuditLog(ctx, actorID, "BACKUP_RETENTION_DELETED", rec.ID.String(), ip, map[string]any{
			"filename":       rec.Filename,
			"offsite_status": rec.OffsiteStatus,
			"reason":         "gfs_retention",
		})
	}
	return deleted, "", nil
}

// PrepareDownload re-authenticates the Admin and returns a file path ready for streaming.
// Callers must invoke cleanup() after the response finishes.
func (s *Service) PrepareDownload(ctx context.Context, id uuid.UUID, actorID int, req DownloadRequest, ip string) (filePath, downloadName, contentType string, cleanup func(), err error) {
	ok, err := s.repo.VerifyAdminPassword(ctx, actorID, req.Password)
	if err != nil {
		return "", "", "", nil, err
	}
	if !ok {
		return "", "", "", nil, ErrInvalidPassword
	}

	format := strings.ToLower(strings.TrimSpace(req.Format))
	if format == "" {
		format = "encrypted"
	}
	if format != "encrypted" && format != "decrypted" {
		return "", "", "", nil, fmt.Errorf("unsupported download format %q (expected encrypted or decrypted)", format)
	}

	rec, err := s.repo.GetRecordByID(ctx, id)
	if err != nil {
		return "", "", "", nil, err
	}

	encPath, encCleanup, fetchedOffsite, err := s.materializeEncryptedFile(ctx, rec, false)
	if err != nil {
		return "", "", "", nil, err
	}

	actorPtr := actorID
	if format == "encrypted" {
		_ = s.repo.WriteAuditLog(ctx, &actorPtr, "BACKUP_DOWNLOADED", rec.ID.String(), ip, map[string]any{
			"filename":      rec.Filename,
			"format":        "encrypted",
			"offsite_fetch": fetchedOffsite,
		})
		return encPath, rec.Filename, "application/octet-stream", encCleanup, nil
	}

	if len(s.cfg.BackupEncryptionKey) != aes256KeySize {
		encCleanup()
		return "", "", "", nil, fmt.Errorf("%w: BACKUP_ENCRYPTION_KEY is not configured", ErrNotConfigured)
	}
	tmpDir, err := s.ensureDirs()
	if err != nil {
		encCleanup()
		return "", "", "", nil, err
	}
	decTmpPath, err := createTempPlaceholder(tmpDir, "download-dec-*.tmp")
	if err != nil {
		encCleanup()
		return "", "", "", nil, err
	}

	_, plainSHA, err := s.decryptFileToPath(encPath, decTmpPath)
	if err != nil {
		_ = os.Remove(decTmpPath)
		encCleanup()
		return "", "", "", nil, err
	}
	if rec.PlainSHA256 != "" && plainSHA != rec.PlainSHA256 {
		_ = os.Remove(decTmpPath)
		encCleanup()
		return "", "", "", nil, errors.New("decrypted payload SHA-256 checksum mismatch")
	}

	baseName := strings.TrimSuffix(rec.Filename, ".uspb.enc")
	if rec.IncludesFiles {
		downloadName = baseName + ".tar"
	} else {
		downloadName = baseName + ".dump"
	}

	_ = s.repo.WriteAuditLog(ctx, &actorPtr, "BACKUP_DOWNLOADED", rec.ID.String(), ip, map[string]any{
		"filename":      rec.Filename,
		"format":        "decrypted",
		"offsite_fetch": fetchedOffsite,
	})

	cleanup = func() {
		_ = os.Remove(decTmpPath)
		encCleanup()
	}
	return decTmpPath, downloadName, "application/octet-stream", cleanup, nil
}

// SaveUploadedBackup validates an uploaded encrypted backup archive completely before
// moving it into BACKUP_LOCAL_DIR and recording it as VERIFIED.
func (s *Service) SaveUploadedBackup(ctx context.Context, r io.Reader, size int64, actorID int, ip string) (*BackupRecord, error) {
	if len(s.cfg.BackupEncryptionKey) != aes256KeySize {
		return nil, fmt.Errorf("%w: BACKUP_ENCRYPTION_KEY is not configured", ErrNotConfigured)
	}
	if strings.TrimSpace(s.cfg.BackupLocalDir) == "" {
		return nil, fmt.Errorf("%w: BACKUP_LOCAL_DIR is not configured", ErrNotConfigured)
	}
	if r == nil {
		return nil, errors.New("upload reader must not be nil")
	}
	if s.pg == nil {
		return nil, fmt.Errorf("%w: PostgreSQL backup runner is not configured", ErrNotConfigured)
	}

	maxMB := s.cfg.BackupMaxUploadMB
	if maxMB <= 0 {
		maxMB = defaultMaxUploadMB
	}
	maxBytes := int64(maxMB) * 1024 * 1024
	if size > maxBytes {
		return nil, fmt.Errorf("uploaded backup exceeds maximum allowed size of %d MB", maxMB)
	}

	release, err := s.acquireOpLock(ctx)
	if err != nil {
		return nil, err
	}
	defer release()

	tmpDir, err := s.ensureDirs()
	if err != nil {
		return nil, err
	}

	uploadTmp, err := os.CreateTemp(tmpDir, "upload-*.tmp")
	if err != nil {
		return nil, fmt.Errorf("create temp upload file: %w", err)
	}
	uploadTmpPath := uploadTmp.Name()
	defer os.Remove(uploadTmpPath)

	if err := uploadTmp.Chmod(0o600); err != nil {
		_ = uploadTmp.Close()
		return nil, err
	}
	written, err := io.Copy(uploadTmp, io.LimitReader(r, maxBytes+1))
	if err != nil {
		_ = uploadTmp.Close()
		return nil, fmt.Errorf("read uploaded backup: %w", err)
	}
	if written > maxBytes {
		_ = uploadTmp.Close()
		return nil, fmt.Errorf("uploaded backup exceeds maximum allowed size of %d MB", maxMB)
	}
	if err := uploadTmp.Sync(); err != nil {
		_ = uploadTmp.Close()
		return nil, err
	}
	if err := uploadTmp.Close(); err != nil {
		return nil, err
	}

	keyFP, err := PeekEncryptedHeader(uploadTmpPath)
	if err != nil {
		return nil, fmt.Errorf("invalid uploaded backup: %w", err)
	}

	payloadTmpPath, err := createTempPlaceholder(tmpDir, "upload-payload-*.tmp")
	if err != nil {
		return nil, err
	}
	defer os.Remove(payloadTmpPath)

	plainBytes, plainSHA, err := s.decryptFileToPath(uploadTmpPath, payloadTmpPath)
	if err != nil {
		return nil, fmt.Errorf("uploaded backup failed decryption verification: %w", err)
	}

	dumpTmpPath, err := createTempPlaceholder(tmpDir, "upload-dump-*.pg")
	if err != nil {
		return nil, err
	}
	defer os.Remove(dumpTmpPath)

	if _, err := UnbundleBackupPayload(payloadTmpPath, dumpTmpPath, ""); err != nil {
		return nil, fmt.Errorf("uploaded backup failed payload validation: %w", err)
	}

	tableCount, err := s.pg.VerifyArchive(ctx, dumpTmpPath)
	if err != nil {
		return nil, fmt.Errorf("uploaded backup failed pg_restore verification: %w", err)
	}

	includesFiles := !hasPGDumpMagic(payloadTmpPath)
	encSHA, encSize, err := SHA256File(uploadTmpPath)
	if err != nil {
		return nil, err
	}

	now := s.nowFn().UTC()
	filename, err := GenerateBackupFilename(now)
	if err != nil {
		return nil, err
	}
	finalEncPath, err := SafeJoinBackupDir(s.cfg.BackupLocalDir, filename)
	if err != nil {
		return nil, err
	}
	if err := os.Rename(uploadTmpPath, finalEncPath); err != nil {
		return nil, fmt.Errorf("finalize uploaded backup file: %w", err)
	}

	id := uuid.New()
	meta := BackupSidecarMeta{
		ID:               id,
		Filename:         filename,
		TriggerType:      TriggerUploaded,
		Encrypted:        true,
		KeyFingerprint:   keyFP,
		PlainSizeBytes:   plainBytes,
		EncSizeBytes:     encSize,
		PlainSHA256:      plainSHA,
		EncSHA256:        encSHA,
		IncludesFiles:    includesFiles,
		SchemaTableCount: tableCount,
		VerifiedAt:       &now,
		CreatedAt:        now,
		CompletedAt:      &now,
	}
	if err := WriteSidecarAtomic(finalEncPath, meta); err != nil {
		_ = os.Remove(finalEncPath)
		return nil, fmt.Errorf("write uploaded backup sidecar: %w", err)
	}

	actorPtr := actorID
	rec := &BackupRecord{
		ID:               id,
		Filename:         filename,
		TriggerType:      TriggerUploaded,
		Status:           StatusVerified,
		Encrypted:        true,
		KeyFingerprint:   keyFP,
		PlainSizeBytes:   plainBytes,
		EncSizeBytes:     encSize,
		PlainSHA256:      plainSHA,
		EncSHA256:        encSHA,
		IncludesFiles:    includesFiles,
		SchemaTableCount: tableCount,
		LocalPresent:     true,
		OffsiteStatus:    OffsiteDisabled,
		VerifiedAt:       &now,
		CreatedBy:        &actorPtr,
		CreatedAt:        now,
		CompletedAt:      &now,
	}
	if err := s.repo.CreateRecord(ctx, rec); err != nil {
		_ = removeLocalArchiveAndSidecar(finalEncPath)
		return nil, err
	}

	_ = s.repo.WriteAuditLog(ctx, &actorPtr, "BACKUP_UPLOADED", rec.ID.String(), ip, map[string]any{
		"filename":           rec.Filename,
		"enc_size_bytes":     rec.EncSizeBytes,
		"includes_files":     rec.IncludesFiles,
		"schema_table_count": rec.SchemaTableCount,
	})
	return rec, nil
}

// DeleteLocalBackup deletes a local backup copy after password verification while enforcing
// the 1-backup local safety floor. Off-site S3 objects are never touched.
func (s *Service) DeleteLocalBackup(ctx context.Context, id uuid.UUID, actorID int, req DeleteRequest, ip string) error {
	ok, err := s.repo.VerifyAdminPassword(ctx, actorID, req.Password)
	if err != nil {
		return err
	}
	if !ok {
		return ErrInvalidPassword
	}

	release, err := s.acquireOpLock(ctx)
	if err != nil {
		return err
	}
	defer release()

	rec, err := s.repo.GetRecordByID(ctx, id)
	if err != nil {
		return err
	}
	if !rec.LocalPresent {
		return errors.New("backup archive is already removed from local disk")
	}

	if rec.Status == StatusVerified || rec.Status == StatusRestored {
		localCount, err := s.repo.CountLocalVerified(ctx)
		if err != nil {
			return err
		}
		if localCount <= 1 {
			return ErrSafetyFloor
		}
	}

	encPath, err := SafeJoinBackupDir(s.cfg.BackupLocalDir, rec.Filename)
	if err != nil {
		return err
	}
	if err := removeLocalArchiveAndSidecar(encPath); err != nil {
		return err
	}

	softDeleteRow := rec.OffsiteStatus != OffsiteSynced
	if err := s.repo.MarkLocalDeleted(ctx, id, softDeleteRow); err != nil {
		return err
	}

	actorPtr := actorID
	_ = s.repo.WriteAuditLog(ctx, &actorPtr, "BACKUP_DELETED", rec.ID.String(), ip, map[string]any{
		"filename":       rec.Filename,
		"offsite_status": rec.OffsiteStatus,
		"local_only":     true,
	})
	return nil
}

// RestoreBackup validates guardrails and schema compatibility, enters maintenance mode,
// takes a mandatory PRE_RESTORE snapshot, runs atomic pg_restore, applies optional forward
// migrations, preserves live backup_settings, reconciles sidecars, and clears maintenance mode via defer.
func (s *Service) RestoreBackup(ctx context.Context, id uuid.UUID, actorID int, req RestoreRequest, ip string) (*BackupRecord, string, error) {
	ok, err := s.repo.VerifyAdminPassword(ctx, actorID, req.Password)
	if err != nil {
		return nil, "", err
	}
	if !ok {
		return nil, "", ErrInvalidPassword
	}
	if req.Confirmation != restoreConfirmationToken || !req.AcknowledgeDowntime {
		return nil, "", ErrBadConfirmation
	}
	if len(s.cfg.BackupEncryptionKey) != aes256KeySize {
		return nil, "", fmt.Errorf("%w: BACKUP_ENCRYPTION_KEY is not configured", ErrNotConfigured)
	}
	if s.pg == nil {
		return nil, "", fmt.Errorf("%w: PostgreSQL backup runner is not configured", ErrNotConfigured)
	}

	release, err := s.acquireOpLock(ctx)
	if err != nil {
		return nil, "", err
	}
	defer release()

	target, err := s.repo.GetRecordByID(ctx, id)
	if err != nil {
		return nil, "", err
	}

	encPath, encCleanup, _, err := s.materializeEncryptedFile(ctx, target, true)
	if err != nil {
		return nil, "", err
	}
	defer encCleanup()

	bundled, err := ListBundledMigrations(s.cfg.MigrationsDir)
	if err != nil {
		return nil, "", fmt.Errorf("load bundled migrations for schema check: %w", err)
	}
	sidecar, sidecarErr := ReadSidecar(encPath)
	var missingForward []string
	if len(bundled) > 0 {
		if sidecarErr != nil || sidecar == nil {
			return nil, "", fmt.Errorf("cannot verify snapshot schema compatibility: backup sidecar metadata (.meta.json) is missing or unreadable: %w", sidecarErr)
		}
		if len(sidecar.AppliedMigrations) == 0 {
			if !req.UpgradeSchema {
				return nil, "", fmt.Errorf("%w: snapshot does not record applied migrations; explicit upgrade_schema confirmation is required", ErrSchemaUpgradeRequired)
			}
			missingForward = append([]string(nil), bundled...)
		} else {
			var extraInSnapshot []string
			missingForward, extraInSnapshot = CompareSchemas(sidecar.AppliedMigrations, bundled)
			if len(extraInSnapshot) > 0 {
				return nil, "", fmt.Errorf("%w: %s", ErrSchemaTooNew, strings.Join(extraInSnapshot, ", "))
			}
			if len(missingForward) > 0 && !req.UpgradeSchema {
				return nil, "", fmt.Errorf("%w: %s", ErrSchemaUpgradeRequired, strings.Join(missingForward, ", "))
			}
		}
	} else if sidecarErr == nil && sidecar != nil && len(sidecar.AppliedMigrations) > 0 {
		_, extraInSnapshot := CompareSchemas(sidecar.AppliedMigrations, bundled)
		if len(extraInSnapshot) > 0 {
			return nil, "", fmt.Errorf("%w: %s", ErrSchemaTooNew, strings.Join(extraInSnapshot, ", "))
		}
	}

	tmpDir, err := s.ensureDirs()
	if err != nil {
		return nil, "", err
	}

	encSHA, encSize, err := SHA256File(encPath)
	if err != nil {
		return nil, "", err
	}
	if target.EncSHA256 != "" && encSHA != target.EncSHA256 {
		return nil, "", errors.New("encrypted backup SHA-256 checksum mismatch")
	}
	if target.EncSizeBytes > 0 && encSize != target.EncSizeBytes {
		return nil, "", fmt.Errorf("encrypted backup size mismatch: got %d, expected %d", encSize, target.EncSizeBytes)
	}

	payloadTmpPath, err := createTempPlaceholder(tmpDir, "restore-payload-*.tmp")
	if err != nil {
		return nil, "", err
	}
	defer os.Remove(payloadTmpPath)

	dumpTmpPath, err := createTempPlaceholder(tmpDir, "restore-dump-*.pg")
	if err != nil {
		return nil, "", err
	}
	defer os.Remove(dumpTmpPath)

	plainBytes, plainSHA, err := s.decryptFileToPath(encPath, payloadTmpPath)
	if err != nil {
		return nil, "", fmt.Errorf("decrypt backup for restore: %w", err)
	}
	if target.PlainSHA256 != "" && plainSHA != target.PlainSHA256 {
		return nil, "", errors.New("decrypted backup SHA-256 checksum mismatch")
	}
	if target.PlainSizeBytes > 0 && plainBytes != target.PlainSizeBytes {
		return nil, "", fmt.Errorf("decrypted backup size mismatch: got %d, expected %d", plainBytes, target.PlainSizeBytes)
	}

	// Pre-validate bundle contents without writing extra files until restore runs.
	if _, err := UnbundleBackupPayload(payloadTmpPath, dumpTmpPath, ""); err != nil {
		return nil, "", fmt.Errorf("validate backup payload before restore: %w", err)
	}

	tableCount, err := s.pg.VerifyArchive(ctx, dumpTmpPath)
	if err != nil {
		return nil, "", fmt.Errorf("verify archive before restore: %w", err)
	}

	liveSettings, err := s.repo.GetSettings(ctx)
	if err != nil {
		return nil, "", fmt.Errorf("cache live backup settings before restore: %w", err)
	}

	s.setMaintenance(true)
	defer s.setMaintenance(false)

	actorPtr := actorID
	preRestoreRec, err := s.createBackupLocked(ctx, TriggerPreRestore, &actorPtr, ip)
	if err != nil {
		return nil, "", fmt.Errorf("mandatory PRE_RESTORE safety backup failed; restore aborted: %w", err)
	}

	if err := s.pg.Restore(ctx, dumpTmpPath); err != nil {
		return nil, "", fmt.Errorf("pg_restore failed (pre-restore backup %s is intact): %w", preRestoreRec.Filename, err)
	}

	if len(missingForward) > 0 {
		var migErr error
		switch {
		case s.migrateFn != nil:
			migErr = s.migrateFn(ctx, s.cfg.MigrationsDir, missingForward)
		case s.db != nil:
			migErr = ApplyForwardMigrations(ctx, s.db, s.cfg.MigrationsDir, missingForward)
		default:
			migErr = errors.New("no database connection available to apply forward migrations")
		}
		if migErr != nil {
			// Best-effort reconcile so the PRE_RESTORE safety snapshot remains visible in /admin/backups.
			_ = s.reconcileSidecarsLocked(ctx)
			return nil, "", fmt.Errorf("forward migration after restore failed (pre-restore backup %s is intact): %w", preRestoreRec.Filename, migErr)
		}
	}

	// Restore live backup_settings; if updated_by references an Admin absent in an older snapshot (FK 23503), retry once with nil.
	if err := s.repo.SaveSettingsExact(ctx, liveSettings); err != nil {
		if liveSettings.UpdatedBy != nil && isForeignKeyViolation(err) {
			fallback := cloneSettings(*liveSettings)
			fallback.UpdatedBy = nil
			if retryErr := s.repo.SaveSettingsExact(ctx, &fallback); retryErr != nil {
				return nil, "", fmt.Errorf("preserve live backup_settings after restore (retry without updated_by): %w", retryErr)
			}
			liveSettings = &fallback
		} else {
			return nil, "", fmt.Errorf("preserve live backup_settings after restore: %w", err)
		}
	}

	if err := s.reconcileSidecarsLocked(ctx); err != nil {
		return nil, "", fmt.Errorf("reconcile sidecars after restore: %w", err)
	}
	_ = s.reloadCronFromSettings(liveSettings)

	stagingDir := ""
	if target.IncludesFiles {
		candidate := filepath.Join(s.cfg.BackupLocalDir, "restored-files-"+target.ID.String())
		if _, statErr := os.Stat(candidate); statErr == nil {
			candidate = filepath.Join(s.cfg.BackupLocalDir, fmt.Sprintf("restored-files-%s-%d", target.ID.String(), s.nowFn().Unix()))
		}
		stageDumpPath, err := createTempPlaceholder(tmpDir, "restore-stage-dump-*.pg")
		if err != nil {
			return nil, "", fmt.Errorf("prepare dump placeholder for file extraction: %w", err)
		}
		defer os.Remove(stageDumpPath)
		extracted, err := UnbundleBackupPayload(payloadTmpPath, stageDumpPath, candidate)
		if err != nil {
			return nil, "", fmt.Errorf("extract bundled files to staging dir: %w", err)
		}
		if extracted {
			stagingDir = candidate
		}
	}

	restoredRec, err := s.repo.GetRecordByID(ctx, target.ID)
	if errors.Is(err, ErrNotFound) {
		upserted := *target
		upserted.Status = StatusRestored
		upserted.LastError = ""
		if upserted.SchemaTableCount == 0 {
			upserted.SchemaTableCount = tableCount
		}
		if upsertErr := s.repo.UpsertFromSidecar(ctx, &upserted); upsertErr != nil {
			return nil, stagingDir, fmt.Errorf("re-insert restored backup record: %w", upsertErr)
		}
		restoredRec = &upserted
	} else if err != nil {
		return nil, stagingDir, fmt.Errorf("reload backup record after restore: %w", err)
	}
	restoredRec.Status = StatusRestored
	restoredRec.LastError = ""
	if restoredRec.SchemaTableCount == 0 {
		restoredRec.SchemaTableCount = tableCount
	}
	if err := s.repo.UpdateRecord(ctx, restoredRec); err != nil {
		return nil, stagingDir, fmt.Errorf("mark backup record RESTORED: %w", err)
	}

	auditMeta := map[string]any{
		"filename":              target.Filename,
		"pre_restore_backup_id": preRestoreRec.ID.String(),
		"pre_restore_filename":  preRestoreRec.Filename,
		"schema_upgraded":       len(missingForward) > 0,
		"applied_migrations":    missingForward,
		"staging_dir":           stagingDir,
	}
	if auditErr := s.repo.WriteAuditLog(ctx, &actorPtr, "BACKUP_RESTORED", target.ID.String(), ip, auditMeta); auditErr != nil {
		if isForeignKeyViolation(auditErr) {
			auditMeta["original_actor_user_id"] = actorPtr
			if retryErr := s.repo.WriteAuditLog(ctx, nil, "BACKUP_RESTORED", target.ID.String(), ip, auditMeta); retryErr != nil {
				log.Printf("[WARN] Failed to write BACKUP_RESTORED audit log (retry without actor_user_id): %v", retryErr)
			}
		} else {
			log.Printf("[WARN] Failed to write BACKUP_RESTORED audit log: %v", auditErr)
		}
	}
	return restoredRec, stagingDir, nil
}

// ReconcileSidecars scans BACKUP_LOCAL_DIR for valid .uspb.enc + .meta.json pairs and upserts them into backup_records.
func (s *Service) ReconcileSidecars(ctx context.Context) error {
	release, err := s.acquireOpLock(ctx)
	if err != nil {
		return err
	}
	defer release()
	return s.reconcileSidecarsLocked(ctx)
}

func (s *Service) reconcileSidecarsLocked(ctx context.Context) error {
	dir := strings.TrimSpace(s.cfg.BackupLocalDir)
	if dir == "" {
		return nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("read backup directory for sidecar reconciliation: %w", err)
	}

	settings, _ := s.repo.GetSettings(ctx)
	offsiteEnabled := s.offsite != nil && settings != nil && settings.OffsiteEnabled

	for _, entry := range entries {
		if entry.IsDir() || entry.Type()&os.ModeSymlink != 0 {
			continue
		}
		name := entry.Name()
		if !strings.HasSuffix(name, ".uspb.enc") {
			continue
		}
		if err := ValidateBackupFilename(name); err != nil {
			continue
		}
		encPath, err := SafeJoinBackupDir(dir, name)
		if err != nil {
			continue
		}
		meta, err := ReadSidecar(encPath)
		if err != nil {
			continue
		}
		if meta.Filename != name || ValidateBackupFilename(meta.Filename) != nil {
			continue
		}
		fi, err := os.Stat(encPath)
		if err != nil {
			continue
		}

		encSize := meta.EncSizeBytes
		if encSize <= 0 {
			encSize = fi.Size()
		}
		offsiteStatus := OffsiteDisabled
		if meta.OffsiteKey != "" {
			offsiteStatus = OffsiteSynced
		} else if offsiteEnabled {
			offsiteStatus = OffsitePending
		}
		trigger := normalizeTriggerType(meta.TriggerType)
		rec := &BackupRecord{
			ID:               meta.ID,
			Filename:         name,
			TriggerType:      trigger,
			Status:           StatusVerified,
			Encrypted:        meta.Encrypted,
			KeyFingerprint:   meta.KeyFingerprint,
			PlainSizeBytes:   meta.PlainSizeBytes,
			EncSizeBytes:     encSize,
			PlainSHA256:      meta.PlainSHA256,
			EncSHA256:        meta.EncSHA256,
			IncludesFiles:    meta.IncludesFiles,
			PGVersion:        meta.PGVersion,
			SchemaTableCount: meta.SchemaTableCount,
			LocalPresent:     true,
			OffsiteStatus:    offsiteStatus,
			OffsiteKey:       meta.OffsiteKey,
			VerifiedAt:       meta.VerifiedAt,
			CreatedAt:        meta.CreatedAt,
			CompletedAt:      meta.CompletedAt,
		}
		if err := s.repo.UpsertFromSidecar(ctx, rec); err != nil {
			return fmt.Errorf("upsert sidecar %q: %w", name, err)
		}
	}
	return nil
}

// GetSystemHealth returns database, runtime, disk, backup, off-site, scheduler, and warning diagnostics.
// No secret keys, passwords, webhook URLs, or credentials are ever included.
func (s *Service) GetSystemHealth(ctx context.Context) (*SystemHealthReport, error) {
	now := s.nowFn().UTC()
	uptime := int64(now.Sub(s.startedAt).Seconds())
	if uptime < 0 {
		uptime = 0
	}

	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)

	report := &SystemHealthReport{
		AppUptimeSeconds:  uptime,
		MemoryAllocBytes:  ms.Alloc,
		MemorySysBytes:    ms.Sys,
		MaintenanceActive: s.IsMaintenanceActive(),
		CheckedAt:         now,
		Warnings:          []HealthWarning{},
	}

	if lat, err := s.repo.PingLatency(ctx); err == nil {
		report.DBConnected = true
		report.DBPingLatencyMs = lat.Milliseconds()
	}
	if ver, err := s.repo.PGVersion(ctx); err == nil {
		report.PGVersion = ver
	}

	if dir := strings.TrimSpace(s.cfg.BackupLocalDir); dir != "" {
		usage, err := GetDiskUsage(dir)
		if errors.Is(err, os.ErrNotExist) {
			probe := filepath.Clean(dir)
			for {
				parent := filepath.Dir(probe)
				if parent == probe {
					break
				}
				probe = parent
				if _, statErr := os.Stat(probe); statErr == nil {
					usage, err = GetDiskUsage(probe)
					break
				}
			}
		}
		if err == nil {
			report.DiskTotalBytes = usage.TotalBytes
			report.DiskUsedBytes = usage.UsedBytes
			report.DiskFreeBytes = usage.FreeBytes
			report.DiskUsedPercent = usage.UsedPercent
		}
	}

	if latest, err := s.repo.GetLatestVerified(ctx); err == nil && latest != nil {
		ts := latest.CreatedAt
		if latest.VerifiedAt != nil {
			ts = *latest.VerifiedAt
		}
		report.LastVerifiedBackupAt = &ts
		age := now.Sub(ts).Hours()
		if age < 0 {
			age = 0
		}
		report.LastBackupAgeHours = &age
	}
	if count, err := s.repo.CountLocalVerified(ctx); err == nil {
		report.LocalVerifiedCount = count
	}
	if records, err := s.repo.ListRecords(ctx, false); err == nil {
		for _, rec := range records {
			if rec.OffsiteStatus == OffsitePending {
				report.OffsitePendingCount++
			} else if rec.OffsiteStatus == OffsiteFailed {
				report.OffsiteFailedCount++
			}
		}
	}

	settings, _ := s.repo.GetSettings(ctx)
	if settings != nil {
		report.ScheduleEnabled = settings.ScheduleEnabled
		report.CronExpr = settings.CronExpr
		report.OffsiteEnabled = settings.OffsiteEnabled
		if settings.ScheduleEnabled {
			if next := s.nextScheduledRun(settings.CronExpr, now); next != nil {
				report.NextScheduledRun = next
			}
		}
	}

	if s.offsite != nil {
		report.OffsiteConfigured = true
		report.OffsiteEndpointHost = s.offsite.EndpointHost()
		report.OffsiteBucket = s.offsite.Bucket()
		report.OffsitePrefix = s.offsite.Prefix()
	}

	if len(s.cfg.BackupEncryptionKey) == aes256KeySize {
		report.EncryptionConfigured = true
		report.KeyFingerprint = KeyFingerprint(s.cfg.BackupEncryptionKey)
	}
	if s.pg != nil {
		report.PGDumpAvailable, report.PGRestoreAvailable = s.pg.ToolsAvailable()
	}
	if s.notifier != nil {
		report.AlertEmailConfigured = s.notifier.IsSMTPConfigured()
		report.AlertWebhookConfigured = s.notifier.IsWebhookConfigured()
	}

	report.Warnings = evaluateHealthWarnings(report, settings)
	report.Status = overallHealthStatus(report.Warnings)
	return report, nil
}

// SendTestAlert sends a test notification via configured SMTP/webhook channels.
// Returns ErrNotConfigured (wrapping ErrNotifierNotConfigured) when no channel is configured.
func (s *Service) SendTestAlert(ctx context.Context, actorID int, ip string) error {
	if s.notifier == nil || !s.notifier.IsConfigured() {
		return fmt.Errorf("%w: %w", ErrNotConfigured, ErrNotifierNotConfigured)
	}
	if err := s.notifier.SendAlert(ctx, "USPB Backup Test Alert", "INFO", "This is a test notification from Urban Services Portal Balangoda backup monitoring."); err != nil {
		return err
	}
	actorPtr := actorID
	_ = s.repo.WriteAuditLog(ctx, &actorPtr, "BACKUP_TEST_ALERT_SENT", "1", ip, map[string]any{
		"smtp_configured":    s.notifier.IsSMTPConfigured(),
		"webhook_configured": s.notifier.IsWebhookConfigured(),
	})
	return nil
}

// StartScheduler launches the Asia/Colombo cron job and 15-minute off-site retry/alert ticker.
func (s *Service) StartScheduler(ctx context.Context) error {
	s.cronMu.Lock()
	defer s.cronMu.Unlock()

	if s.cronInst != nil {
		return nil
	}

	schedCtx, cancel := context.WithCancel(ctx)
	c := cron.New(cron.WithLocation(asiaColomboLocation()))
	s.cronInst = c
	s.schedCtx = schedCtx
	s.schedCancel = cancel

	if settings, err := s.repo.GetSettings(ctx); err == nil && settings != nil {
		if err := s.reloadCronFromSettingsLocked(settings); err != nil {
			log.Printf("[WARN] Failed to schedule initial backup cron %q: %v", settings.CronExpr, err)
		}
	}

	c.Start()
	s.schedWG.Add(1)
	go func() {
		defer s.schedWG.Done()
		ticker := time.NewTicker(maintenanceTickerInterval)
		defer ticker.Stop()
		for {
			select {
			case <-schedCtx.Done():
				return
			case <-ticker.C:
				_, _, _ = s.SyncPendingOffsite(schedCtx)
				s.evaluateAndSendAlerts(schedCtx)
			}
		}
	}()
	return nil
}

// StopScheduler stops the cron runner and waits for background ticker goroutines to exit.
func (s *Service) StopScheduler() {
	s.cronMu.Lock()
	c := s.cronInst
	cancel := s.schedCancel
	s.cronInst = nil
	s.cronEntryID = 0
	s.schedCancel = nil
	s.schedCtx = nil
	s.cronMu.Unlock()

	if cancel != nil {
		cancel()
	}
	if c != nil {
		stopCtx := c.Stop()
		<-stopCtx.Done()
	}
	s.schedWG.Wait()
}

func (s *Service) reloadCronFromSettings(settings *BackupSettings) error {
	s.cronMu.Lock()
	defer s.cronMu.Unlock()
	return s.reloadCronFromSettingsLocked(settings)
}

func (s *Service) reloadCronFromSettingsLocked(settings *BackupSettings) error {
	if settings == nil {
		return nil
	}
	s.cronExpr = strings.TrimSpace(settings.CronExpr)
	s.cronEnabled = settings.ScheduleEnabled
	if s.cronInst == nil {
		return nil
	}
	if s.cronEntryID != 0 {
		s.cronInst.Remove(s.cronEntryID)
		s.cronEntryID = 0
	}
	if !settings.ScheduleEnabled || s.cronExpr == "" {
		return nil
	}
	entryID, err := s.cronInst.AddFunc(s.cronExpr, s.runScheduledBackup)
	if err != nil {
		return err
	}
	s.cronEntryID = entryID
	return nil
}

func (s *Service) runScheduledBackup() {
	s.cronMu.Lock()
	parent := s.schedCtx
	s.cronMu.Unlock()
	if parent == nil {
		parent = context.Background()
	}

	ctx, cancel := context.WithTimeout(parent, scheduledBackupTimeout)
	defer cancel()

	if _, err := s.CreateBackup(ctx, TriggerScheduled, nil, "scheduler"); err != nil {
		if !errors.Is(err, ErrBusy) {
			log.Printf("[WARN] Scheduled backup failed: %v", err)
		}
		return
	}
	if _, _, err := s.RunRetentionCleanup(ctx, nil, "scheduler"); err != nil && !errors.Is(err, ErrBusy) {
		log.Printf("[WARN] Scheduled retention cleanup failed: %v", err)
	}
	s.evaluateAndSendAlerts(ctx)
}

func (s *Service) evaluateAndSendAlerts(ctx context.Context) {
	settings, err := s.repo.GetSettings(ctx)
	if err != nil || settings == nil || !settings.AlertEmailEnabled {
		return
	}
	if s.notifier == nil || !s.notifier.IsConfigured() {
		return
	}
	report, err := s.GetSystemHealth(ctx)
	if err != nil || len(report.Warnings) == 0 {
		return
	}

	var top *HealthWarning
	for i := range report.Warnings {
		w := &report.Warnings[i]
		if w.Severity == "CRITICAL" {
			top = w
			break
		}
		if w.Severity == "WARNING" && top == nil {
			top = w
		}
	}
	if top == nil {
		return
	}
	s.sendThrottledAlert(ctx, top.Code, top.Title, top.Severity, top.Message)
}

func (s *Service) sendThrottledAlert(ctx context.Context, alertKey, title, severity, message string) {
	if s.notifier == nil || !s.notifier.IsConfigured() {
		return
	}
	settings, err := s.repo.GetSettings(ctx)
	if err != nil || settings == nil || !settings.AlertEmailEnabled {
		return
	}
	now := s.nowFn().UTC()
	if settings.LastAlertKey == alertKey && settings.LastAlertSentAt != nil && now.Sub(*settings.LastAlertSentAt) < alertThrottleWindow {
		return
	}
	if err := s.notifier.SendAlert(ctx, title, severity, message); err != nil {
		log.Printf("[WARN] Failed to dispatch alert %q: %v", alertKey, err)
		return
	}
	_ = s.repo.UpdateAlertState(ctx, alertKey, now)
}

func (s *Service) nextScheduledRun(expr string, now time.Time) *time.Time {
	s.cronMu.Lock()
	c := s.cronInst
	entryID := s.cronEntryID
	s.cronMu.Unlock()

	if c != nil && entryID != 0 {
		if entry := c.Entry(entryID); !entry.Next.IsZero() {
			t := entry.Next.In(asiaColomboLocation())
			return &t
		}
	}
	sched, err := standardCronParser.Parse(strings.TrimSpace(expr))
	if err != nil {
		return nil
	}
	next := sched.Next(now.In(asiaColomboLocation())).In(asiaColomboLocation())
	return &next
}

func (s *Service) acquireOpLock(ctx context.Context) (func(), error) {
	if !s.opMu.TryLock() {
		return nil, ErrBusy
	}
	unlockDB, acquired, err := s.repo.TryAdvisoryLock(ctx, backupAdvisoryLockKey)
	if err != nil {
		s.opMu.Unlock()
		return nil, err
	}
	if !acquired {
		s.opMu.Unlock()
		return nil, ErrBusy
	}
	var once sync.Once
	return func() {
		once.Do(func() {
			unlockDB()
			s.opMu.Unlock()
		})
	}, nil
}

func (s *Service) ensureDirs() (string, error) {
	backupDir := strings.TrimSpace(s.cfg.BackupLocalDir)
	if err := os.MkdirAll(backupDir, 0o700); err != nil {
		return "", fmt.Errorf("create backup directory: %w", err)
	}
	tmpDir := filepath.Join(backupDir, ".tmp")
	if err := os.MkdirAll(tmpDir, 0o700); err != nil {
		return "", fmt.Errorf("create backup temp directory: %w", err)
	}
	return tmpDir, nil
}

func (s *Service) decryptFileToPath(encPath, outPath string) (plainBytes int64, plainSHA string, err error) {
	src, err := os.Open(encPath)
	if err != nil {
		return 0, "", fmt.Errorf("open encrypted archive: %w", err)
	}
	defer src.Close()

	dst, err := os.OpenFile(outPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return 0, "", fmt.Errorf("open temp decrypted output: %w", err)
	}
	_, plainBytes, plainSHA, err = DecryptStream(src, dst, s.cfg.BackupEncryptionKey)
	if err != nil {
		_ = dst.Close()
		return 0, "", err
	}
	if err := dst.Sync(); err != nil {
		_ = dst.Close()
		return 0, "", err
	}
	if err := dst.Close(); err != nil {
		return 0, "", err
	}
	return plainBytes, plainSHA, nil
}

func (s *Service) materializeEncryptedFile(ctx context.Context, rec *BackupRecord, requireSidecar bool) (encPath string, cleanup func(), fetchedOffsite bool, err error) {
	noop := func() {}
	if rec.LocalPresent {
		p, pathErr := SafeJoinBackupDir(s.cfg.BackupLocalDir, rec.Filename)
		if pathErr != nil {
			return "", noop, false, pathErr
		}
		if _, statErr := os.Stat(p); statErr == nil {
			return p, noop, false, nil
		}
	}

	if rec.OffsiteStatus == OffsiteSynced && s.offsite != nil {
		tmpDir, err := s.ensureDirs()
		if err != nil {
			return "", noop, false, err
		}
		tmpFile, err := os.CreateTemp(tmpDir, "offsite-fetch-*.tmp")
		if err != nil {
			return "", noop, false, err
		}
		tmpPath := tmpFile.Name()
		sidecarTmpPath := tmpPath + ".meta.json"
		cleanupAll := func() {
			_ = os.Remove(tmpPath)
			_ = os.Remove(sidecarTmpPath)
		}
		if err := tmpFile.Chmod(0o600); err != nil {
			_ = tmpFile.Close()
			cleanupAll()
			return "", noop, false, err
		}
		key := rec.OffsiteKey
		if key == "" {
			key = rec.Filename
		}
		if err := s.offsite.GetObject(ctx, key, tmpFile); err != nil {
			_ = tmpFile.Close()
			cleanupAll()
			return "", noop, false, fmt.Errorf("download backup from off-site storage: %w", err)
		}
		if err := tmpFile.Close(); err != nil {
			cleanupAll()
			return "", noop, false, err
		}

		// Fetch sidecar manifest so off-site-only restores never bypass schema compatibility checks.
		sidecarFile, err := os.OpenFile(sidecarTmpPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
		if err != nil {
			cleanupAll()
			return "", noop, false, fmt.Errorf("create temp sidecar file for off-site download: %w", err)
		}
		sidecarErr := s.offsite.GetObject(ctx, key+".meta.json", sidecarFile)
		closeErr := sidecarFile.Close()
		if sidecarErr != nil || closeErr != nil {
			_ = os.Remove(sidecarTmpPath)
			if requireSidecar {
				cleanupAll()
				if sidecarErr != nil {
					return "", noop, false, fmt.Errorf("download backup sidecar metadata (.meta.json) from off-site storage: %w", sidecarErr)
				}
				return "", noop, false, fmt.Errorf("close temp sidecar file for off-site download: %w", closeErr)
			}
		}
		return tmpPath, cleanupAll, true, nil
	}

	return "", noop, false, ErrNotFound
}

func evaluateHealthWarnings(r *SystemHealthReport, s *BackupSettings) []HealthWarning {
	warnings := []HealthWarning{}
	if !r.DBConnected {
		warnings = append(warnings, HealthWarning{
			Code:     "db_disconnected",
			Severity: "CRITICAL",
			Title:    "Database Unreachable",
			Message:  "The portal cannot reach PostgreSQL right now.",
		})
	}
	if !r.EncryptionConfigured {
		warnings = append(warnings, HealthWarning{
			Code:     "encryption_missing",
			Severity: "CRITICAL",
			Title:    "Backup Encryption Key Missing",
			Message:  "BACKUP_ENCRYPTION_KEY is not configured; encrypted backups and restores are unavailable.",
		})
	}
	if !r.PGDumpAvailable || !r.PGRestoreAvailable {
		warnings = append(warnings, HealthWarning{
			Code:     "pg_tools_missing",
			Severity: "CRITICAL",
			Title:    "PostgreSQL Backup Tools Missing",
			Message:  "pg_dump or pg_restore is missing from the server PATH.",
		})
	}
	if r.DiskUsedPercent >= diskCriticalPercent {
		warnings = append(warnings, HealthWarning{
			Code:     "disk_critical",
			Severity: "CRITICAL",
			Title:    "Disk Space Critically Low",
			Message:  fmt.Sprintf("Backup storage volume is %.1f%% full.", r.DiskUsedPercent),
		})
	} else if r.DiskUsedPercent >= diskWarningPercent {
		warnings = append(warnings, HealthWarning{
			Code:     "disk_warning",
			Severity: "WARNING",
			Title:    "Disk Space Running Low",
			Message:  fmt.Sprintf("Backup storage volume is %.1f%% full.", r.DiskUsedPercent),
		})
	}
	if r.LocalVerifiedCount == 0 {
		warnings = append(warnings, HealthWarning{
			Code:     "no_local_backups",
			Severity: "CRITICAL",
			Title:    "No Local Verified Backups",
			Message:  "No verified backup archive is currently stored on local disk.",
		})
	}
	staleHours := defaultStaleAlertHours
	if s != nil && s.AlertStaleHours > 0 {
		staleHours = s.AlertStaleHours
	}
	if r.LastBackupAgeHours != nil && *r.LastBackupAgeHours > float64(staleHours) {
		warnings = append(warnings, HealthWarning{
			Code:     "backup_stale",
			Severity: "WARNING",
			Title:    "Backup Overdue",
			Message:  fmt.Sprintf("The latest verified backup is %.1f hours old (threshold: %d hours).", *r.LastBackupAgeHours, staleHours),
		})
	}
	if r.OffsiteFailedCount > 0 {
		warnings = append(warnings, HealthWarning{
			Code:     "offsite_failed",
			Severity: "WARNING",
			Title:    "Off-site Upload Failures",
			Message:  fmt.Sprintf("%d backup(s) failed off-site upload and need attention.", r.OffsiteFailedCount),
		})
	}
	if r.OffsitePendingCount > 0 {
		warnings = append(warnings, HealthWarning{
			Code:     "offsite_pending",
			Severity: "INFO",
			Title:    "Off-site Uploads Pending",
			Message:  fmt.Sprintf("%d backup(s) are queued for off-site upload.", r.OffsitePendingCount),
		})
	}
	if !r.OffsiteConfigured {
		warnings = append(warnings, HealthWarning{
			Code:     "offsite_unconfigured",
			Severity: "INFO",
			Title:    "Off-site Storage Not Configured",
			Message:  "Configure S3-compatible storage (such as Cloudflare R2) to keep disaster-recovery copies off-site.",
		})
	}
	if r.MaintenanceActive {
		warnings = append(warnings, HealthWarning{
			Code:     "maintenance_active",
			Severity: "WARNING",
			Title:    "Maintenance Mode Active",
			Message:  "A database restore is currently in progress.",
		})
	}
	return warnings
}

func overallHealthStatus(warnings []HealthWarning) string {
	status := "healthy"
	for _, w := range warnings {
		if w.Severity == "CRITICAL" {
			return "critical"
		}
		if w.Severity == "WARNING" {
			status = "warning"
		}
	}
	return status
}

func normalizeTriggerType(t string) string {
	switch strings.ToUpper(strings.TrimSpace(t)) {
	case TriggerScheduled:
		return TriggerScheduled
	case TriggerPreRestore:
		return TriggerPreRestore
	case TriggerPreDeploy:
		return TriggerPreDeploy
	case TriggerUploaded:
		return TriggerUploaded
	default:
		return TriggerManual
	}
}

func createTempPlaceholder(dir, pattern string) (string, error) {
	f, err := os.CreateTemp(dir, pattern)
	if err != nil {
		return "", err
	}
	path := f.Name()
	if err := f.Chmod(0o600); err != nil {
		_ = f.Close()
		_ = os.Remove(path)
		return "", err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(path)
		return "", err
	}
	return path, nil
}

func removeLocalArchiveAndSidecar(encPath string) error {
	if err := os.Remove(encPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("remove local backup archive: %w", err)
	}
	if err := os.Remove(encPath + ".meta.json"); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("remove local backup sidecar: %w", err)
	}
	return nil
}

func hasPGDumpMagic(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	var magic [len(pgDumpMagic)]byte
	n, err := io.ReadFull(f, magic[:])
	return err == nil && n == len(pgDumpMagic) && bytes.Equal(magic[:], []byte(pgDumpMagic))
}

func isForeignKeyViolation(err error) bool {
	if err == nil {
		return false
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23503" {
		return true
	}
	lower := strings.ToLower(err.Error())
	return strings.Contains(lower, "foreign key") || strings.Contains(lower, "23503")
}

func truncateError(msg string, maxLen int) string {
	if len(msg) <= maxLen {
		return msg
	}
	return msg[:maxLen]
}
