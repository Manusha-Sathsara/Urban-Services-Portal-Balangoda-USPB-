package backups

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/BalangodaUC/uspb_backend/pkg/utils"
	"github.com/google/uuid"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/jmoiron/sqlx"
)

func TestMemoryRepository_SettingsAndSingleton(t *testing.T) {
	ctx := context.Background()
	repo := NewMemoryRepository()

	s, err := repo.GetSettings(ctx)
	if err != nil {
		t.Fatalf("GetSettings default failed: %v", err)
	}
	if s.ID != 1 {
		t.Fatalf("expected singleton ID=1, got %d", s.ID)
	}
	if !s.ScheduleEnabled {
		t.Fatalf("expected schedule_enabled=true by default")
	}
	if s.CronExpr != "0 2 * * *" {
		t.Fatalf("expected cron_expr='0 2 * * *', got %q", s.CronExpr)
	}
	if s.DailyKeep != 14 || s.WeeklyKeep != 8 || s.MonthlyKeep != 12 || s.MinKeep != 5 || s.AlertStaleHours != 26 {
		t.Fatalf("unexpected default retention/alert values: %+v", s)
	}
	if s.OffsiteEnabled || s.AlertEmailEnabled {
		t.Fatalf("expected offsite and alert email disabled by default: %+v", s)
	}

	cronExpr := "30 3 * * *"
	daily := 21
	minKeep := 3
	offsite := true
	updated, err := repo.UpdateSettings(ctx, 7, UpdateSettingsRequest{
		CronExpr:       &cronExpr,
		DailyKeep:      &daily,
		MinKeep:        &minKeep,
		OffsiteEnabled: &offsite,
	})
	if err != nil {
		t.Fatalf("UpdateSettings failed: %v", err)
	}
	if updated.ID != 1 || updated.CronExpr != "30 3 * * *" || updated.DailyKeep != 21 || updated.MinKeep != 3 || !updated.OffsiteEnabled {
		t.Fatalf("unexpected updated settings: %+v", updated)
	}
	if updated.WeeklyKeep != 8 || updated.MonthlyKeep != 12 || updated.AlertStaleHours != 26 {
		t.Fatalf("unspecified fields should remain unchanged: %+v", updated)
	}
	if updated.UpdatedBy == nil || *updated.UpdatedBy != 7 {
		t.Fatalf("expected updated_by=7, got %v", updated.UpdatedBy)
	}

	// Returned copy must not mutate internal state.
	updated.CronExpr = "0 0 * * *"
	reloaded, err := repo.GetSettings(ctx)
	if err != nil {
		t.Fatalf("GetSettings reload failed: %v", err)
	}
	if reloaded.CronExpr != "30 3 * * *" {
		t.Fatalf("mutating returned pointer corrupted repository state: got %q", reloaded.CronExpr)
	}

	// SaveSettingsExact restores exact snapshot including alert state.
	alertTime := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	if err := repo.UpdateAlertState(ctx, "stale-backup", alertTime); err != nil {
		t.Fatalf("UpdateAlertState failed: %v", err)
	}
	exact := *reloaded
	exact.ID = 99 // singleton must always clamp to ID=1
	exact.CronExpr = "0 4 * * *"
	exact.LastAlertKey = "disk-high"
	exact.LastAlertSentAt = &alertTime
	if err := repo.SaveSettingsExact(ctx, &exact); err != nil {
		t.Fatalf("SaveSettingsExact failed: %v", err)
	}
	afterExact, err := repo.GetSettings(ctx)
	if err != nil {
		t.Fatalf("GetSettings after SaveSettingsExact failed: %v", err)
	}
	if afterExact.ID != 1 || afterExact.CronExpr != "0 4 * * *" || afterExact.LastAlertKey != "disk-high" {
		t.Fatalf("unexpected settings after SaveSettingsExact: %+v", afterExact)
	}
}

func TestMemoryRepository_RecordsLifecycle(t *testing.T) {
	ctx := context.Background()
	repo := NewMemoryRepository()

	now := time.Date(2026, 12, 6, 20, 0, 0, 0, time.UTC)
	id1 := uuid.New()
	id2 := uuid.New()
	rec1 := &BackupRecord{
		ID:            id1,
		Filename:      "uspb-backup-20261206-200000-aaaaaaaa.uspb.enc",
		TriggerType:   TriggerManual,
		Status:        StatusRunning,
		Encrypted:     true,
		LocalPresent:  true,
		OffsiteStatus: OffsiteDisabled,
		CreatedAt:     now,
	}
	if err := repo.CreateRecord(ctx, rec1); err != nil {
		t.Fatalf("CreateRecord rec1 failed: %v", err)
	}

	if count, err := repo.CountLocalVerified(ctx); err != nil || count != 0 {
		t.Fatalf("expected 0 local verified while RUNNING, got count=%d err=%v", count, err)
	}

	verifiedAt := now.Add(time.Minute)
	rec1.Status = StatusVerified
	rec1.PlainSizeBytes = 1024
	rec1.EncSizeBytes = 1100
	rec1.OffsiteStatus = OffsitePending
	rec1.VerifiedAt = &verifiedAt
	rec1.CompletedAt = &verifiedAt
	if err := repo.UpdateRecord(ctx, rec1); err != nil {
		t.Fatalf("UpdateRecord rec1 failed: %v", err)
	}

	got, err := repo.GetRecordByID(ctx, id1)
	if err != nil {
		t.Fatalf("GetRecordByID failed: %v", err)
	}
	if got.Status != StatusVerified || got.OffsiteStatus != OffsitePending {
		t.Fatalf("unexpected updated record: %+v", got)
	}

	// UpsertFromSidecar inserts missing record (simulating reconciliation after restore).
	rec2 := &BackupRecord{
		ID:            id2,
		Filename:      "uspb-backup-20261206-200500-bbbbbbbb.uspb.enc",
		TriggerType:   TriggerPreRestore,
		Status:        StatusVerified,
		Encrypted:     true,
		LocalPresent:  true,
		OffsiteStatus: OffsiteSynced,
		OffsiteKey:    "uspb-backups/uspb-backup-20261206-200500-bbbbbbbb.uspb.enc",
		VerifiedAt:    &verifiedAt,
		CreatedAt:     now.Add(5 * time.Minute),
	}
	if err := repo.UpsertFromSidecar(ctx, rec2); err != nil {
		t.Fatalf("UpsertFromSidecar insert failed: %v", err)
	}
	// UpsertFromSidecar on existing filename updates local_present & metadata while preserving SYNCED status.
	rec2Update := *rec2
	rec2Update.OffsiteStatus = OffsiteDisabled
	rec2Update.PGVersion = "18.0"
	rec2Update.LocalPresent = true
	if err := repo.UpsertFromSidecar(ctx, &rec2Update); err != nil {
		t.Fatalf("UpsertFromSidecar update failed: %v", err)
	}
	got2, err := repo.GetRecordByID(ctx, id2)
	if err != nil {
		t.Fatalf("GetRecordByID rec2 failed: %v", err)
	}
	if got2.PGVersion != "18.0" || got2.OffsiteStatus != OffsiteSynced {
		t.Fatalf("expected pg_version='18.0' and preserved SYNCED status, got %+v", got2)
	}

	if count, err := repo.CountLocalVerified(ctx); err != nil || count != 2 {
		t.Fatalf("expected 2 local verified records, got count=%d err=%v", count, err)
	}

	pending, err := repo.ListPendingOffsite(ctx, 10)
	if err != nil {
		t.Fatalf("ListPendingOffsite failed: %v", err)
	}
	if len(pending) != 1 || pending[0].ID != id1 {
		t.Fatalf("expected only rec1 pending offsite, got %+v", pending)
	}

	latest, err := repo.GetLatestVerified(ctx)
	if err != nil || latest == nil || latest.ID != id2 {
		t.Fatalf("expected latest verified rec2, got %+v err=%v", latest, err)
	}

	// Mark rec2 local deleted without soft-deleting the row (offsite copy remains).
	if err := repo.MarkLocalDeleted(ctx, id2, false); err != nil {
		t.Fatalf("MarkLocalDeleted rec2 failed: %v", err)
	}
	if count, err := repo.CountLocalVerified(ctx); err != nil || count != 1 {
		t.Fatalf("expected 1 local verified after rec2 local delete, got count=%d err=%v", count, err)
	}
	visible, err := repo.ListRecords(ctx, false)
	if err != nil || len(visible) != 2 {
		t.Fatalf("expected 2 visible rows when softDeleteRow=false, got len=%d err=%v", len(visible), err)
	}

	// Mark rec1 local deleted with soft delete.
	if err := repo.MarkLocalDeleted(ctx, id1, true); err != nil {
		t.Fatalf("MarkLocalDeleted rec1 failed: %v", err)
	}
	visible, err = repo.ListRecords(ctx, false)
	if err != nil || len(visible) != 1 {
		t.Fatalf("expected 1 visible row after soft delete, got len=%d err=%v", len(visible), err)
	}
	all, err := repo.ListRecords(ctx, true)
	if err != nil || len(all) != 2 {
		t.Fatalf("expected 2 total rows when includeDeleted=true, got len=%d err=%v", len(all), err)
	}

	// Missing record returns ErrNotFound.
	if _, err := repo.GetRecordByID(ctx, uuid.New()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound for unknown id, got %v", err)
	}

	// Admin password verification and audit log in memory repo.
	hash, err := utils.HashPassword("StrongPass!123")
	if err != nil {
		t.Fatalf("HashPassword failed: %v", err)
	}
	repo.SetAdminPasswordHash(1, hash)
	ok, err := repo.VerifyAdminPassword(ctx, 1, "StrongPass!123")
	if err != nil || !ok {
		t.Fatalf("expected valid admin password, got ok=%v err=%v", ok, err)
	}
	ok, err = repo.VerifyAdminPassword(ctx, 1, "WrongPass")
	if err != nil || ok {
		t.Fatalf("expected invalid admin password rejected, got ok=%v err=%v", ok, err)
	}

	adminID := 1
	if err := repo.WriteAuditLog(ctx, &adminID, "BACKUP_CREATED", id1.String(), "127.0.0.1", map[string]any{"trigger": "MANUAL"}); err != nil {
		t.Fatalf("WriteAuditLog failed: %v", err)
	}
	if len(repo.AuditLogs()) != 1 {
		t.Fatalf("expected 1 audit log entry, got %d", len(repo.AuditLogs()))
	}
}

func TestPostgresRepository_TryAdvisoryLock(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping PostgreSQL advisory lock integration test")
	}

	db, err := sqlx.Connect("pgx", dsn)
	if err != nil {
		t.Fatalf("connect TEST_DATABASE_URL: %v", err)
	}
	defer db.Close()

	repo := NewPostgresRepository(db)
	ctx := context.Background()
	const testKey int64 = 88421999

	unlock1, acquired1, err := repo.TryAdvisoryLock(ctx, testKey)
	if err != nil {
		t.Fatalf("first TryAdvisoryLock error: %v", err)
	}
	if !acquired1 {
		t.Fatalf("expected first lock acquisition to succeed")
	}
	defer unlock1()

	unlock2, acquired2, err := repo.TryAdvisoryLock(ctx, testKey)
	if err != nil {
		t.Fatalf("second TryAdvisoryLock error: %v", err)
	}
	if acquired2 {
		unlock2()
		t.Fatalf("expected second lock acquisition to return acquired=false while held")
	}

	unlock1()

	unlock3, acquired3, err := repo.TryAdvisoryLock(ctx, testKey)
	if err != nil {
		t.Fatalf("third TryAdvisoryLock error: %v", err)
	}
	if !acquired3 {
		t.Fatalf("expected lock acquisition after unlock to succeed")
	}
	unlock3()
}

type stubLockConnector struct {
	unlockVal   bool
	unlockErr   error
	closedCount atomic.Int32
	connIDSeq   atomic.Int32
}

func (c *stubLockConnector) Connect(context.Context) (driver.Conn, error) {
	return &stubLockConn{connector: c, id: c.connIDSeq.Add(1)}, nil
}

func (c *stubLockConnector) Driver() driver.Driver { return nil }

type stubLockConn struct {
	connector *stubLockConnector
	id        int32
}

func (c *stubLockConn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("not implemented")
}
func (c *stubLockConn) Begin() (driver.Tx, error) { return nil, errors.New("not implemented") }
func (c *stubLockConn) Close() error {
	c.connector.closedCount.Add(1)
	return nil
}

func (c *stubLockConn) QueryContext(_ context.Context, query string, _ []driver.NamedValue) (driver.Rows, error) {
	switch {
	case strings.Contains(query, "pg_try_advisory_lock"):
		return &stubBoolRows{val: true}, nil
	case strings.Contains(query, "pg_advisory_unlock"):
		if c.connector.unlockErr != nil {
			return nil, c.connector.unlockErr
		}
		return &stubBoolRows{val: c.connector.unlockVal}, nil
	default:
		return nil, errors.New("unexpected query: " + query)
	}
}

type stubBoolRows struct {
	val  bool
	done bool
}

func (r *stubBoolRows) Columns() []string { return []string{"result"} }
func (r *stubBoolRows) Close() error      { return nil }
func (r *stubBoolRows) Next(dest []driver.Value) error {
	if r.done {
		return io.EOF
	}
	r.done = true
	dest[0] = r.val
	return nil
}

func TestPostgresRepository_TryAdvisoryLock_DropsConnOnUnlockFailure(t *testing.T) {
	tests := []struct {
		name       string
		unlockVal  bool
		unlockErr  error
		wantClosed int32
	}{
		{name: "unlock succeeds keeps pooled conn", unlockVal: true, wantClosed: 0},
		{name: "unlock error drops pooled conn", unlockErr: errors.New("transient timeout"), wantClosed: 1},
		{name: "unlock false drops pooled conn", unlockVal: false, wantClosed: 1},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			connector := &stubLockConnector{unlockVal: tc.unlockVal, unlockErr: tc.unlockErr}
			sqlDB := sql.OpenDB(connector)
			sqlDB.SetMaxOpenConns(1)
			sqlDB.SetMaxIdleConns(1)
			defer sqlDB.Close()

			repo := NewPostgresRepository(sqlx.NewDb(sqlDB, "pgx"))
			unlock, acquired, err := repo.TryAdvisoryLock(context.Background(), 88421001)
			if err != nil {
				t.Fatalf("TryAdvisoryLock failed: %v", err)
			}
			if !acquired {
				t.Fatalf("expected acquired=true")
			}

			unlock()
			// Calling unlock twice must be a no-op.
			unlock()

			if got := connector.closedCount.Load(); got != tc.wantClosed {
				t.Fatalf("closed driver conns = %d, want %d", got, tc.wantClosed)
			}
		})
	}
}
