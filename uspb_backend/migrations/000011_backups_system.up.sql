-- 000011_backups_system.up.sql
-- Adds singleton backup_settings and backup_records inventory tables protected
-- by FORCE ROW LEVEL SECURITY restricted strictly to ADMIN context.
-- Note: The uspb_backup role (BYPASSRLS, read-only) is provisioned separately by
-- bootstrap_db.sql or scripts/setup_backup_role.sql as PostgreSQL superuser.

CREATE TABLE IF NOT EXISTS backup_settings (
    id INT PRIMARY KEY DEFAULT 1 CHECK (id = 1),
    schedule_enabled BOOLEAN NOT NULL DEFAULT TRUE,
    cron_expr VARCHAR(64) NOT NULL DEFAULT '0 2 * * *',
    daily_keep INT NOT NULL DEFAULT 14 CHECK (daily_keep BETWEEN 1 AND 90),
    weekly_keep INT NOT NULL DEFAULT 8 CHECK (weekly_keep BETWEEN 0 AND 52),
    monthly_keep INT NOT NULL DEFAULT 12 CHECK (monthly_keep BETWEEN 0 AND 36),
    min_keep INT NOT NULL DEFAULT 5 CHECK (min_keep BETWEEN 1 AND 30),
    offsite_enabled BOOLEAN NOT NULL DEFAULT FALSE,
    alert_email_enabled BOOLEAN NOT NULL DEFAULT FALSE,
    alert_stale_hours INT NOT NULL DEFAULT 26 CHECK (alert_stale_hours BETWEEN 6 AND 168),
    last_alert_sent_at TIMESTAMPTZ NULL,
    last_alert_key VARCHAR(120) NOT NULL DEFAULT '',
    updated_by INT NULL REFERENCES users(id) ON DELETE SET NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Seed singleton default row before enabling FORCE ROW LEVEL SECURITY.
INSERT INTO backup_settings (id)
VALUES (1)
ON CONFLICT (id) DO NOTHING;

CREATE TABLE IF NOT EXISTS backup_records (
    id UUID PRIMARY KEY,
    filename VARCHAR(255) UNIQUE NOT NULL,
    trigger_type VARCHAR(32) NOT NULL CHECK (trigger_type IN ('SCHEDULED', 'MANUAL', 'PRE_RESTORE', 'PRE_DEPLOY', 'UPLOADED')),
    status VARCHAR(32) NOT NULL CHECK (status IN ('RUNNING', 'VERIFIED', 'FAILED', 'RESTORED')),
    encrypted BOOLEAN NOT NULL DEFAULT TRUE,
    key_fingerprint VARCHAR(32) NOT NULL DEFAULT '',
    plain_size_bytes BIGINT NOT NULL DEFAULT 0 CHECK (plain_size_bytes >= 0),
    enc_size_bytes BIGINT NOT NULL DEFAULT 0 CHECK (enc_size_bytes >= 0),
    plain_sha256 CHAR(64) NOT NULL DEFAULT '',
    enc_sha256 CHAR(64) NOT NULL DEFAULT '',
    includes_files BOOLEAN NOT NULL DEFAULT FALSE,
    pg_version VARCHAR(64) NOT NULL DEFAULT '',
    schema_table_count INT NOT NULL DEFAULT 0 CHECK (schema_table_count >= 0),
    local_present BOOLEAN NOT NULL DEFAULT TRUE,
    offsite_status VARCHAR(32) NOT NULL DEFAULT 'DISABLED' CHECK (offsite_status IN ('DISABLED', 'PENDING', 'SYNCED', 'FAILED', 'DELETED')),
    offsite_key VARCHAR(512) NOT NULL DEFAULT '',
    offsite_attempts INT NOT NULL DEFAULT 0 CHECK (offsite_attempts >= 0),
    last_error TEXT NOT NULL DEFAULT '',
    verified_at TIMESTAMPTZ NULL,
    created_by INT NULL REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    completed_at TIMESTAMPTZ NULL,
    deleted_at TIMESTAMPTZ NULL
);

CREATE INDEX IF NOT EXISTS idx_backup_records_created_at ON backup_records(created_at DESC);
CREATE INDEX IF NOT EXISTS idx_backup_records_status ON backup_records(status);
CREATE INDEX IF NOT EXISTS idx_backup_records_offsite_status ON backup_records(offsite_status);

ALTER TABLE backup_settings ENABLE ROW LEVEL SECURITY;
ALTER TABLE backup_settings FORCE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS backup_settings_admin_all ON backup_settings;
CREATE POLICY backup_settings_admin_all ON backup_settings
    FOR ALL
    USING (current_setting('app.current_role', true) = 'ADMIN')
    WITH CHECK (current_setting('app.current_role', true) = 'ADMIN');

ALTER TABLE backup_records ENABLE ROW LEVEL SECURITY;
ALTER TABLE backup_records FORCE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS backup_records_admin_all ON backup_records;
CREATE POLICY backup_records_admin_all ON backup_records
    FOR ALL
    USING (current_setting('app.current_role', true) = 'ADMIN')
    WITH CHECK (current_setting('app.current_role', true) = 'ADMIN');

GRANT SELECT, INSERT, UPDATE, DELETE ON backup_settings TO uspb_app;
GRANT SELECT, INSERT, UPDATE, DELETE ON backup_records TO uspb_app;
