package backups

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/BalangodaUC/uspb_backend/internal/config"
	"github.com/BalangodaUC/uspb_backend/pkg/utils"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
)

// fakePGRunner implements PGRunner for deterministic unit tests.
type fakePGRunner struct {
	mu             sync.Mutex
	dumpDelay      time.Duration
	dumpPayload    []byte
	dumpErr        error
	verifyTables   int
	verifyErr      error
	restoreErr     error
	toolsDumpOK    bool
	toolsRestoreOK bool
	dumpCalls      int
	restoreCalls   int
	onDump         func(ctx context.Context, outFile string) error
	onRestore      func(ctx context.Context, archiveFile string) error
}

func newFakePGRunner() *fakePGRunner {
	return &fakePGRunner{
		dumpPayload:    []byte("PGDMP\x01\x0e\x00fake-custom-postgres-dump-payload"),
		verifyTables:   12,
		toolsDumpOK:    true,
		toolsRestoreOK: true,
	}
}

func (f *fakePGRunner) Dump(ctx context.Context, outFile string) error {
	f.mu.Lock()
	f.dumpCalls++
	delay := f.dumpDelay
	payload := append([]byte(nil), f.dumpPayload...)
	err := f.dumpErr
	hook := f.onDump
	f.mu.Unlock()

	if delay > 0 {
		select {
		case <-time.After(delay):
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	if hook != nil {
		return hook(ctx, outFile)
	}
	if err != nil {
		return err
	}
	return os.WriteFile(outFile, payload, 0o600)
}

func (f *fakePGRunner) VerifyArchive(_ context.Context, archiveFile string) (int, error) {
	f.mu.Lock()
	tables := f.verifyTables
	err := f.verifyErr
	f.mu.Unlock()
	if err != nil {
		return 0, err
	}
	data, rerr := os.ReadFile(archiveFile)
	if rerr != nil {
		return 0, rerr
	}
	if !bytes.HasPrefix(data, []byte("PGDMP")) {
		return 0, errors.New("pg_restore: input file does not appear to be a valid archive")
	}
	return tables, nil
}

func (f *fakePGRunner) Restore(ctx context.Context, archiveFile string) error {
	f.mu.Lock()
	f.restoreCalls++
	err := f.restoreErr
	hook := f.onRestore
	f.mu.Unlock()
	if hook != nil {
		return hook(ctx, archiveFile)
	}
	return err
}

func (f *fakePGRunner) ToolsAvailable() (bool, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.toolsDumpOK, f.toolsRestoreOK
}

// fakeOffsiteStore implements append-only OffsiteStore in memory.
type fakeOffsiteStore struct {
	mu       sync.Mutex
	objects  map[string][]byte
	failPut  atomic.Bool
	putCalls atomic.Int64
	prefix   string
}

func newFakeOffsiteStore() *fakeOffsiteStore {
	return &fakeOffsiteStore{
		objects: make(map[string][]byte),
		prefix:  "uspb-backups/",
	}
}

func (s *fakeOffsiteStore) PutObject(_ context.Context, key, _ string, body io.ReadSeeker, size int64) error {
	s.putCalls.Add(1)
	if s.failPut.Load() {
		return errors.New("simulated offsite network outage")
	}
	if _, err := body.Seek(0, io.SeekStart); err != nil {
		return err
	}
	data, err := io.ReadAll(body)
	if err != nil {
		return err
	}
	if int64(len(data)) != size {
		return errors.New("size mismatch")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	fullKey := key
	if s.prefix != "" && !strings.HasPrefix(fullKey, s.prefix) {
		fullKey = s.prefix + key
	}
	s.objects[fullKey] = data
	return nil
}

func (s *fakeOffsiteStore) GetObject(_ context.Context, key string, dst io.Writer) error {
	s.mu.Lock()
	fullKey := key
	if s.prefix != "" && !strings.HasPrefix(fullKey, s.prefix) {
		fullKey = s.prefix + key
	}
	data, ok := s.objects[fullKey]
	s.mu.Unlock()
	if !ok {
		return errors.New("object not found")
	}
	_, err := dst.Write(data)
	return err
}

func (s *fakeOffsiteStore) HeadObject(_ context.Context, key string) (int64, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	fullKey := key
	if s.prefix != "" && !strings.HasPrefix(fullKey, s.prefix) {
		fullKey = s.prefix + key
	}
	data, ok := s.objects[fullKey]
	if !ok {
		return 0, false, nil
	}
	return int64(len(data)), true, nil
}

func (s *fakeOffsiteStore) EndpointHost() string { return "r2.example.invalid" }
func (s *fakeOffsiteStore) Bucket() string       { return "uspb-test-bucket" }
func (s *fakeOffsiteStore) Prefix() string       { return s.prefix }

// fakeNotifier implements Notifier for tests.
type fakeNotifier struct {
	mu         sync.Mutex
	configured bool
	smtp       bool
	webhook    bool
	sent       []string
}

func (n *fakeNotifier) SendAlert(_ context.Context, title, severity, message string) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	if !n.configured {
		return nil
	}
	n.sent = append(n.sent, severity+":"+title+":"+message)
	return nil
}
func (n *fakeNotifier) IsConfigured() bool        { return n.configured }
func (n *fakeNotifier) IsSMTPConfigured() bool    { return n.smtp }
func (n *fakeNotifier) IsWebhookConfigured() bool { return n.webhook }

func newTestBackupService(t *testing.T, pg PGRunner, offsite OffsiteStore, notifier Notifier) (*Service, *MemoryRepository, *config.Config, int, string) {
	t.Helper()
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		t.Fatalf("rand key: %v", err)
	}
	tmpRoot := t.TempDir()
	backupDir := filepath.Join(tmpRoot, "backups")
	migrationsDir := filepath.Join(tmpRoot, "migrations")
	if err := os.MkdirAll(migrationsDir, 0o700); err != nil {
		t.Fatalf("mkdir migrations: %v", err)
	}
	for _, fname := range []string{
		"000001_init_schema.up.sql",
		"000002_auth_security_and_rls.up.sql",
		"000002_garbage_fee_schema.up.sql",
	} {
		if err := os.WriteFile(filepath.Join(migrationsDir, fname), []byte("SELECT 1;\n"), 0o600); err != nil {
			t.Fatalf("write migration %s: %v", fname, err)
		}
	}

	cfg := &config.Config{
		BackupLocalDir:       backupDir,
		BackupEncryptionKey:  key,
		BackupKeyFingerprint: KeyFingerprint(key),
		BackupMaxUploadMB:    10,
		MigrationsDir:        migrationsDir,
	}

	repo := NewMemoryRepository()
	adminID := 1
	password := "AdminSecret!2026"
	hash, err := utils.HashPassword(password)
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}
	repo.SetAdminPasswordHash(adminID, hash)
	repo.SetSchemaMigrations([]string{
		"000001_init_schema.up.sql",
		"000002_auth_security_and_rls.up.sql",
		"000002_garbage_fee_schema.up.sql",
	})

	svc := NewService(cfg, repo, pg, offsite, notifier)
	return svc, repo, cfg, adminID, password
}

func TestService_ConcurrentBackupReturnsBusy(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	pg := newFakePGRunner()
	pg.onDump = func(ctx context.Context, outFile string) error {
		close(started)
		<-release
		return os.WriteFile(outFile, pg.dumpPayload, 0o600)
	}

	svc, _, _, adminID, _ := newTestBackupService(t, pg, nil, nil)
	ctx := context.Background()

	var (
		rec1 *BackupRecord
		err1 error
		wg   sync.WaitGroup
	)
	wg.Add(1)
	go func() {
		defer wg.Done()
		rec1, err1 = svc.CreateBackup(ctx, TriggerManual, &adminID, "127.0.0.1")
	}()

	<-started
	_, err2 := svc.CreateBackup(ctx, TriggerManual, &adminID, "127.0.0.1")
	if !errors.Is(err2, ErrBusy) {
		close(release)
		wg.Wait()
		t.Fatalf("expected ErrBusy for concurrent backup, got %v", err2)
	}
	close(release)
	wg.Wait()

	if err1 != nil {
		t.Fatalf("first backup should succeed, got %v", err1)
	}
	if rec1 == nil || rec1.Status != StatusVerified {
		t.Fatalf("expected first backup VERIFIED, got %+v", rec1)
	}
}

func TestService_OffsiteOutageStillSucceedsLocally(t *testing.T) {
	pg := newFakePGRunner()
	store := newFakeOffsiteStore()
	store.failPut.Store(true)
	svc, repo, _, adminID, _ := newTestBackupService(t, pg, store, nil)
	ctx := context.Background()

	offsiteOn := true
	if _, err := svc.UpdateSettings(ctx, adminID, UpdateSettingsRequest{OffsiteEnabled: &offsiteOn}, "127.0.0.1"); err != nil {
		t.Fatalf("enable offsite: %v", err)
	}

	rec, err := svc.CreateBackup(ctx, TriggerManual, &adminID, "127.0.0.1")
	if err != nil {
		t.Fatalf("CreateBackup should succeed locally during offsite outage: %v", err)
	}
	if rec.Status != StatusVerified {
		t.Fatalf("expected status VERIFIED, got %s", rec.Status)
	}
	if rec.OffsiteStatus != OffsitePending {
		t.Fatalf("expected offsite_status PENDING on initial outage, got %s", rec.OffsiteStatus)
	}

	// Recover store and sync pending off-site backups.
	store.failPut.Store(false)
	synced, failed, err := svc.SyncPendingOffsite(ctx)
	if err != nil {
		t.Fatalf("SyncPendingOffsite failed: %v", err)
	}
	if synced != 1 || failed != 0 {
		t.Fatalf("expected synced=1 failed=0, got synced=%d failed=%d", synced, failed)
	}

	updated, err := repo.GetRecordByID(ctx, rec.ID)
	if err != nil {
		t.Fatalf("GetRecordByID failed: %v", err)
	}
	if updated.OffsiteStatus != OffsiteSynced {
		t.Fatalf("expected offsite_status SYNCED after retry, got %s", updated.OffsiteStatus)
	}
}

func TestService_RestoreGuardrails(t *testing.T) {
	pg := newFakePGRunner()
	svc, repo, cfg, adminID, password := newTestBackupService(t, pg, nil, nil)
	ctx := context.Background()

	// Create a valid baseline backup with current migrations.
	rec, err := svc.CreateBackup(ctx, TriggerManual, &adminID, "127.0.0.1")
	if err != nil {
		t.Fatalf("CreateBackup failed: %v", err)
	}
	encPath, err := SafeJoinBackupDir(cfg.BackupLocalDir, rec.Filename)
	if err != nil {
		t.Fatalf("SafeJoinBackupDir: %v", err)
	}

	// 1. Bad password -> ErrInvalidPassword.
	if _, _, err := svc.RestoreBackup(ctx, rec.ID, adminID, RestoreRequest{
		Password:            "wrong-password",
		Confirmation:        "RESTORE",
		AcknowledgeDowntime: true,
	}, "127.0.0.1"); !errors.Is(err, ErrInvalidPassword) {
		t.Fatalf("expected ErrInvalidPassword, got %v", err)
	}

	// 2. Wrong confirmation string or missing downtime ack -> ErrBadConfirmation.
	if _, _, err := svc.RestoreBackup(ctx, rec.ID, adminID, RestoreRequest{
		Password:            password,
		Confirmation:        "restore",
		AcknowledgeDowntime: true,
	}, "127.0.0.1"); !errors.Is(err, ErrBadConfirmation) {
		t.Fatalf("expected ErrBadConfirmation for lowercase confirmation, got %v", err)
	}
	if _, _, err := svc.RestoreBackup(ctx, rec.ID, adminID, RestoreRequest{
		Password:            password,
		Confirmation:        "RESTORE",
		AcknowledgeDowntime: false,
	}, "127.0.0.1"); !errors.Is(err, ErrBadConfirmation) {
		t.Fatalf("expected ErrBadConfirmation when downtime not acknowledged, got %v", err)
	}

	// 3. Newer snapshot schema -> ErrSchemaTooNew.
	meta, err := ReadSidecar(encPath)
	if err != nil {
		t.Fatalf("ReadSidecar: %v", err)
	}
	newerMeta := *meta
	newerMeta.AppliedMigrations = append(append([]string(nil), meta.AppliedMigrations...), "000099_future_schema.up.sql")
	if err := WriteSidecarAtomic(encPath, newerMeta); err != nil {
		t.Fatalf("WriteSidecarAtomic newer: %v", err)
	}
	if _, _, err := svc.RestoreBackup(ctx, rec.ID, adminID, RestoreRequest{
		Password:            password,
		Confirmation:        "RESTORE",
		AcknowledgeDowntime: true,
	}, "127.0.0.1"); !errors.Is(err, ErrSchemaTooNew) {
		t.Fatalf("expected ErrSchemaTooNew, got %v", err)
	}

	// 4. Older snapshot without upgrade_schema -> ErrSchemaUpgradeRequired.
	olderMeta := *meta
	olderMeta.AppliedMigrations = []string{
		"000001_init_schema.up.sql",
		"000002_auth_security_and_rls.up.sql",
	}
	if err := WriteSidecarAtomic(encPath, olderMeta); err != nil {
		t.Fatalf("WriteSidecarAtomic older: %v", err)
	}
	if _, _, err := svc.RestoreBackup(ctx, rec.ID, adminID, RestoreRequest{
		Password:            password,
		Confirmation:        "RESTORE",
		AcknowledgeDowntime: true,
		UpgradeSchema:       false,
	}, "127.0.0.1"); !errors.Is(err, ErrSchemaUpgradeRequired) {
		t.Fatalf("expected ErrSchemaUpgradeRequired, got %v", err)
	}

	// 5. Valid restore with upgrade_schema=true preserves live backup_settings,
	// creates PRE_RESTORE snapshot first, records pre_restore_backup_id in audit log,
	// runs forward migration, and reconciles disk sidecars.
	customCron := "15 4 * * *"
	customDaily := 21
	if _, err := svc.UpdateSettings(ctx, adminID, UpdateSettingsRequest{
		CronExpr:  &customCron,
		DailyKeep: &customDaily,
	}, "127.0.0.1"); err != nil {
		t.Fatalf("UpdateSettings live: %v", err)
	}

	var migratedFiles []string
	svc.migrateFn = func(_ context.Context, _ string, filenames []string) error {
		migratedFiles = append([]string(nil), filenames...)
		return nil
	}

	var preRestoreSeenInHook bool
	pg.onRestore = func(ctx context.Context, _ string) error {
		if !svc.IsMaintenanceActive() {
			return errors.New("expected maintenance mode active during pg_restore")
		}
		recs, err := repo.ListRecords(ctx, false)
		if err != nil {
			return err
		}
		for _, r := range recs {
			if r.TriggerType == TriggerPreRestore && r.Status == StatusVerified {
				preRestoreSeenInHook = true
			}
		}
		// Simulate snapshot overwrite: wipe backup_settings and backup_records.
		_ = repo.SaveSettingsExact(ctx, &BackupSettings{
			ID:              1,
			ScheduleEnabled: false,
			CronExpr:        "0 0 * * *",
			DailyKeep:       1,
			WeeklyKeep:      0,
			MonthlyKeep:     0,
			MinKeep:         1,
			AlertStaleHours: 26,
		})
		repo.mu.Lock()
		repo.records = make(map[uuid.UUID]BackupRecord)
		repo.byFilename = make(map[string]uuid.UUID)
		repo.mu.Unlock()
		return nil
	}

	restoredRec, _, err := svc.RestoreBackup(ctx, rec.ID, adminID, RestoreRequest{
		Password:            password,
		Confirmation:        "RESTORE",
		AcknowledgeDowntime: true,
		UpgradeSchema:       true,
	}, "127.0.0.1")
	if err != nil {
		t.Fatalf("valid RestoreBackup failed: %v", err)
	}
	if svc.IsMaintenanceActive() {
		t.Fatalf("maintenance mode must be cleared after RestoreBackup returns")
	}
	if !preRestoreSeenInHook {
		t.Fatalf("expected PRE_RESTORE verified backup to exist before pg_restore runs")
	}
	if len(migratedFiles) != 1 || migratedFiles[0] != "000002_garbage_fee_schema.up.sql" {
		t.Fatalf("expected forward migration [000002_garbage_fee_schema.up.sql], got %v", migratedFiles)
	}
	if restoredRec.Status != StatusRestored {
		t.Fatalf("expected restored record status RESTORED, got %s", restoredRec.Status)
	}

	// Verify live settings preserved.
	afterSettings, err := svc.GetSettings(ctx)
	if err != nil {
		t.Fatalf("GetSettings after restore: %v", err)
	}
	if afterSettings.CronExpr != "15 4 * * *" || afterSettings.DailyKeep != 21 || !afterSettings.ScheduleEnabled {
		t.Fatalf("live backup_settings were not preserved across restore: %+v", afterSettings)
	}

	// Verify sidecars were reconciled (original + PRE_RESTORE backup both present in repo).
	afterRecs, err := svc.ListBackups(ctx)
	if err != nil {
		t.Fatalf("ListBackups after restore: %v", err)
	}
	if len(afterRecs) < 2 {
		t.Fatalf("expected reconciled records >= 2 (original + PRE_RESTORE), got %d", len(afterRecs))
	}

	// Verify BACKUP_RESTORED audit log carries pre_restore_backup_id.
	var foundAudit bool
	for _, entry := range repo.AuditLogs() {
		if entry.Action == "BACKUP_RESTORED" {
			if preID, ok := entry.Meta["pre_restore_backup_id"].(string); ok && preID != "" {
				foundAudit = true
			}
		}
	}
	if !foundAudit {
		t.Fatalf("expected BACKUP_RESTORED audit entry with non-empty pre_restore_backup_id, logs=%+v", repo.AuditLogs())
	}

	// Ensure maintenance mode is also cleared when pg_restore fails.
	pg.onRestore = func(_ context.Context, _ string) error {
		return errors.New("simulated pg_restore failure")
	}
	if _, _, err := svc.RestoreBackup(ctx, rec.ID, adminID, RestoreRequest{
		Password:            password,
		Confirmation:        "RESTORE",
		AcknowledgeDowntime: true,
		UpgradeSchema:       true,
	}, "127.0.0.1"); err == nil {
		t.Fatalf("expected error on simulated pg_restore failure")
	}
	if svc.IsMaintenanceActive() {
		t.Fatalf("maintenance mode must be cleared even when pg_restore fails")
	}
}

func TestService_ManualDeleteRequiresPasswordAndKeepsOne(t *testing.T) {
	pg := newFakePGRunner()
	store := newFakeOffsiteStore()
	svc, repo, cfg, adminID, password := newTestBackupService(t, pg, store, nil)
	ctx := context.Background()

	offsiteOn := true
	if _, err := svc.UpdateSettings(ctx, adminID, UpdateSettingsRequest{OffsiteEnabled: &offsiteOn}, "127.0.0.1"); err != nil {
		t.Fatalf("enable offsite: %v", err)
	}

	rec1, err := svc.CreateBackup(ctx, TriggerManual, &adminID, "127.0.0.1")
	if err != nil {
		t.Fatalf("CreateBackup rec1: %v", err)
	}
	rec2, err := svc.CreateBackup(ctx, TriggerManual, &adminID, "127.0.0.1")
	if err != nil {
		t.Fatalf("CreateBackup rec2: %v", err)
	}
	if rec1.OffsiteStatus != OffsiteSynced || rec2.OffsiteStatus != OffsiteSynced {
		t.Fatalf("expected both backups synced offsite: %s, %s", rec1.OffsiteStatus, rec2.OffsiteStatus)
	}

	// Wrong password refused.
	if err := svc.DeleteLocalBackup(ctx, rec1.ID, adminID, DeleteRequest{Password: "bad"}, "127.0.0.1"); !errors.Is(err, ErrInvalidPassword) {
		t.Fatalf("expected ErrInvalidPassword, got %v", err)
	}

	// Delete rec1 removes only local file; offsite object and DB row remain.
	if err := svc.DeleteLocalBackup(ctx, rec1.ID, adminID, DeleteRequest{Password: password}, "127.0.0.1"); err != nil {
		t.Fatalf("DeleteLocalBackup rec1: %v", err)
	}
	rec1Path, _ := SafeJoinBackupDir(cfg.BackupLocalDir, rec1.Filename)
	if _, err := os.Stat(rec1Path); !os.IsNotExist(err) {
		t.Fatalf("expected local archive removed for rec1, stat err=%v", err)
	}
	if _, exists, _ := store.HeadObject(ctx, rec1.Filename); !exists {
		t.Fatalf("expected off-site object to remain untouched after local delete")
	}
	afterRec1, err := repo.GetRecordByID(ctx, rec1.ID)
	if err != nil {
		t.Fatalf("GetRecordByID rec1: %v", err)
	}
	if afterRec1.LocalPresent || afterRec1.DeletedAt != nil || afterRec1.OffsiteStatus != OffsiteSynced {
		t.Fatalf("expected synced record to stay listed with local_present=false: %+v", afterRec1)
	}

	// Deleting the last local verified backup must fail with ErrSafetyFloor.
	if err := svc.DeleteLocalBackup(ctx, rec2.ID, adminID, DeleteRequest{Password: password}, "127.0.0.1"); !errors.Is(err, ErrSafetyFloor) {
		t.Fatalf("expected ErrSafetyFloor for last local backup, got %v", err)
	}
}

func TestService_UploadRejectsCorruptFile(t *testing.T) {
	pg := newFakePGRunner()
	svc, repo, cfg, adminID, _ := newTestBackupService(t, pg, nil, nil)
	ctx := context.Background()

	// 1. Bad magic.
	bad := []byte("NOT-A-USPB-ENCRYPTED-BACKUP")
	if _, err := svc.SaveUploadedBackup(ctx, bytes.NewReader(bad), int64(len(bad)), adminID, "127.0.0.1"); err == nil {
		t.Fatalf("expected bad magic upload to be rejected")
	}

	// 2. Valid header, tampered ciphertext chunk.
	var encBuf bytes.Buffer
	if _, _, _, err := EncryptStream(bytes.NewReader(pg.dumpPayload), &encBuf, cfg.BackupEncryptionKey, 1024); err != nil {
		t.Fatalf("EncryptStream: %v", err)
	}
	tampered := encBuf.Bytes()
	tampered[len(tampered)-1] ^= 0xFF
	if _, err := svc.SaveUploadedBackup(ctx, bytes.NewReader(tampered), int64(len(tampered)), adminID, "127.0.0.1"); err == nil {
		t.Fatalf("expected tampered chunk upload to be rejected")
	}

	recs, err := repo.ListRecords(ctx, true)
	if err != nil {
		t.Fatalf("ListRecords: %v", err)
	}
	if len(recs) != 0 {
		t.Fatalf("expected 0 records after rejected uploads, got %d", len(recs))
	}
}

func TestService_SendTestAlertUnconfiguredReturnsError(t *testing.T) {
	pg := newFakePGRunner()
	unconf := &fakeNotifier{configured: false}
	svc, _, _, adminID, _ := newTestBackupService(t, pg, nil, unconf)
	ctx := context.Background()

	err := svc.SendTestAlert(ctx, adminID, "127.0.0.1")
	if !errors.Is(err, ErrNotConfigured) || !errors.Is(err, ErrNotifierNotConfigured) {
		t.Fatalf("expected ErrNotConfigured wrapping ErrNotifierNotConfigured, got %v", err)
	}

	svcNil, _, _, adminID2, _ := newTestBackupService(t, pg, nil, nil)
	if err := svcNil.SendTestAlert(ctx, adminID2, "127.0.0.1"); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("expected ErrNotConfigured for nil notifier, got %v", err)
	}
}

func TestService_OffsiteOnlyRestoreAndPreRestoreSkipsInlineUpload(t *testing.T) {
	pg := newFakePGRunner()
	store := newFakeOffsiteStore()
	svc, repo, cfg, adminID, password := newTestBackupService(t, pg, store, nil)
	ctx := context.Background()

	offsiteOn := true
	if _, err := svc.UpdateSettings(ctx, adminID, UpdateSettingsRequest{OffsiteEnabled: &offsiteOn}, "127.0.0.1"); err != nil {
		t.Fatalf("enable offsite: %v", err)
	}

	rec, err := svc.CreateBackup(ctx, TriggerManual, &adminID, "127.0.0.1")
	if err != nil {
		t.Fatalf("CreateBackup: %v", err)
	}
	if rec.OffsiteStatus != OffsiteSynced {
		t.Fatalf("expected SYNCED offsite backup, got %s", rec.OffsiteStatus)
	}

	// Remove local archive & sidecar so restore must fetch strictly from off-site storage.
	encPath, err := SafeJoinBackupDir(cfg.BackupLocalDir, rec.Filename)
	if err != nil {
		t.Fatalf("SafeJoinBackupDir: %v", err)
	}
	meta, err := ReadSidecar(encPath)
	if err != nil {
		t.Fatalf("ReadSidecar: %v", err)
	}
	if err := removeLocalArchiveAndSidecar(encPath); err != nil {
		t.Fatalf("removeLocalArchiveAndSidecar: %v", err)
	}
	if err := repo.MarkLocalDeleted(ctx, rec.ID, false); err != nil {
		t.Fatalf("MarkLocalDeleted: %v", err)
	}

	sidecarKey := rec.OffsiteKey + ".meta.json"
	putSidecar := func(m BackupSidecarMeta) {
		data, merr := json.Marshal(m)
		if merr != nil {
			t.Fatalf("marshal sidecar: %v", merr)
		}
		store.mu.Lock()
		store.objects[sidecarKey] = data
		store.mu.Unlock()
	}

	// 1. Missing off-site sidecar must fail closed.
	store.mu.Lock()
	delete(store.objects, sidecarKey)
	store.mu.Unlock()
	if _, _, err := svc.RestoreBackup(ctx, rec.ID, adminID, RestoreRequest{
		Password:            password,
		Confirmation:        "RESTORE",
		AcknowledgeDowntime: true,
	}, "127.0.0.1"); err == nil {
		t.Fatalf("expected missing off-site sidecar to fail closed")
	}

	// 2. Newer schema in off-site sidecar -> ErrSchemaTooNew.
	newer := *meta
	newer.AppliedMigrations = append(append([]string(nil), meta.AppliedMigrations...), "000099_future.up.sql")
	putSidecar(newer)
	if _, _, err := svc.RestoreBackup(ctx, rec.ID, adminID, RestoreRequest{
		Password:            password,
		Confirmation:        "RESTORE",
		AcknowledgeDowntime: true,
	}, "127.0.0.1"); !errors.Is(err, ErrSchemaTooNew) {
		t.Fatalf("expected ErrSchemaTooNew for off-site restore, got %v", err)
	}

	// 3. Empty applied_migrations in off-site sidecar -> ErrSchemaUpgradeRequired without UpgradeSchema.
	emptyMig := *meta
	emptyMig.AppliedMigrations = nil
	putSidecar(emptyMig)
	if _, _, err := svc.RestoreBackup(ctx, rec.ID, adminID, RestoreRequest{
		Password:            password,
		Confirmation:        "RESTORE",
		AcknowledgeDowntime: true,
		UpgradeSchema:       false,
	}, "127.0.0.1"); !errors.Is(err, ErrSchemaUpgradeRequired) {
		t.Fatalf("expected ErrSchemaUpgradeRequired for empty applied_migrations, got %v", err)
	}

	// 4. Older schema in off-site sidecar -> ErrSchemaUpgradeRequired without UpgradeSchema.
	older := *meta
	older.AppliedMigrations = []string{
		"000001_init_schema.up.sql",
		"000002_auth_security_and_rls.up.sql",
	}
	putSidecar(older)
	if _, _, err := svc.RestoreBackup(ctx, rec.ID, adminID, RestoreRequest{
		Password:            password,
		Confirmation:        "RESTORE",
		AcknowledgeDowntime: true,
		UpgradeSchema:       false,
	}, "127.0.0.1"); !errors.Is(err, ErrSchemaUpgradeRequired) {
		t.Fatalf("expected ErrSchemaUpgradeRequired for older off-site schema, got %v", err)
	}

	// 5. Valid off-site restore with UpgradeSchema=true:
	// - target is absent from DB after pg_restore (must be re-inserted cleanly as RESTORED)
	// - PRE_RESTORE snapshot skips inline S3 upload (zero PutObject calls, stays OffsitePending)
	svc.migrateFn = func(_ context.Context, _ string, _ []string) error { return nil }
	pg.onRestore = func(_ context.Context, _ string) error {
		repo.mu.Lock()
		repo.records = make(map[uuid.UUID]BackupRecord)
		repo.byFilename = make(map[string]uuid.UUID)
		repo.mu.Unlock()
		return nil
	}
	putsBefore := store.putCalls.Load()

	restoredRec, _, err := svc.RestoreBackup(ctx, rec.ID, adminID, RestoreRequest{
		Password:            password,
		Confirmation:        "RESTORE",
		AcknowledgeDowntime: true,
		UpgradeSchema:       true,
	}, "127.0.0.1")
	if err != nil {
		t.Fatalf("valid off-site-only restore failed: %v", err)
	}
	if store.putCalls.Load() != putsBefore {
		t.Fatalf("expected PRE_RESTORE to skip inline PutObject upload, putCalls before=%d after=%d", putsBefore, store.putCalls.Load())
	}
	if restoredRec.Status != StatusRestored {
		t.Fatalf("expected restored record Status=RESTORED, got %s", restoredRec.Status)
	}
	afterTarget, err := repo.GetRecordByID(ctx, rec.ID)
	if err != nil || afterTarget.Status != StatusRestored {
		t.Fatalf("expected target re-inserted in repo as RESTORED, got rec=%+v err=%v", afterTarget, err)
	}

	allRecs, err := svc.ListBackups(ctx)
	if err != nil {
		t.Fatalf("ListBackups: %v", err)
	}
	var foundPreRestorePending bool
	for _, r := range allRecs {
		if r.TriggerType == TriggerPreRestore && r.OffsiteStatus == OffsitePending {
			foundPreRestorePending = true
		}
	}
	if !foundPreRestorePending {
		t.Fatalf("expected PRE_RESTORE record to remain OffsitePending for background sync, recs=%+v", allRecs)
	}

	var foundAudit bool
	for _, entry := range repo.AuditLogs() {
		if entry.Action == "BACKUP_RESTORED" && entry.TargetID == rec.ID.String() {
			foundAudit = true
		}
	}
	if !foundAudit {
		t.Fatalf("expected BACKUP_RESTORED audit log entry")
	}
}

type fkSimRepo struct {
	*MemoryRepository
	failSettingsFKOnce bool
	failAuditFKOnce    bool
	failListMigrations error
	settingsUpdatedBys []*int
}

func (r *fkSimRepo) ListSchemaMigrations(ctx context.Context) ([]string, error) {
	if r.failListMigrations != nil {
		return nil, r.failListMigrations
	}
	return r.MemoryRepository.ListSchemaMigrations(ctx)
}

func (r *fkSimRepo) SaveSettingsExact(ctx context.Context, s *BackupSettings) error {
	r.settingsUpdatedBys = append(r.settingsUpdatedBys, cloneIntPtr(s.UpdatedBy))
	if r.failSettingsFKOnce && s.UpdatedBy != nil {
		r.failSettingsFKOnce = false
		return &pgconn.PgError{Code: "23503", Message: "insert or update on table backup_settings violates foreign key constraint"}
	}
	return r.MemoryRepository.SaveSettingsExact(ctx, s)
}

func (r *fkSimRepo) WriteAuditLog(ctx context.Context, actorID *int, action, targetID, ip string, meta map[string]any) error {
	if r.failAuditFKOnce && action == "BACKUP_RESTORED" && actorID != nil {
		r.failAuditFKOnce = false
		return &pgconn.PgError{Code: "23503", Message: "insert or update on table audit_logs violates foreign key constraint"}
	}
	return r.MemoryRepository.WriteAuditLog(ctx, actorID, action, targetID, ip, meta)
}

func TestService_RestoreFKRetries(t *testing.T) {
	pg := newFakePGRunner()
	svc, memRepo, _, adminID, password := newTestBackupService(t, pg, nil, nil)
	wrapped := &fkSimRepo{
		MemoryRepository:   memRepo,
		failSettingsFKOnce: true,
		failAuditFKOnce:    true,
	}
	svc.repo = wrapped
	ctx := context.Background()

	customCron := "45 3 * * *"
	if _, err := svc.UpdateSettings(ctx, adminID, UpdateSettingsRequest{CronExpr: &customCron}, "127.0.0.1"); err != nil {
		t.Fatalf("UpdateSettings: %v", err)
	}
	rec, err := svc.CreateBackup(ctx, TriggerManual, &adminID, "127.0.0.1")
	if err != nil {
		t.Fatalf("CreateBackup: %v", err)
	}

	if _, _, err := svc.RestoreBackup(ctx, rec.ID, adminID, RestoreRequest{
		Password:            password,
		Confirmation:        "RESTORE",
		AcknowledgeDowntime: true,
	}, "127.0.0.1"); err != nil {
		t.Fatalf("RestoreBackup with simulated FK 23503 should succeed via retry: %v", err)
	}

	if len(wrapped.settingsUpdatedBys) != 2 || wrapped.settingsUpdatedBys[0] == nil || wrapped.settingsUpdatedBys[1] != nil {
		t.Fatalf("expected SaveSettingsExact retry with UpdatedBy=nil, got calls=%+v", wrapped.settingsUpdatedBys)
	}
	afterSettings, err := svc.GetSettings(ctx)
	if err != nil || afterSettings.CronExpr != "45 3 * * *" || afterSettings.UpdatedBy != nil {
		t.Fatalf("expected live cron preserved with nil updated_by after FK retry, got %+v err=%v", afterSettings, err)
	}

	var foundAuditRetry bool
	for _, entry := range memRepo.AuditLogs() {
		if entry.Action == "BACKUP_RESTORED" && entry.ActorID == nil {
			if orig, ok := entry.Meta["original_actor_user_id"].(int); ok && orig == adminID {
				foundAuditRetry = true
			}
		}
	}
	if !foundAuditRetry {
		t.Fatalf("expected BACKUP_RESTORED audit retry with actorID=nil and original_actor_user_id=%d, logs=%+v", adminID, memRepo.AuditLogs())
	}
}

func TestService_CreateBackupPropagatesListSchemaMigrationsError(t *testing.T) {
	pg := newFakePGRunner()
	svc, memRepo, _, adminID, _ := newTestBackupService(t, pg, nil, nil)
	svc.repo = &fkSimRepo{
		MemoryRepository:   memRepo,
		failListMigrations: errors.New("permission denied for table schema_migrations"),
	}

	if _, err := svc.CreateBackup(context.Background(), TriggerManual, &adminID, "127.0.0.1"); err == nil {
		t.Fatalf("expected CreateBackup to propagate ListSchemaMigrations error")
	}
}

func TestService_SaveUploadedBackupChecksNilPG(t *testing.T) {
	svc, _, _, adminID, _ := newTestBackupService(t, nil, nil, nil)
	_, err := svc.SaveUploadedBackup(context.Background(), bytes.NewReader([]byte("x")), 1, adminID, "127.0.0.1")
	if !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("expected ErrNotConfigured when pg runner is nil, got %v", err)
	}
}

func TestService_DeleteLocalBackupUnsyncedSoftDeletes(t *testing.T) {
	pg := newFakePGRunner()
	svc, repo, cfg, adminID, password := newTestBackupService(t, pg, nil, nil)
	ctx := context.Background()

	rec1, err := svc.CreateBackup(ctx, TriggerManual, &adminID, "127.0.0.1")
	if err != nil {
		t.Fatalf("CreateBackup rec1: %v", err)
	}
	if _, err := svc.CreateBackup(ctx, TriggerManual, &adminID, "127.0.0.1"); err != nil {
		t.Fatalf("CreateBackup rec2: %v", err)
	}

	if err := svc.DeleteLocalBackup(ctx, rec1.ID, adminID, DeleteRequest{Password: password}, "127.0.0.1"); err != nil {
		t.Fatalf("DeleteLocalBackup unsynced rec1: %v", err)
	}
	rec1Path, _ := SafeJoinBackupDir(cfg.BackupLocalDir, rec1.Filename)
	if _, err := os.Stat(rec1Path); !os.IsNotExist(err) {
		t.Fatalf("expected local archive deleted, stat err=%v", err)
	}
	after, err := repo.GetRecordByID(ctx, rec1.ID)
	if err != nil {
		t.Fatalf("GetRecordByID: %v", err)
	}
	if after.LocalPresent || after.DeletedAt == nil {
		t.Fatalf("expected unsynced deleted record to be soft-deleted with local_present=false, got %+v", after)
	}
}

func TestService_VerifyPrepareDownloadRetentionAndTestAlert(t *testing.T) {
	pg := newFakePGRunner()
	notifier := &fakeNotifier{configured: true, webhook: true}
	svc, repo, cfg, adminID, password := newTestBackupService(t, pg, nil, notifier)
	ctx := context.Background()

	// Create 6 verified backups spaced across days, then verify, download, prune, and send test alert.
	base := time.Date(2026, 12, 20, 10, 0, 0, 0, asiaColomboLocation())
	var latest *BackupRecord
	for i := 0; i < 6; i++ {
		ts := base.Add(time.Duration(i) * 24 * time.Hour)
		svc.nowFn = func() time.Time { return ts }
		rec, err := svc.CreateBackup(ctx, TriggerManual, &adminID, "127.0.0.1")
		if err != nil {
			t.Fatalf("CreateBackup %d: %v", i, err)
		}
		latest = rec
	}

	// VerifyBackup success path.
	verified, err := svc.VerifyBackup(ctx, latest.ID, adminID, "127.0.0.1")
	if err != nil || verified.Status != StatusVerified {
		t.Fatalf("VerifyBackup failed: rec=%+v err=%v", verified, err)
	}

	// PrepareDownload encrypted & decrypted success paths.
	encPath, encName, encCT, encCleanup, err := svc.PrepareDownload(ctx, latest.ID, adminID, DownloadRequest{
		Password: password,
		Format:   "encrypted",
	}, "127.0.0.1")
	if err != nil {
		t.Fatalf("PrepareDownload encrypted: %v", err)
	}
	if encName != latest.Filename || encCT != "application/octet-stream" {
		t.Fatalf("unexpected encrypted download metadata: name=%q ct=%q", encName, encCT)
	}
	if _, err := os.Stat(encPath); err != nil {
		t.Fatalf("encrypted download file missing: %v", err)
	}
	encCleanup()

	decPath, decName, _, decCleanup, err := svc.PrepareDownload(ctx, latest.ID, adminID, DownloadRequest{
		Password: password,
		Format:   "decrypted",
	}, "127.0.0.1")
	if err != nil {
		t.Fatalf("PrepareDownload decrypted: %v", err)
	}
	if !strings.HasSuffix(decName, ".dump") {
		t.Fatalf("expected .dump filename for decrypted DB-only backup, got %q", decName)
	}
	decBytes, err := os.ReadFile(decPath)
	if err != nil || !bytes.Equal(decBytes, pg.dumpPayload) {
		t.Fatalf("decrypted download content mismatch: err=%v len=%d", err, len(decBytes))
	}
	decCleanup()
	if _, err := os.Stat(decPath); !os.IsNotExist(err) {
		t.Fatalf("expected temp decrypted file removed by cleanup, stat err=%v", err)
	}

	// RunRetentionCleanup success path: daily=1, weekly=0, monthly=0, min_keep=5 -> deletes oldest 1.
	daily, weekly, monthly, minKeep := 1, 0, 0, 5
	if _, err := svc.UpdateSettings(ctx, adminID, UpdateSettingsRequest{
		DailyKeep:   &daily,
		WeeklyKeep:  &weekly,
		MonthlyKeep: &monthly,
		MinKeep:     &minKeep,
	}, "127.0.0.1"); err != nil {
		t.Fatalf("UpdateSettings retention: %v", err)
	}
	deleted, skipped, err := svc.RunRetentionCleanup(ctx, &adminID, "127.0.0.1")
	if err != nil || skipped != "" || len(deleted) != 1 {
		t.Fatalf("expected 1 deleted backup from retention cleanup, deleted=%v skipped=%q err=%v", deleted, skipped, err)
	}
	deletedPath, _ := SafeJoinBackupDir(cfg.BackupLocalDir, deleted[0])
	if _, err := os.Stat(deletedPath); !os.IsNotExist(err) {
		t.Fatalf("expected pruned local file deleted, stat err=%v", err)
	}

	// SendTestAlert success path.
	if err := svc.SendTestAlert(ctx, adminID, "127.0.0.1"); err != nil {
		t.Fatalf("SendTestAlert: %v", err)
	}
	notifier.mu.Lock()
	sentCount := len(notifier.sent)
	notifier.mu.Unlock()
	if sentCount != 1 {
		t.Fatalf("expected 1 test alert dispatched, got %d", sentCount)
	}
	var foundTestAlertAudit bool
	for _, entry := range repo.AuditLogs() {
		if entry.Action == "BACKUP_TEST_ALERT_SENT" {
			foundTestAlertAudit = true
		}
	}
	if !foundTestAlertAudit {
		t.Fatalf("expected BACKUP_TEST_ALERT_SENT audit entry")
	}
}
