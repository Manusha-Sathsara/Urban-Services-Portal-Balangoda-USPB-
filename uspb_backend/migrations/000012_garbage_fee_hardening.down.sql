-- 000012_garbage_fee_hardening.down.sql
-- Reverts hardening changes added in 000012_garbage_fee_hardening.up.sql.

DROP POLICY IF EXISTS gf_categories_admin_write ON garbage_fee_categories;
DROP POLICY IF EXISTS gf_categories_read ON garbage_fee_categories;
DROP POLICY IF EXISTS gf_sequences_access ON garbage_fee_sequences;
DROP POLICY IF EXISTS gf_payments_access ON garbage_fee_payments;
DROP POLICY IF EXISTS businesses_gf_access ON businesses;

ALTER TABLE IF EXISTS garbage_fee_categories DISABLE ROW LEVEL SECURITY;
ALTER TABLE IF EXISTS garbage_fee_sequences DISABLE ROW LEVEL SECURITY;
ALTER TABLE IF EXISTS garbage_fee_payments DISABLE ROW LEVEL SECURITY;
ALTER TABLE IF EXISTS businesses DISABLE ROW LEVEL SECURITY;

DROP INDEX IF EXISTS idx_gf_payments_business_year;
DROP INDEX IF EXISTS uq_gf_idempotency_key;
DROP INDEX IF EXISTS uq_gf_receipt_no;
DROP INDEX IF EXISTS uq_gf_active_business_fee_year;

ALTER TABLE garbage_fee_payments
    DROP CONSTRAINT IF EXISTS chk_gf_payments_year,
    DROP CONSTRAINT IF EXISTS chk_gf_payments_status,
    DROP CONSTRAINT IF EXISTS chk_gf_payments_amount_nonneg,
    DROP CONSTRAINT IF EXISTS fk_gf_payments_business_restrict;

ALTER TABLE garbage_fee_payments
    ADD CONSTRAINT garbage_fee_payments_business_id_fkey
    FOREIGN KEY (business_id) REFERENCES businesses(id) ON DELETE CASCADE;

ALTER TABLE garbage_fee_payments
    ALTER COLUMN payment_date TYPE VARCHAR(50) USING payment_date::TEXT,
    ALTER COLUMN created_at TYPE TIMESTAMP USING created_at AT TIME ZONE 'UTC',
    ALTER COLUMN updated_at TYPE TIMESTAMP USING updated_at AT TIME ZONE 'UTC';

ALTER TABLE garbage_fee_payments
    DROP COLUMN IF EXISTS updated_by,
    DROP COLUMN IF EXISTS created_by,
    DROP COLUMN IF EXISTS fee_override_reason,
    DROP COLUMN IF EXISTS idempotency_key,
    DROP COLUMN IF EXISTS reversal_reason,
    DROP COLUMN IF EXISTS reversed_by,
    DROP COLUMN IF EXISTS reversed_at,
    DROP COLUMN IF EXISTS is_reversed;

ALTER TABLE businesses
    DROP CONSTRAINT IF EXISTS chk_businesses_status,
    DROP CONSTRAINT IF EXISTS chk_businesses_price_nonneg,
    DROP CONSTRAINT IF EXISTS fk_businesses_gf_category;

DROP INDEX IF EXISTS idx_businesses_type;

ALTER TABLE businesses
    ALTER COLUMN created_at TYPE TIMESTAMP USING created_at AT TIME ZONE 'UTC',
    ALTER COLUMN updated_at TYPE TIMESTAMP USING updated_at AT TIME ZONE 'UTC';

ALTER TABLE businesses
    DROP COLUMN IF EXISTS updated_by,
    DROP COLUMN IF EXISTS created_by,
    DROP COLUMN IF EXISTS fee_override_reason;

DROP TABLE IF EXISTS garbage_fee_sequences;
DROP TABLE IF EXISTS garbage_fee_categories;
