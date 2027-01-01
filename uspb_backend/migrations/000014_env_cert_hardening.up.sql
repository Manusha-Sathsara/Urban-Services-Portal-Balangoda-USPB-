-- 000014_env_cert_hardening.up.sql
-- Consolidated, hardened Environmental Certificate Management schema.
-- Replaces unmerged 000002_env_cert_businesses and 000003_add_sinhala_fields drafts
-- (which collided with existing 000002/000003 migration prefixes and lacked RLS).
-- Adds:
--   - Atomic per-year sequence counter (env_cert_sequences)
--   - Sinhala print columns (*_si, preserving Unicode U+200D ZWJ)
--   - Inspection, validity period (1-3 years), and rejection tracking columns
--   - Append-only renewal history (env_cert_renewals)
--   - PostgreSQL FORCE ROW LEVEL SECURITY for ADMIN and ENV_OFFICER roles
--   - Explicit least-privilege grants for uspb_app (no DELETE) and uspb_backup (SELECT)

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_type WHERE typname = 'env_cert_status') THEN
        CREATE TYPE env_cert_status AS ENUM (
            'PENDING',
            'UNDER_INSPECTION',
            'APPROVED',
            'REJECTED',
            'EXPIRED'
        );
    END IF;
END $$;

CREATE TABLE IF NOT EXISTS env_cert_sequences (
    seq_type VARCHAR(16) NOT NULL CHECK (seq_type IN ('APP', 'CERT')),
    cert_year INT NOT NULL CHECK (cert_year BETWEEN 2000 AND 2100),
    last_val INT NOT NULL DEFAULT 0 CHECK (last_val >= 0),
    PRIMARY KEY (seq_type, cert_year)
);

CREATE TABLE IF NOT EXISTS env_cert_businesses (
    id SERIAL PRIMARY KEY,
    registration_no VARCHAR(64) UNIQUE NOT NULL CHECK (btrim(registration_no) <> ''),
    business_name VARCHAR(255) NOT NULL CHECK (btrim(business_name) <> ''),
    business_name_si VARCHAR(255) NULL,
    owner_name VARCHAR(255) NOT NULL CHECK (btrim(owner_name) <> ''),
    owner_name_si VARCHAR(255) NULL,
    owner_nic VARCHAR(20) NOT NULL CHECK (owner_nic ~ '^(\d{9}[VX]|\d{12})$'),
    contact_phone VARCHAR(20) NOT NULL CHECK (contact_phone ~ '^\+?\d{9,15}$'),
    contact_email VARCHAR(255) NULL,
    address TEXT NOT NULL CHECK (btrim(address) <> ''),
    address_si TEXT NULL,
    ward_no VARCHAR(50) NULL,
    business_category VARCHAR(100) NOT NULL CHECK (btrim(business_category) <> ''),
    business_category_si VARCHAR(150) NULL,
    special_conditions_si TEXT NULL,
    status env_cert_status NOT NULL DEFAULT 'PENDING',
    validity_years INT NOT NULL DEFAULT 1 CHECK (validity_years BETWEEN 1 AND 3),
    issued_date DATE NULL,
    expiry_date DATE NULL,
    inspection_notes TEXT NULL,
    inspection_date DATE NULL,
    inspected_by INT NULL REFERENCES users(id) ON DELETE SET NULL,
    rejection_reason TEXT NULL,
    renewal_count INT NOT NULL DEFAULT 0 CHECK (renewal_count >= 0),
    idempotency_key VARCHAR(128) NULL,
    created_by INT NULL REFERENCES users(id) ON DELETE SET NULL,
    updated_by INT NULL REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_env_cert_dates CHECK (
        expiry_date IS NULL OR issued_date IS NULL OR expiry_date >= issued_date
    ),
    CONSTRAINT chk_env_cert_approved_dates CHECK (
        status <> 'APPROVED' OR (issued_date IS NOT NULL AND expiry_date IS NOT NULL)
    )
);

-- Append-only renewal history (preserves prior validity periods for legal audit)
CREATE TABLE IF NOT EXISTS env_cert_renewals (
    id BIGSERIAL PRIMARY KEY,
    cert_id INT NOT NULL REFERENCES env_cert_businesses(id) ON DELETE RESTRICT,
    certificate_no VARCHAR(64) NOT NULL CHECK (btrim(certificate_no) <> ''),
    previous_issued_date DATE NULL,
    previous_expiry_date DATE NULL,
    new_issued_date DATE NOT NULL,
    new_expiry_date DATE NOT NULL CHECK (new_expiry_date > new_issued_date),
    validity_years INT NOT NULL DEFAULT 1 CHECK (validity_years BETWEEN 1 AND 3),
    notes TEXT NULL,
    idempotency_key VARCHAR(128) NULL,
    renewed_by INT NULL REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_env_cert_status_expiry
    ON env_cert_businesses(status, expiry_date)
    WHERE expiry_date IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_env_cert_status_created
    ON env_cert_businesses(status, created_at DESC);

CREATE INDEX IF NOT EXISTS idx_env_cert_owner_nic
    ON env_cert_businesses(owner_nic);

CREATE INDEX IF NOT EXISTS idx_env_cert_created_at
    ON env_cert_businesses(created_at DESC);

CREATE UNIQUE INDEX IF NOT EXISTS uq_env_cert_idempotency_key
    ON env_cert_businesses(idempotency_key)
    WHERE idempotency_key IS NOT NULL AND btrim(idempotency_key) <> '';

CREATE INDEX IF NOT EXISTS idx_env_cert_renewals_cert_id
    ON env_cert_renewals(cert_id, created_at DESC);

CREATE UNIQUE INDEX IF NOT EXISTS uq_env_cert_renewals_idempotency_key
    ON env_cert_renewals(idempotency_key)
    WHERE idempotency_key IS NOT NULL AND btrim(idempotency_key) <> '';

-- Row-Level Security (FORCE RLS) on all Environmental Certificate tables
ALTER TABLE env_cert_businesses ENABLE ROW LEVEL SECURITY;
ALTER TABLE env_cert_businesses FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS env_cert_businesses_access ON env_cert_businesses;
CREATE POLICY env_cert_businesses_access ON env_cert_businesses
    FOR ALL
    USING (current_setting('app.current_role', true) IN ('ADMIN', 'ENV_OFFICER'))
    WITH CHECK (current_setting('app.current_role', true) IN ('ADMIN', 'ENV_OFFICER'));

ALTER TABLE env_cert_renewals ENABLE ROW LEVEL SECURITY;
ALTER TABLE env_cert_renewals FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS env_cert_renewals_read ON env_cert_renewals;
CREATE POLICY env_cert_renewals_read ON env_cert_renewals
    FOR SELECT
    USING (current_setting('app.current_role', true) IN ('ADMIN', 'ENV_OFFICER'));
DROP POLICY IF EXISTS env_cert_renewals_insert ON env_cert_renewals;
CREATE POLICY env_cert_renewals_insert ON env_cert_renewals
    FOR INSERT
    WITH CHECK (current_setting('app.current_role', true) IN ('ADMIN', 'ENV_OFFICER'));

ALTER TABLE env_cert_sequences ENABLE ROW LEVEL SECURITY;
ALTER TABLE env_cert_sequences FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS env_cert_sequences_access ON env_cert_sequences;
CREATE POLICY env_cert_sequences_access ON env_cert_sequences
    FOR ALL
    USING (current_setting('app.current_role', true) IN ('ADMIN', 'ENV_OFFICER'))
    WITH CHECK (current_setting('app.current_role', true) IN ('ADMIN', 'ENV_OFFICER'));

-- Explicit least-privilege grants (guarded if role exists)
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'uspb_app') THEN
        REVOKE ALL ON env_cert_businesses, env_cert_renewals, env_cert_sequences FROM uspb_app;
        GRANT SELECT, INSERT, UPDATE ON env_cert_businesses, env_cert_sequences TO uspb_app;
        GRANT USAGE, SELECT ON SEQUENCE env_cert_businesses_id_seq TO uspb_app;
        GRANT SELECT, INSERT ON env_cert_renewals TO uspb_app;
        GRANT USAGE, SELECT ON SEQUENCE env_cert_renewals_id_seq TO uspb_app;
    END IF;
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'uspb_backup') THEN
        GRANT SELECT ON env_cert_businesses, env_cert_renewals, env_cert_sequences TO uspb_backup;
        GRANT SELECT ON SEQUENCE env_cert_businesses_id_seq, env_cert_renewals_id_seq TO uspb_backup;
    END IF;
END $$;
