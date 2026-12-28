package backups

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/BalangodaUC/uspb_backend/internal/modules/auth"
	"github.com/BalangodaUC/uspb_backend/pkg/database"
	"github.com/BalangodaUC/uspb_backend/pkg/utils"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
)

// ErrNotFound is returned when a requested backup record does not exist.
var ErrNotFound = errors.New("backup record not found")

const backupRecordColumns = `
	id, filename, trigger_type, status, encrypted, key_fingerprint,
	plain_size_bytes, enc_size_bytes,
	TRIM(plain_sha256) AS plain_sha256,
	TRIM(enc_sha256) AS enc_sha256,
	includes_files, pg_version, schema_table_count, local_present,
	offsite_status, offsite_key, offsite_attempts, last_error,
	verified_at, created_by, created_at, completed_at, deleted_at
`

// Repository defines persistence, advisory locking, audit logging, and health queries for backups.
type Repository interface {
	GetSettings(ctx context.Context) (*BackupSettings, error)
	UpdateSettings(ctx context.Context, actorID int, req UpdateSettingsRequest) (*BackupSettings, error)
	SaveSettingsExact(ctx context.Context, s *BackupSettings) error
	UpdateAlertState(ctx context.Context, alertKey string, sentAt time.Time) error
	CreateRecord(ctx context.Context, rec *BackupRecord) error
	UpdateRecord(ctx context.Context, rec *BackupRecord) error
	UpsertFromSidecar(ctx context.Context, rec *BackupRecord) error
	GetRecordByID(ctx context.Context, id uuid.UUID) (*BackupRecord, error)
	ListRecords(ctx context.Context, includeDeleted bool) ([]BackupRecord, error)
	ListPendingOffsite(ctx context.Context, limit int) ([]BackupRecord, error)
	MarkLocalDeleted(ctx context.Context, id uuid.UUID, softDeleteRow bool) error
	// GetLatestVerified returns (nil, nil) when no verified backup record exists yet.
	GetLatestVerified(ctx context.Context) (*BackupRecord, error)
	CountLocalVerified(ctx context.Context) (int, error)
	ListSchemaMigrations(ctx context.Context) ([]string, error)
	TryAdvisoryLock(ctx context.Context, key int64) (unlock func(), acquired bool, err error)
	WriteAuditLog(ctx context.Context, actorID *int, action, targetID, ip string, meta map[string]any) error
	VerifyAdminPassword(ctx context.Context, adminID int, password string) (bool, error)
	PingLatency(ctx context.Context) (time.Duration, error)
	PGVersion(ctx context.Context) (string, error)
	TableCount(ctx context.Context) (int, error)
}

// PostgresRepository implements Repository using PostgreSQL with ADMIN RLS context.
type PostgresRepository struct {
	db *sqlx.DB
}

func NewPostgresRepository(db *sqlx.DB) *PostgresRepository {
	return &PostgresRepository{db: db}
}

func (r *PostgresRepository) GetSettings(ctx context.Context) (*BackupSettings, error) {
	var s BackupSettings
	err := database.WithRLS(ctx, r.db, database.RLSContext{Role: auth.RoleAdmin}, func(tx *sqlx.Tx) error {
		return tx.GetContext(ctx, &s, `
			SELECT id, schedule_enabled, cron_expr, daily_keep, weekly_keep, monthly_keep,
			       min_keep, offsite_enabled, alert_email_enabled, alert_stale_hours,
			       last_alert_sent_at, last_alert_key, updated_by, updated_at
			FROM backup_settings
			WHERE id = 1
		`)
	})
	if err != nil {
		return nil, fmt.Errorf("get backup settings: %w", err)
	}
	return &s, nil
}

func (r *PostgresRepository) UpdateSettings(ctx context.Context, actorID int, req UpdateSettingsRequest) (*BackupSettings, error) {
	var updatedBy *int
	if actorID > 0 {
		updatedBy = &actorID
	}

	var s BackupSettings
	err := database.WithRLS(ctx, r.db, database.RLSContext{UserID: actorID, Role: auth.RoleAdmin}, func(tx *sqlx.Tx) error {
		return tx.GetContext(ctx, &s, `
			UPDATE backup_settings
			SET schedule_enabled = COALESCE($1, schedule_enabled),
			    cron_expr = COALESCE($2, cron_expr),
			    daily_keep = COALESCE($3, daily_keep),
			    weekly_keep = COALESCE($4, weekly_keep),
			    monthly_keep = COALESCE($5, monthly_keep),
			    min_keep = COALESCE($6, min_keep),
			    offsite_enabled = COALESCE($7, offsite_enabled),
			    alert_email_enabled = COALESCE($8, alert_email_enabled),
			    alert_stale_hours = COALESCE($9, alert_stale_hours),
			    updated_by = $10,
			    updated_at = NOW()
			WHERE id = 1
			RETURNING id, schedule_enabled, cron_expr, daily_keep, weekly_keep, monthly_keep,
			          min_keep, offsite_enabled, alert_email_enabled, alert_stale_hours,
			          last_alert_sent_at, last_alert_key, updated_by, updated_at
		`, req.ScheduleEnabled, req.CronExpr, req.DailyKeep, req.WeeklyKeep, req.MonthlyKeep,
			req.MinKeep, req.OffsiteEnabled, req.AlertEmailEnabled, req.AlertStaleHours, updatedBy)
	})
	if err != nil {
		return nil, fmt.Errorf("update backup settings: %w", err)
	}
	return &s, nil
}

func (r *PostgresRepository) SaveSettingsExact(ctx context.Context, s *BackupSettings) error {
	if s == nil {
		return errors.New("backup settings cannot be nil")
	}
	updatedAt := s.UpdatedAt
	if updatedAt.IsZero() {
		updatedAt = time.Now().UTC()
	}

	return database.WithRLS(ctx, r.db, database.RLSContext{UserID: derefInt(s.UpdatedBy), Role: auth.RoleAdmin}, func(tx *sqlx.Tx) error {
		_, err := tx.ExecContext(ctx, `
			INSERT INTO backup_settings (
				id, schedule_enabled, cron_expr, daily_keep, weekly_keep, monthly_keep,
				min_keep, offsite_enabled, alert_email_enabled, alert_stale_hours,
				last_alert_sent_at, last_alert_key, updated_by, updated_at
			) VALUES (1, $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
			ON CONFLICT (id) DO UPDATE SET
				schedule_enabled = EXCLUDED.schedule_enabled,
				cron_expr = EXCLUDED.cron_expr,
				daily_keep = EXCLUDED.daily_keep,
				weekly_keep = EXCLUDED.weekly_keep,
				monthly_keep = EXCLUDED.monthly_keep,
				min_keep = EXCLUDED.min_keep,
				offsite_enabled = EXCLUDED.offsite_enabled,
				alert_email_enabled = EXCLUDED.alert_email_enabled,
				alert_stale_hours = EXCLUDED.alert_stale_hours,
				last_alert_sent_at = EXCLUDED.last_alert_sent_at,
				last_alert_key = EXCLUDED.last_alert_key,
				updated_by = EXCLUDED.updated_by,
				updated_at = EXCLUDED.updated_at
		`, s.ScheduleEnabled, s.CronExpr, s.DailyKeep, s.WeeklyKeep, s.MonthlyKeep,
			s.MinKeep, s.OffsiteEnabled, s.AlertEmailEnabled, s.AlertStaleHours,
			s.LastAlertSentAt, s.LastAlertKey, s.UpdatedBy, updatedAt)
		if err != nil {
			return fmt.Errorf("save backup settings exact: %w", err)
		}
		return nil
	})
}

func (r *PostgresRepository) UpdateAlertState(ctx context.Context, alertKey string, sentAt time.Time) error {
	return database.WithRLS(ctx, r.db, database.RLSContext{Role: auth.RoleAdmin}, func(tx *sqlx.Tx) error {
		_, err := tx.ExecContext(ctx, `
			UPDATE backup_settings
			SET last_alert_key = $1, last_alert_sent_at = $2
			WHERE id = 1
		`, alertKey, sentAt)
		if err != nil {
			return fmt.Errorf("update alert state: %w", err)
		}
		return nil
	})
}

func (r *PostgresRepository) CreateRecord(ctx context.Context, rec *BackupRecord) error {
	if rec.ID == uuid.Nil {
		rec.ID = uuid.New()
	}
	if rec.CreatedAt.IsZero() {
		rec.CreatedAt = time.Now().UTC()
	}
	return database.WithRLS(ctx, r.db, database.RLSContext{UserID: derefInt(rec.CreatedBy), Role: auth.RoleAdmin}, func(tx *sqlx.Tx) error {
		_, err := tx.ExecContext(ctx, `
			INSERT INTO backup_records (
				id, filename, trigger_type, status, encrypted, key_fingerprint,
				plain_size_bytes, enc_size_bytes, plain_sha256, enc_sha256,
				includes_files, pg_version, schema_table_count, local_present,
				offsite_status, offsite_key, offsite_attempts, last_error,
				verified_at, created_by, created_at, completed_at, deleted_at
			) VALUES (
				$1, $2, $3, $4, $5, $6,
				$7, $8, $9, $10,
				$11, $12, $13, $14,
				$15, $16, $17, $18,
				$19, $20, $21, $22, $23
			)
		`, rec.ID, rec.Filename, rec.TriggerType, rec.Status, rec.Encrypted, rec.KeyFingerprint,
			rec.PlainSizeBytes, rec.EncSizeBytes, rec.PlainSHA256, rec.EncSHA256,
			rec.IncludesFiles, rec.PGVersion, rec.SchemaTableCount, rec.LocalPresent,
			rec.OffsiteStatus, rec.OffsiteKey, rec.OffsiteAttempts, rec.LastError,
			rec.VerifiedAt, rec.CreatedBy, rec.CreatedAt, rec.CompletedAt, rec.DeletedAt)
		if err != nil {
			return fmt.Errorf("create backup record: %w", err)
		}
		return nil
	})
}

func (r *PostgresRepository) UpdateRecord(ctx context.Context, rec *BackupRecord) error {
	return database.WithRLS(ctx, r.db, database.RLSContext{Role: auth.RoleAdmin}, func(tx *sqlx.Tx) error {
		res, err := tx.ExecContext(ctx, `
			UPDATE backup_records
			SET trigger_type = $2,
			    status = $3,
			    encrypted = $4,
			    key_fingerprint = $5,
			    plain_size_bytes = $6,
			    enc_size_bytes = $7,
			    plain_sha256 = $8,
			    enc_sha256 = $9,
			    includes_files = $10,
			    pg_version = $11,
			    schema_table_count = $12,
			    local_present = $13,
			    offsite_status = $14,
			    offsite_key = $15,
			    offsite_attempts = $16,
			    last_error = $17,
			    verified_at = $18,
			    completed_at = $19,
			    deleted_at = $20
			WHERE id = $1
		`, rec.ID, rec.TriggerType, rec.Status, rec.Encrypted, rec.KeyFingerprint,
			rec.PlainSizeBytes, rec.EncSizeBytes, rec.PlainSHA256, rec.EncSHA256,
			rec.IncludesFiles, rec.PGVersion, rec.SchemaTableCount, rec.LocalPresent,
			rec.OffsiteStatus, rec.OffsiteKey, rec.OffsiteAttempts, rec.LastError,
			rec.VerifiedAt, rec.CompletedAt, rec.DeletedAt)
		if err != nil {
			return fmt.Errorf("update backup record: %w", err)
		}
		rows, err := res.RowsAffected()
		if err != nil {
			return fmt.Errorf("update backup record rows affected: %w", err)
		}
		if rows == 0 {
			return ErrNotFound
		}
		return nil
	})
}

func (r *PostgresRepository) UpsertFromSidecar(ctx context.Context, rec *BackupRecord) error {
	if rec.ID == uuid.Nil {
		rec.ID = uuid.New()
	}
	if rec.CreatedAt.IsZero() {
		rec.CreatedAt = time.Now().UTC()
	}
	return database.WithRLS(ctx, r.db, database.RLSContext{Role: auth.RoleAdmin}, func(tx *sqlx.Tx) error {
		_, err := tx.ExecContext(ctx, `
			INSERT INTO backup_records (
				id, filename, trigger_type, status, encrypted, key_fingerprint,
				plain_size_bytes, enc_size_bytes, plain_sha256, enc_sha256,
				includes_files, pg_version, schema_table_count, local_present,
				offsite_status, offsite_key, offsite_attempts, last_error,
				verified_at, created_by, created_at, completed_at, deleted_at
			) VALUES (
				$1, $2, $3, $4, $5, $6,
				$7, $8, $9, $10,
				$11, $12, $13, $14,
				$15, $16, $17, $18,
				$19, $20, $21, $22, $23
			)
			ON CONFLICT (filename) DO UPDATE SET
				status = CASE WHEN backup_records.status = 'RUNNING' THEN EXCLUDED.status ELSE backup_records.status END,
				encrypted = EXCLUDED.encrypted,
				key_fingerprint = EXCLUDED.key_fingerprint,
				plain_size_bytes = EXCLUDED.plain_size_bytes,
				enc_size_bytes = EXCLUDED.enc_size_bytes,
				plain_sha256 = EXCLUDED.plain_sha256,
				enc_sha256 = EXCLUDED.enc_sha256,
				includes_files = EXCLUDED.includes_files,
				pg_version = EXCLUDED.pg_version,
				schema_table_count = EXCLUDED.schema_table_count,
				local_present = EXCLUDED.local_present,
				offsite_status = CASE
					WHEN backup_records.offsite_status IN ('SYNCED', 'DELETED') THEN backup_records.offsite_status
					WHEN EXCLUDED.offsite_status = 'SYNCED' THEN EXCLUDED.offsite_status
					ELSE backup_records.offsite_status
				END,
				offsite_key = CASE WHEN backup_records.offsite_key <> '' THEN backup_records.offsite_key ELSE EXCLUDED.offsite_key END,
				verified_at = COALESCE(backup_records.verified_at, EXCLUDED.verified_at),
				completed_at = COALESCE(backup_records.completed_at, EXCLUDED.completed_at),
				deleted_at = NULL
		`, rec.ID, rec.Filename, rec.TriggerType, rec.Status, rec.Encrypted, rec.KeyFingerprint,
			rec.PlainSizeBytes, rec.EncSizeBytes, rec.PlainSHA256, rec.EncSHA256,
			rec.IncludesFiles, rec.PGVersion, rec.SchemaTableCount, rec.LocalPresent,
			rec.OffsiteStatus, rec.OffsiteKey, rec.OffsiteAttempts, rec.LastError,
			rec.VerifiedAt, rec.CreatedBy, rec.CreatedAt, rec.CompletedAt, rec.DeletedAt)
		if err != nil {
			return fmt.Errorf("upsert backup record from sidecar: %w", err)
		}
		return nil
	})
}

func (r *PostgresRepository) GetRecordByID(ctx context.Context, id uuid.UUID) (*BackupRecord, error) {
	var rec BackupRecord
	err := database.WithRLS(ctx, r.db, database.RLSContext{Role: auth.RoleAdmin}, func(tx *sqlx.Tx) error {
		return tx.GetContext(ctx, &rec, `SELECT `+backupRecordColumns+` FROM backup_records WHERE id = $1`, id)
	})
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get backup record by id: %w", err)
	}
	return &rec, nil
}

func (r *PostgresRepository) ListRecords(ctx context.Context, includeDeleted bool) ([]BackupRecord, error) {
	var records []BackupRecord
	err := database.WithRLS(ctx, r.db, database.RLSContext{Role: auth.RoleAdmin}, func(tx *sqlx.Tx) error {
		return tx.SelectContext(ctx, &records, `
			SELECT `+backupRecordColumns+`
			FROM backup_records
			WHERE ($1 OR deleted_at IS NULL)
			ORDER BY created_at DESC
		`, includeDeleted)
	})
	if err != nil {
		return nil, fmt.Errorf("list backup records: %w", err)
	}
	if records == nil {
		records = []BackupRecord{}
	}
	return records, nil
}

func (r *PostgresRepository) ListPendingOffsite(ctx context.Context, limit int) ([]BackupRecord, error) {
	if limit <= 0 {
		limit = 20
	}
	var records []BackupRecord
	err := database.WithRLS(ctx, r.db, database.RLSContext{Role: auth.RoleAdmin}, func(tx *sqlx.Tx) error {
		return tx.SelectContext(ctx, &records, `
			SELECT `+backupRecordColumns+`
			FROM backup_records
			WHERE status IN ('VERIFIED', 'RESTORED')
			  AND local_present = TRUE
			  AND deleted_at IS NULL
			  AND offsite_status IN ('PENDING', 'FAILED')
			ORDER BY created_at ASC
			LIMIT $1
		`, limit)
	})
	if err != nil {
		return nil, fmt.Errorf("list pending offsite backups: %w", err)
	}
	if records == nil {
		records = []BackupRecord{}
	}
	return records, nil
}

func (r *PostgresRepository) MarkLocalDeleted(ctx context.Context, id uuid.UUID, softDeleteRow bool) error {
	return database.WithRLS(ctx, r.db, database.RLSContext{Role: auth.RoleAdmin}, func(tx *sqlx.Tx) error {
		var (
			res sql.Result
			err error
		)
		if softDeleteRow {
			res, err = tx.ExecContext(ctx, `
				UPDATE backup_records
				SET local_present = FALSE, deleted_at = NOW()
				WHERE id = $1
			`, id)
		} else {
			res, err = tx.ExecContext(ctx, `
				UPDATE backup_records
				SET local_present = FALSE
				WHERE id = $1
			`, id)
		}
		if err != nil {
			return fmt.Errorf("mark backup local deleted: %w", err)
		}
		rows, err := res.RowsAffected()
		if err != nil {
			return fmt.Errorf("mark backup local deleted rows affected: %w", err)
		}
		if rows == 0 {
			return ErrNotFound
		}
		return nil
	})
}

func (r *PostgresRepository) GetLatestVerified(ctx context.Context) (*BackupRecord, error) {
	var rec BackupRecord
	err := database.WithRLS(ctx, r.db, database.RLSContext{Role: auth.RoleAdmin}, func(tx *sqlx.Tx) error {
		return tx.GetContext(ctx, &rec, `
			SELECT `+backupRecordColumns+`
			FROM backup_records
			WHERE status IN ('VERIFIED', 'RESTORED')
			  AND deleted_at IS NULL
			ORDER BY created_at DESC
			LIMIT 1
		`)
	})
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get latest verified backup: %w", err)
	}
	return &rec, nil
}

func (r *PostgresRepository) CountLocalVerified(ctx context.Context) (int, error) {
	var count int
	err := database.WithRLS(ctx, r.db, database.RLSContext{Role: auth.RoleAdmin}, func(tx *sqlx.Tx) error {
		return tx.GetContext(ctx, &count, `
			SELECT COUNT(*)
			FROM backup_records
			WHERE status IN ('VERIFIED', 'RESTORED')
			  AND local_present = TRUE
			  AND deleted_at IS NULL
		`)
	})
	if err != nil {
		return 0, fmt.Errorf("count local verified backups: %w", err)
	}
	return count, nil
}

func (r *PostgresRepository) ListSchemaMigrations(ctx context.Context) ([]string, error) {
	var migrations []string
	err := database.WithRLS(ctx, r.db, database.RLSContext{Role: auth.RoleAdmin}, func(tx *sqlx.Tx) error {
		var exists bool
		if err := tx.GetContext(ctx, &exists, `SELECT to_regclass('public.schema_migrations') IS NOT NULL`); err != nil {
			return err
		}
		if !exists {
			migrations = []string{}
			return nil
		}
		return tx.SelectContext(ctx, &migrations, `SELECT filename FROM schema_migrations ORDER BY filename ASC`)
	})
	if err != nil {
		return nil, fmt.Errorf("list schema migrations: %w", err)
	}
	if migrations == nil {
		migrations = []string{}
	}
	return migrations, nil
}

// TryAdvisoryLock acquires a PostgreSQL session advisory lock on a dedicated *sql.Conn
// so pg_try_advisory_lock and pg_advisory_unlock always execute on the same session.
func (r *PostgresRepository) TryAdvisoryLock(ctx context.Context, key int64) (func(), bool, error) {
	conn, err := r.db.Conn(ctx)
	if err != nil {
		return nil, false, fmt.Errorf("acquire advisory lock conn: %w", err)
	}
	var acquired bool
	if err := conn.QueryRowContext(ctx, `SELECT pg_try_advisory_lock($1)`, key).Scan(&acquired); err != nil {
		_ = conn.Close()
		return nil, false, fmt.Errorf("try advisory lock: %w", err)
	}
	if !acquired {
		_ = conn.Close()
		return nil, false, nil
	}

	var once sync.Once
	unlock := func() {
		once.Do(func() {
			unlockCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			var unlocked bool
			err := conn.QueryRowContext(unlockCtx, `SELECT pg_advisory_unlock($1)`, key).Scan(&unlocked)
			if err != nil || !unlocked {
				_ = conn.Raw(func(_ any) error { return driver.ErrBadConn })
			}
			_ = conn.Close()
		})
	}
	return unlock, true, nil
}

func (r *PostgresRepository) WriteAuditLog(ctx context.Context, actorID *int, action, targetID, ip string, meta map[string]any) error {
	rawMeta := []byte("{}")
	if meta != nil {
		b, err := json.Marshal(meta)
		if err != nil {
			return fmt.Errorf("marshal backup audit metadata: %w", err)
		}
		rawMeta = b
	}
	// audit_logs_insert_app requires either app.current_user_id or app.auth_flow = 'true'.
	// Scheduled jobs pass actorID == nil, so set AuthFlow true for system-initiated events.
	return database.WithRLS(ctx, r.db, database.RLSContext{
		UserID:   derefInt(actorID),
		Role:     auth.RoleAdmin,
		AuthFlow: actorID == nil,
	}, func(tx *sqlx.Tx) error {
		_, err := tx.ExecContext(ctx, `
			INSERT INTO audit_logs (actor_user_id, action, target_type, target_id, ip_address, metadata)
			VALUES ($1, $2, $3, $4, $5, $6)
		`, actorID, action, "backup", targetID, ip, rawMeta)
		if err != nil {
			return fmt.Errorf("write backup audit log: %w", err)
		}
		return nil
	})
}

func (r *PostgresRepository) VerifyAdminPassword(ctx context.Context, adminID int, password string) (bool, error) {
	if adminID <= 0 || password == "" {
		return false, nil
	}
	var row struct {
		PasswordHash string `db:"password_hash"`
		Role         string `db:"role"`
		IsActive     bool   `db:"is_active"`
	}
	err := database.WithRLS(ctx, r.db, database.RLSContext{UserID: adminID, Role: auth.RoleAdmin}, func(tx *sqlx.Tx) error {
		return tx.GetContext(ctx, &row, `
			SELECT password_hash, role, is_active
			FROM users
			WHERE id = $1
		`, adminID)
	})
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("verify admin password: %w", err)
	}
	if !row.IsActive || row.Role != auth.RoleAdmin {
		return false, nil
	}
	return utils.CheckPasswordHash(password, row.PasswordHash), nil
}

func (r *PostgresRepository) PingLatency(ctx context.Context) (time.Duration, error) {
	start := time.Now()
	if err := r.db.PingContext(ctx); err != nil {
		return 0, err
	}
	return time.Since(start), nil
}

func (r *PostgresRepository) PGVersion(ctx context.Context) (string, error) {
	var version string
	if err := r.db.GetContext(ctx, &version, `SELECT current_setting('server_version')`); err != nil {
		return "", fmt.Errorf("get postgres version: %w", err)
	}
	return version, nil
}

func (r *PostgresRepository) TableCount(ctx context.Context) (int, error) {
	var count int
	err := r.db.GetContext(ctx, &count, `
		SELECT COUNT(*)
		FROM information_schema.tables
		WHERE table_schema = 'public' AND table_type = 'BASE TABLE'
	`)
	if err != nil {
		return 0, fmt.Errorf("count public tables: %w", err)
	}
	return count, nil
}

// MemoryAuditEntry captures audit events stored in MemoryRepository during unit tests.
type MemoryAuditEntry struct {
	ActorID  *int
	Action   string
	TargetID string
	IP       string
	Meta     map[string]any
}

// MemoryRepository is a thread-safe in-memory Repository implementation for unit tests.
type MemoryRepository struct {
	mu             sync.RWMutex
	settings       BackupSettings
	records        map[uuid.UUID]BackupRecord
	byFilename     map[string]uuid.UUID
	locks          map[int64]bool
	adminPasswords map[int]string
	migrations     []string
	auditLogs      []MemoryAuditEntry
	pgVersion      string
	tableCount     int
}

func NewMemoryRepository() *MemoryRepository {
	return &MemoryRepository{
		settings: BackupSettings{
			ID:                1,
			ScheduleEnabled:   true,
			CronExpr:          "0 2 * * *",
			DailyKeep:         14,
			WeeklyKeep:        8,
			MonthlyKeep:       12,
			MinKeep:           5,
			OffsiteEnabled:    false,
			AlertEmailEnabled: false,
			AlertStaleHours:   26,
			UpdatedAt:         time.Now().UTC(),
		},
		records:        make(map[uuid.UUID]BackupRecord),
		byFilename:     make(map[string]uuid.UUID),
		locks:          make(map[int64]bool),
		adminPasswords: make(map[int]string),
		migrations:     []string{},
		pgVersion:      "18.0",
	}
}

func (m *MemoryRepository) SetAdminPasswordHash(adminID int, hash string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.adminPasswords[adminID] = hash
}

func (m *MemoryRepository) SetSchemaMigrations(files []string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.migrations = append([]string(nil), files...)
}

func (m *MemoryRepository) AuditLogs() []MemoryAuditEntry {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]MemoryAuditEntry, len(m.auditLogs))
	copy(out, m.auditLogs)
	return out
}

func (m *MemoryRepository) GetSettings(_ context.Context) (*BackupSettings, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	cp := cloneSettings(m.settings)
	return &cp, nil
}

func (m *MemoryRepository) UpdateSettings(_ context.Context, actorID int, req UpdateSettingsRequest) (*BackupSettings, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if req.ScheduleEnabled != nil {
		m.settings.ScheduleEnabled = *req.ScheduleEnabled
	}
	if req.CronExpr != nil {
		m.settings.CronExpr = *req.CronExpr
	}
	if req.DailyKeep != nil {
		m.settings.DailyKeep = *req.DailyKeep
	}
	if req.WeeklyKeep != nil {
		m.settings.WeeklyKeep = *req.WeeklyKeep
	}
	if req.MonthlyKeep != nil {
		m.settings.MonthlyKeep = *req.MonthlyKeep
	}
	if req.MinKeep != nil {
		m.settings.MinKeep = *req.MinKeep
	}
	if req.OffsiteEnabled != nil {
		m.settings.OffsiteEnabled = *req.OffsiteEnabled
	}
	if req.AlertEmailEnabled != nil {
		m.settings.AlertEmailEnabled = *req.AlertEmailEnabled
	}
	if req.AlertStaleHours != nil {
		m.settings.AlertStaleHours = *req.AlertStaleHours
	}
	if actorID > 0 {
		id := actorID
		m.settings.UpdatedBy = &id
	} else {
		m.settings.UpdatedBy = nil
	}
	m.settings.UpdatedAt = time.Now().UTC()
	cp := cloneSettings(m.settings)
	return &cp, nil
}

func (m *MemoryRepository) SaveSettingsExact(_ context.Context, s *BackupSettings) error {
	if s == nil {
		return errors.New("backup settings cannot be nil")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	cp := cloneSettings(*s)
	cp.ID = 1
	if cp.UpdatedAt.IsZero() {
		cp.UpdatedAt = time.Now().UTC()
	}
	m.settings = cp
	return nil
}

func (m *MemoryRepository) UpdateAlertState(_ context.Context, alertKey string, sentAt time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.settings.LastAlertKey = alertKey
	t := sentAt
	m.settings.LastAlertSentAt = &t
	return nil
}

func (m *MemoryRepository) CreateRecord(_ context.Context, rec *BackupRecord) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if rec.ID == uuid.Nil {
		rec.ID = uuid.New()
	}
	if rec.CreatedAt.IsZero() {
		rec.CreatedAt = time.Now().UTC()
	}
	if _, exists := m.records[rec.ID]; exists {
		return fmt.Errorf("duplicate backup id %s", rec.ID)
	}
	if _, exists := m.byFilename[rec.Filename]; exists {
		return fmt.Errorf("duplicate backup filename %s", rec.Filename)
	}
	m.records[rec.ID] = cloneRecord(*rec)
	m.byFilename[rec.Filename] = rec.ID
	return nil
}

func (m *MemoryRepository) UpdateRecord(_ context.Context, rec *BackupRecord) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	existing, exists := m.records[rec.ID]
	if !exists {
		return ErrNotFound
	}
	if existing.Filename != rec.Filename {
		if otherID, taken := m.byFilename[rec.Filename]; taken && otherID != rec.ID {
			return fmt.Errorf("duplicate backup filename %s", rec.Filename)
		}
		delete(m.byFilename, existing.Filename)
		m.byFilename[rec.Filename] = rec.ID
	}
	m.records[rec.ID] = cloneRecord(*rec)
	return nil
}

func (m *MemoryRepository) UpsertFromSidecar(_ context.Context, rec *BackupRecord) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if rec.ID == uuid.Nil {
		rec.ID = uuid.New()
	}
	if rec.CreatedAt.IsZero() {
		rec.CreatedAt = time.Now().UTC()
	}
	if existingID, exists := m.byFilename[rec.Filename]; exists {
		existing := m.records[existingID]
		if existing.Status == StatusRunning {
			existing.Status = rec.Status
		}
		existing.Encrypted = rec.Encrypted
		existing.KeyFingerprint = rec.KeyFingerprint
		existing.PlainSizeBytes = rec.PlainSizeBytes
		existing.EncSizeBytes = rec.EncSizeBytes
		existing.PlainSHA256 = rec.PlainSHA256
		existing.EncSHA256 = rec.EncSHA256
		existing.IncludesFiles = rec.IncludesFiles
		existing.PGVersion = rec.PGVersion
		existing.SchemaTableCount = rec.SchemaTableCount
		existing.LocalPresent = rec.LocalPresent
		if existing.OffsiteStatus != OffsiteSynced && existing.OffsiteStatus != OffsiteDeleted && rec.OffsiteStatus == OffsiteSynced {
			existing.OffsiteStatus = rec.OffsiteStatus
		}
		if existing.OffsiteKey == "" {
			existing.OffsiteKey = rec.OffsiteKey
		}
		if existing.VerifiedAt == nil && rec.VerifiedAt != nil {
			t := *rec.VerifiedAt
			existing.VerifiedAt = &t
		}
		if existing.CompletedAt == nil && rec.CompletedAt != nil {
			t := *rec.CompletedAt
			existing.CompletedAt = &t
		}
		existing.DeletedAt = nil
		m.records[existingID] = existing
		return nil
	}
	m.records[rec.ID] = cloneRecord(*rec)
	m.byFilename[rec.Filename] = rec.ID
	return nil
}

func (m *MemoryRepository) GetRecordByID(_ context.Context, id uuid.UUID) (*BackupRecord, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	rec, exists := m.records[id]
	if !exists {
		return nil, ErrNotFound
	}
	cp := cloneRecord(rec)
	return &cp, nil
}

func (m *MemoryRepository) ListRecords(_ context.Context, includeDeleted bool) ([]BackupRecord, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]BackupRecord, 0, len(m.records))
	for _, rec := range m.records {
		if !includeDeleted && rec.DeletedAt != nil {
			continue
		}
		out = append(out, cloneRecord(rec))
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].CreatedAt.After(out[j].CreatedAt)
	})
	return out, nil
}

func (m *MemoryRepository) ListPendingOffsite(_ context.Context, limit int) ([]BackupRecord, error) {
	if limit <= 0 {
		limit = 20
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]BackupRecord, 0)
	for _, rec := range m.records {
		if rec.DeletedAt != nil || !rec.LocalPresent {
			continue
		}
		if rec.Status != StatusVerified && rec.Status != StatusRestored {
			continue
		}
		if rec.OffsiteStatus != OffsitePending && rec.OffsiteStatus != OffsiteFailed {
			continue
		}
		out = append(out, cloneRecord(rec))
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].CreatedAt.Before(out[j].CreatedAt)
	})
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (m *MemoryRepository) MarkLocalDeleted(_ context.Context, id uuid.UUID, softDeleteRow bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	rec, exists := m.records[id]
	if !exists {
		return ErrNotFound
	}
	rec.LocalPresent = false
	if softDeleteRow {
		now := time.Now().UTC()
		rec.DeletedAt = &now
	}
	m.records[id] = rec
	return nil
}

func (m *MemoryRepository) GetLatestVerified(_ context.Context) (*BackupRecord, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var latest *BackupRecord
	for _, rec := range m.records {
		if rec.DeletedAt != nil {
			continue
		}
		if rec.Status != StatusVerified && rec.Status != StatusRestored {
			continue
		}
		if latest == nil || rec.CreatedAt.After(latest.CreatedAt) {
			cp := cloneRecord(rec)
			latest = &cp
		}
	}
	return latest, nil
}

func (m *MemoryRepository) CountLocalVerified(_ context.Context) (int, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	count := 0
	for _, rec := range m.records {
		if rec.DeletedAt == nil && rec.LocalPresent && (rec.Status == StatusVerified || rec.Status == StatusRestored) {
			count++
		}
	}
	return count, nil
}

func (m *MemoryRepository) ListSchemaMigrations(_ context.Context) ([]string, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]string, len(m.migrations))
	copy(out, m.migrations)
	return out, nil
}

func (m *MemoryRepository) TryAdvisoryLock(_ context.Context, key int64) (func(), bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.locks[key] {
		return nil, false, nil
	}
	m.locks[key] = true
	var once sync.Once
	unlock := func() {
		once.Do(func() {
			m.mu.Lock()
			defer m.mu.Unlock()
			delete(m.locks, key)
		})
	}
	return unlock, true, nil
}

func (m *MemoryRepository) WriteAuditLog(_ context.Context, actorID *int, action, targetID, ip string, meta map[string]any) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	var actorCopy *int
	if actorID != nil {
		v := *actorID
		actorCopy = &v
	}
	var metaCopy map[string]any
	if meta != nil {
		metaCopy = make(map[string]any, len(meta))
		for k, v := range meta {
			metaCopy[k] = v
		}
	}
	m.auditLogs = append(m.auditLogs, MemoryAuditEntry{
		ActorID:  actorCopy,
		Action:   action,
		TargetID: targetID,
		IP:       ip,
		Meta:     metaCopy,
	})
	return nil
}

func (m *MemoryRepository) VerifyAdminPassword(_ context.Context, adminID int, password string) (bool, error) {
	if adminID <= 0 || password == "" {
		return false, nil
	}
	m.mu.RLock()
	hash, exists := m.adminPasswords[adminID]
	m.mu.RUnlock()
	if !exists || hash == "" {
		return false, nil
	}
	return utils.CheckPasswordHash(password, hash), nil
}

func (m *MemoryRepository) PingLatency(_ context.Context) (time.Duration, error) {
	return time.Millisecond, nil
}

func (m *MemoryRepository) PGVersion(_ context.Context) (string, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.pgVersion, nil
}

func (m *MemoryRepository) TableCount(_ context.Context) (int, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.tableCount, nil
}

func derefInt(p *int) int {
	if p == nil {
		return 0
	}
	return *p
}

func cloneTimePtr(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	cp := *t
	return &cp
}

func cloneIntPtr(p *int) *int {
	if p == nil {
		return nil
	}
	cp := *p
	return &cp
}

func cloneSettings(s BackupSettings) BackupSettings {
	s.LastAlertSentAt = cloneTimePtr(s.LastAlertSentAt)
	s.UpdatedBy = cloneIntPtr(s.UpdatedBy)
	return s
}

func cloneRecord(r BackupRecord) BackupRecord {
	r.VerifiedAt = cloneTimePtr(r.VerifiedAt)
	r.CreatedBy = cloneIntPtr(r.CreatedBy)
	r.CompletedAt = cloneTimePtr(r.CompletedAt)
	r.DeletedAt = cloneTimePtr(r.DeletedAt)
	return r
}
