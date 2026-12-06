package backups

import (
	"time"

	"github.com/google/uuid"
)

const (
	TriggerScheduled  = "SCHEDULED"
	TriggerManual     = "MANUAL"
	TriggerPreRestore = "PRE_RESTORE"
	TriggerPreDeploy  = "PRE_DEPLOY"
	TriggerUploaded   = "UPLOADED"
)

const (
	StatusRunning  = "RUNNING"
	StatusVerified = "VERIFIED"
	StatusFailed   = "FAILED"
	StatusRestored = "RESTORED"
)

const (
	OffsiteDisabled = "DISABLED"
	OffsitePending  = "PENDING"
	OffsiteSynced   = "SYNCED"
	OffsiteFailed   = "FAILED"
	OffsiteDeleted  = "DELETED"
)

// BackupSettings maps to the singleton backup_settings table (id = 1).
type BackupSettings struct {
	ID                int        `db:"id" json:"id"`
	ScheduleEnabled   bool       `db:"schedule_enabled" json:"schedule_enabled"`
	CronExpr          string     `db:"cron_expr" json:"cron_expr"`
	DailyKeep         int        `db:"daily_keep" json:"daily_keep"`
	WeeklyKeep        int        `db:"weekly_keep" json:"weekly_keep"`
	MonthlyKeep       int        `db:"monthly_keep" json:"monthly_keep"`
	MinKeep           int        `db:"min_keep" json:"min_keep"`
	OffsiteEnabled    bool       `db:"offsite_enabled" json:"offsite_enabled"`
	AlertEmailEnabled bool       `db:"alert_email_enabled" json:"alert_email_enabled"`
	AlertStaleHours   int        `db:"alert_stale_hours" json:"alert_stale_hours"`
	LastAlertSentAt   *time.Time `db:"last_alert_sent_at" json:"last_alert_sent_at,omitempty"`
	LastAlertKey      string     `db:"last_alert_key" json:"last_alert_key"`
	UpdatedBy         *int       `db:"updated_by" json:"updated_by,omitempty"`
	UpdatedAt         time.Time  `db:"updated_at" json:"updated_at"`
}

// UpdateSettingsRequest carries partial updates to backup_settings.
type UpdateSettingsRequest struct {
	ScheduleEnabled   *bool   `json:"schedule_enabled"`
	CronExpr          *string `json:"cron_expr"`
	DailyKeep         *int    `json:"daily_keep"`
	WeeklyKeep        *int    `json:"weekly_keep"`
	MonthlyKeep       *int    `json:"monthly_keep"`
	MinKeep           *int    `json:"min_keep"`
	OffsiteEnabled    *bool   `json:"offsite_enabled"`
	AlertEmailEnabled *bool   `json:"alert_email_enabled"`
	AlertStaleHours   *int    `json:"alert_stale_hours"`
}

// BackupRecord maps to the backup_records inventory table.
type BackupRecord struct {
	ID               uuid.UUID  `db:"id" json:"id"`
	Filename         string     `db:"filename" json:"filename"`
	TriggerType      string     `db:"trigger_type" json:"trigger_type"`
	Status           string     `db:"status" json:"status"`
	Encrypted        bool       `db:"encrypted" json:"encrypted"`
	KeyFingerprint   string     `db:"key_fingerprint" json:"key_fingerprint"`
	PlainSizeBytes   int64      `db:"plain_size_bytes" json:"plain_size_bytes"`
	EncSizeBytes     int64      `db:"enc_size_bytes" json:"enc_size_bytes"`
	PlainSHA256      string     `db:"plain_sha256" json:"plain_sha256"`
	EncSHA256        string     `db:"enc_sha256" json:"enc_sha256"`
	IncludesFiles    bool       `db:"includes_files" json:"includes_files"`
	PGVersion        string     `db:"pg_version" json:"pg_version"`
	SchemaTableCount int        `db:"schema_table_count" json:"schema_table_count"`
	LocalPresent     bool       `db:"local_present" json:"local_present"`
	OffsiteStatus    string     `db:"offsite_status" json:"offsite_status"`
	OffsiteKey       string     `db:"offsite_key" json:"offsite_key"`
	OffsiteAttempts  int        `db:"offsite_attempts" json:"offsite_attempts"`
	LastError        string     `db:"last_error" json:"last_error"`
	VerifiedAt       *time.Time `db:"verified_at" json:"verified_at,omitempty"`
	CreatedBy        *int       `db:"created_by" json:"created_by,omitempty"`
	CreatedAt        time.Time  `db:"created_at" json:"created_at"`
	CompletedAt      *time.Time `db:"completed_at" json:"completed_at,omitempty"`
	DeletedAt        *time.Time `db:"deleted_at" json:"deleted_at,omitempty"`
}

// BackupSidecarMeta is stored as <filename>.meta.json alongside each encrypted archive.
// It contains only non-secret manifest fields for sidecar reconciliation and schema checks.
type BackupSidecarMeta struct {
	ID                uuid.UUID  `json:"id"`
	Filename          string     `json:"filename"`
	TriggerType       string     `json:"trigger_type"`
	Encrypted         bool       `json:"encrypted"`
	KeyFingerprint    string     `json:"key_fingerprint"`
	PlainSizeBytes    int64      `json:"plain_size_bytes"`
	EncSizeBytes      int64      `json:"enc_size_bytes"`
	PlainSHA256       string     `json:"plain_sha256"`
	EncSHA256         string     `json:"enc_sha256"`
	IncludesFiles     bool       `json:"includes_files"`
	PGVersion         string     `json:"pg_version"`
	SchemaTableCount  int        `json:"schema_table_count"`
	SchemaVersion     string     `json:"schema_version"`
	AppliedMigrations []string   `json:"applied_migrations"`
	OffsiteKey        string     `json:"offsite_key,omitempty"`
	VerifiedAt        *time.Time `json:"verified_at,omitempty"`
	CreatedAt         time.Time  `json:"created_at"`
	CompletedAt       *time.Time `json:"completed_at,omitempty"`
}

// HealthWarning represents a plain-English warning shown on the Admin dashboard.
type HealthWarning struct {
	Code     string `json:"code"`
	Severity string `json:"severity"` // "CRITICAL", "WARNING", "INFO"
	Title    string `json:"title"`
	Message  string `json:"message"`
}

// SystemHealthReport summarizes database, backup, disk, off-site, and runtime health for Admins.
type SystemHealthReport struct {
	Status                 string          `json:"status"` // "healthy", "warning", "critical"
	DBConnected            bool            `json:"db_connected"`
	DBPingLatencyMs        int64           `json:"db_ping_latency_ms"`
	PGVersion              string          `json:"pg_version"`
	AppUptimeSeconds       int64           `json:"app_uptime_seconds"`
	MemoryAllocBytes       uint64          `json:"memory_alloc_bytes"`
	MemorySysBytes         uint64          `json:"memory_sys_bytes"`
	DiskTotalBytes         uint64          `json:"disk_total_bytes"`
	DiskUsedBytes          uint64          `json:"disk_used_bytes"`
	DiskFreeBytes          uint64          `json:"disk_free_bytes"`
	DiskUsedPercent        float64         `json:"disk_used_percent"`
	LastVerifiedBackupAt   *time.Time      `json:"last_verified_backup_at,omitempty"`
	LastBackupAgeHours     *float64        `json:"last_backup_age_hours,omitempty"`
	LocalVerifiedCount     int             `json:"local_verified_count"`
	OffsiteConfigured      bool            `json:"offsite_configured"`
	OffsiteEnabled         bool            `json:"offsite_enabled"`
	OffsiteEndpointHost    string          `json:"offsite_endpoint_host,omitempty"`
	OffsiteBucket          string          `json:"offsite_bucket,omitempty"`
	OffsitePrefix          string          `json:"offsite_prefix,omitempty"`
	OffsitePendingCount    int             `json:"offsite_pending_count"`
	OffsiteFailedCount     int             `json:"offsite_failed_count"`
	ScheduleEnabled        bool            `json:"schedule_enabled"`
	CronExpr               string          `json:"cron_expr"`
	NextScheduledRun       *time.Time      `json:"next_scheduled_run,omitempty"`
	EncryptionConfigured   bool            `json:"encryption_configured"`
	KeyFingerprint         string          `json:"key_fingerprint,omitempty"`
	PGDumpAvailable        bool            `json:"pg_dump_available"`
	PGRestoreAvailable     bool            `json:"pg_restore_available"`
	AlertEmailConfigured   bool            `json:"alert_email_configured"`
	AlertWebhookConfigured bool            `json:"alert_webhook_configured"`
	MaintenanceActive      bool            `json:"maintenance_active"`
	CheckedAt              time.Time       `json:"checked_at"`
	Warnings               []HealthWarning `json:"warnings"`
}

// DownloadRequest re-authenticates the Admin before streaming a backup file.
type DownloadRequest struct {
	Password string `json:"password"`
	Format   string `json:"format"` // "encrypted" (default) or "decrypted"
}

// RestoreRequest enforces password re-auth, typed confirmation, and downtime/schema acknowledgments.
type RestoreRequest struct {
	Password            string `json:"password"`
	Confirmation        string `json:"confirmation"`
	AcknowledgeDowntime bool   `json:"acknowledge_downtime"`
	UpgradeSchema       bool   `json:"upgrade_schema"`
}

// DeleteRequest re-authenticates the Admin before deleting a local backup copy.
type DeleteRequest struct {
	Password string `json:"password"`
}
