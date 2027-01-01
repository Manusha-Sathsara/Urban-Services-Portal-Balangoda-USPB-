-- 000012_garbage_fee_hardening.up.sql
-- Hardens the Garbage Fee Management schema:
--   1. Dedicated garbage_fee_categories table (35 gazetted categories) + FK (no collision with school rewards garbage_categories)
--   2. Atomic per-year sequence counter table garbage_fee_sequences (safe past 999 / 9,999 under concurrency)
--   3. ON DELETE RESTRICT FK on garbage_fee_payments.business_id (prevents cascading loss of paid receipts)
--   4. DATE payment_date, TIMESTAMPTZ timestamps, CHECK constraints, partial unique indexes for receipts/idempotency/active year
--   5. Append-only reversal columns (is_reversed, reversed_at, reversed_by, reversal_reason) & audit metadata columns
--   6. ENABLE + FORCE ROW LEVEL SECURITY restricted to ADMIN / FEE_OFFICER and explicit GRANTs to uspb_app

CREATE TABLE IF NOT EXISTS garbage_fee_categories (
    id INT PRIMARY KEY,
    english_name VARCHAR(255) NOT NULL UNIQUE,
    sinhala_name VARCHAR(255) NOT NULL,
    price NUMERIC(12, 2) NULL CHECK (price IS NULL OR price >= 0),
    formatted_price VARCHAR(32) NOT NULL
);

INSERT INTO garbage_fee_categories (id, english_name, sinhala_name, price, formatted_price) VALUES
    (1,  'Guest Houses',                                'ගෙස්ට් හවුස්',                                     6000.00,  '6,000'),
    (2,  'Hotels',                                      'හෝටල්',                                            6000.00,  '6,000'),
    (3,  'Bakeries',                                    'බේකරි',                                            6500.00,  '6,500'),
    (4,  'Clothing Stores',                             'රෙදි කඩ',                                          6500.00,  '6,500'),
    (5,  'Rice Shops, Restaurants, Tea & Coffee Shops', 'බත් කඩ, ආපනශාලා, තේ කඩ, කෝපි කඩ',                  3600.00,  '3,600'),
    (6,  'Dining Establishments',                       'භෝජනාගාර',                                        6000.00,  '6,000'),
    (7,  'Supermarkets',                                'සුපිරි වෙළඳසැල්',                                  15600.00, '15,600'),
    (8,  'Retail Shops',                                'සිල්ලර කඩ',                                        2500.00,  '2,500'),
    (9,  'Salons & Beauty Parlours',                    'සැලූන් / රූපලාවන්‍යාගාර',                           3500.00,  '3,500'),
    (10, 'Rice Mills',                                  'වී මෝල්',                                          4000.00,  '4,000'),
    (11, 'Private Tuition Classes',                     'පෞද්ගලික පන්ති',                                   10000.00, '10,000'),
    (12, 'Wholesale Businesses',                        'තොග වෙළෙඳාම',                                      10000.00, '10,000'),
    (13, 'Hardware Stores',                             'හාඩ්වෙයාර්',                                       10000.00, '10,000'),
    (14, 'General / Mixed Trading',                     'මිශ්‍ර වෙළෙඳාම',                                    NULL,     '—'),
    (15, 'Farm Shops',                                  'ෆාම් ෂොප්',                                        NULL,     '—'),
    (16, 'Footwear Stores',                             'පාවහන් අලෙවිය',                                    NULL,     '—'),
    (17, 'Tyre Service Centres',                        'ටයර් සර්විස්',                                     NULL,     '—'),
    (18, 'Printing Services',                           'මුද්‍රණ කටයුතු',                                    NULL,     '—'),
    (19, 'Liquor Stores',                               'සුරාසැල්',                                         NULL,     '—'),
    (20, 'Vegetable & Fruit Shops',                     'එළවළු / පලතුරු අලෙවිය',                            NULL,     '—'),
    (21, 'Animal Feed Stores',                          'සත්ව ආහාර අලෙවිය',                                 NULL,     '—'),
    (22, 'Fancy Goods Stores',                          'විසිතුරු භාණ්ඩ',                                   NULL,     '—'),
    (23, 'Betel Leaf Trading',                          'බුලත් වෙළෙඳාම',                                    NULL,     '—'),
    (24, 'Lubricant Sales',                             'ලිහිසි තෙල්',                                      NULL,     '—'),
    (25, 'Private Hospitals & Laboratories',            'පෞද්ගලික රෝහල් / රසායනාගාර',                       NULL,     '—'),
    (26, 'General & Life Insurance Businesses',         'සාමාන්‍ය හා ජීවිත රක්ෂණ ව්‍යාපාර කටයුතු',            NULL,     '—'),
    (27, 'Gem Shops',                                   'මැණික් කඩ',                                        NULL,     '—'),
    (28, 'Pharmacies',                                  'බෙහෙත් වෙළඳසැල්',                                  NULL,     '—'),
    (29, 'Stationery Shops',                            'ලිපි ද්‍රව්‍ය අලෙවිය',                               NULL,     '—'),
    (30, 'Function Halls',                              'උත්සව ශාලා',                                       NULL,     '—'),
    (31, 'Vehicle Repair Services',                     'වාහන අලුත්වැඩියා',                                 NULL,     '—'),
    (32, 'Vehicle Spare Parts Stores',                  'වාහන අමතර කොටස් විකිණීම',                          NULL,     '—'),
    (33, 'Photography Studios',                         'ස්ටුඩියෝ',                                         NULL,     '—'),
    (34, 'Cattle Slaughterhouses',                      'ගව ඝාතකාගාර',                                      NULL,     '—'),
    (35, 'Goat Meat & Beef Shops',                      'එළු මස් / ගව මස් විකිණීම',                         NULL,     '—')
ON CONFLICT (id) DO NOTHING;

CREATE TABLE IF NOT EXISTS garbage_fee_sequences (
    seq_type VARCHAR(16) NOT NULL CHECK (seq_type IN ('REG', 'REC')),
    fee_year INT NOT NULL CHECK (fee_year BETWEEN 2000 AND 2100),
    last_val INT NOT NULL DEFAULT 0 CHECK (last_val >= 0),
    PRIMARY KEY (seq_type, fee_year)
);

-- Upgrade businesses columns, constraints, and FK to garbage_fee_categories
ALTER TABLE businesses
    ADD COLUMN IF NOT EXISTS fee_override_reason TEXT NULL,
    ADD COLUMN IF NOT EXISTS created_by INT NULL REFERENCES users(id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS updated_by INT NULL REFERENCES users(id) ON DELETE SET NULL;

ALTER TABLE businesses
    ALTER COLUMN created_at TYPE TIMESTAMPTZ USING created_at AT TIME ZONE 'UTC',
    ALTER COLUMN updated_at TYPE TIMESTAMPTZ USING updated_at AT TIME ZONE 'UTC';

-- Clear any out-of-range category_id before adding FK
UPDATE businesses SET category_id = NULL
WHERE category_id IS NOT NULL AND category_id NOT IN (SELECT id FROM garbage_fee_categories);

-- Normalize legacy values before adding CHECK constraints
UPDATE businesses SET price = 0.00 WHERE price < 0;
UPDATE businesses SET status = 'active' WHERE status NOT IN ('active', 'inactive');

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_businesses_gf_category') THEN
        ALTER TABLE businesses
            ADD CONSTRAINT fk_businesses_gf_category
            FOREIGN KEY (category_id) REFERENCES garbage_fee_categories(id) ON DELETE SET NULL;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_businesses_price_nonneg') THEN
        ALTER TABLE businesses ADD CONSTRAINT chk_businesses_price_nonneg CHECK (price >= 0);
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_businesses_status') THEN
        ALTER TABLE businesses ADD CONSTRAINT chk_businesses_status CHECK (status IN ('active', 'inactive'));
    END IF;
END $$;

CREATE INDEX IF NOT EXISTS idx_businesses_type ON businesses(business_type);

-- Upgrade garbage_fee_payments: RESTRICT delete, DATE payment_date, TIMESTAMPTZ, reversals, idempotency
ALTER TABLE garbage_fee_payments
    ADD COLUMN IF NOT EXISTS is_reversed BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS reversed_at TIMESTAMPTZ NULL,
    ADD COLUMN IF NOT EXISTS reversed_by INT NULL REFERENCES users(id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS reversal_reason TEXT NULL,
    ADD COLUMN IF NOT EXISTS idempotency_key VARCHAR(128) NULL,
    ADD COLUMN IF NOT EXISTS fee_override_reason TEXT NULL,
    ADD COLUMN IF NOT EXISTS created_by INT NULL REFERENCES users(id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS updated_by INT NULL REFERENCES users(id) ON DELETE SET NULL;

-- Replace blank strings before casting VARCHAR(50) -> DATE
UPDATE garbage_fee_payments
SET payment_date = NULL
WHERE payment_date IS NOT NULL
  AND TRIM(payment_date) !~ '^\d{4}-\d{2}-\d{2}$';

ALTER TABLE garbage_fee_payments
    ALTER COLUMN payment_date TYPE DATE USING NULLIF(TRIM(payment_date), '')::DATE,
    ALTER COLUMN created_at TYPE TIMESTAMPTZ USING created_at AT TIME ZONE 'UTC',
    ALTER COLUMN updated_at TYPE TIMESTAMPTZ USING updated_at AT TIME ZONE 'UTC';

-- Replace ON DELETE CASCADE with ON DELETE RESTRICT
ALTER TABLE garbage_fee_payments
    DROP CONSTRAINT IF EXISTS garbage_fee_payments_business_id_fkey;

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_gf_payments_business_restrict') THEN
        ALTER TABLE garbage_fee_payments
            ADD CONSTRAINT fk_gf_payments_business_restrict
            FOREIGN KEY (business_id) REFERENCES businesses(id) ON DELETE RESTRICT;
    END IF;
END $$;

-- Normalize legacy payment rows before adding CHECKs
UPDATE garbage_fee_payments SET amount = 0.00 WHERE amount < 0;
UPDATE garbage_fee_payments SET status = 'unpaid' WHERE status NOT IN ('paid', 'unpaid', 'reversed');
UPDATE garbage_fee_payments SET receipt_number = NULL WHERE receipt_number IS NOT NULL AND TRIM(receipt_number) = '';

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_gf_payments_amount_nonneg') THEN
        ALTER TABLE garbage_fee_payments ADD CONSTRAINT chk_gf_payments_amount_nonneg CHECK (amount >= 0);
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_gf_payments_status') THEN
        ALTER TABLE garbage_fee_payments ADD CONSTRAINT chk_gf_payments_status CHECK (status IN ('paid', 'unpaid', 'reversed'));
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_gf_payments_year') THEN
        ALTER TABLE garbage_fee_payments ADD CONSTRAINT chk_gf_payments_year CHECK (fee_year BETWEEN 2000 AND 2100);
    END IF;
END $$;

-- Replace full UNIQUE(business_id, fee_year) with partial unique index so reversed rows remain in history
ALTER TABLE garbage_fee_payments
    DROP CONSTRAINT IF EXISTS uq_business_fee_year;

CREATE UNIQUE INDEX IF NOT EXISTS uq_gf_active_business_fee_year
    ON garbage_fee_payments(business_id, fee_year)
    WHERE is_reversed = FALSE;

CREATE UNIQUE INDEX IF NOT EXISTS uq_gf_receipt_no
    ON garbage_fee_payments(receipt_number)
    WHERE receipt_number IS NOT NULL AND TRIM(receipt_number) <> '' AND is_reversed = FALSE;

CREATE UNIQUE INDEX IF NOT EXISTS uq_gf_idempotency_key
    ON garbage_fee_payments(idempotency_key)
    WHERE idempotency_key IS NOT NULL AND TRIM(idempotency_key) <> '';

CREATE INDEX IF NOT EXISTS idx_gf_payments_business_year
    ON garbage_fee_payments(business_id, fee_year);

-- Seed sequence counters from any existing records using numeric parsing (safe past 999 / 9,999)
INSERT INTO garbage_fee_sequences (seq_type, fee_year, last_val)
SELECT
    'REG',
    split_part(registration_number, '-', 3)::INT,
    MAX(split_part(registration_number, '-', 4)::INT)
FROM businesses
WHERE registration_number ~ '^BAL-BUS-\d{4}-\d+$'
GROUP BY split_part(registration_number, '-', 3)::INT
ON CONFLICT (seq_type, fee_year) DO UPDATE
    SET last_val = GREATEST(garbage_fee_sequences.last_val, EXCLUDED.last_val);

INSERT INTO garbage_fee_sequences (seq_type, fee_year, last_val)
SELECT
    'REC',
    split_part(receipt_number, '-', 2)::INT,
    MAX(split_part(receipt_number, '-', 3)::INT)
FROM garbage_fee_payments
WHERE receipt_number ~ '^REC-\d{4}-\d+$'
GROUP BY split_part(receipt_number, '-', 2)::INT
ON CONFLICT (seq_type, fee_year) DO UPDATE
    SET last_val = GREATEST(garbage_fee_sequences.last_val, EXCLUDED.last_val);

-- Row-Level Security (FORCE RLS) on all Garbage Fee tables
ALTER TABLE businesses ENABLE ROW LEVEL SECURITY;
ALTER TABLE businesses FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS businesses_gf_access ON businesses;
CREATE POLICY businesses_gf_access ON businesses
    FOR ALL
    USING (current_setting('app.current_role', true) IN ('ADMIN', 'FEE_OFFICER'))
    WITH CHECK (current_setting('app.current_role', true) IN ('ADMIN', 'FEE_OFFICER'));

ALTER TABLE garbage_fee_payments ENABLE ROW LEVEL SECURITY;
ALTER TABLE garbage_fee_payments FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS gf_payments_access ON garbage_fee_payments;
CREATE POLICY gf_payments_access ON garbage_fee_payments
    FOR ALL
    USING (current_setting('app.current_role', true) IN ('ADMIN', 'FEE_OFFICER'))
    WITH CHECK (current_setting('app.current_role', true) IN ('ADMIN', 'FEE_OFFICER'));

ALTER TABLE garbage_fee_sequences ENABLE ROW LEVEL SECURITY;
ALTER TABLE garbage_fee_sequences FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS gf_sequences_access ON garbage_fee_sequences;
CREATE POLICY gf_sequences_access ON garbage_fee_sequences
    FOR ALL
    USING (current_setting('app.current_role', true) IN ('ADMIN', 'FEE_OFFICER'))
    WITH CHECK (current_setting('app.current_role', true) IN ('ADMIN', 'FEE_OFFICER'));

ALTER TABLE garbage_fee_categories ENABLE ROW LEVEL SECURITY;
ALTER TABLE garbage_fee_categories FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS gf_categories_read ON garbage_fee_categories;
CREATE POLICY gf_categories_read ON garbage_fee_categories
    FOR SELECT
    USING (current_setting('app.current_role', true) IN ('ADMIN', 'FEE_OFFICER'));
DROP POLICY IF EXISTS gf_categories_admin_write ON garbage_fee_categories;
CREATE POLICY gf_categories_admin_write ON garbage_fee_categories
    FOR ALL
    USING (current_setting('app.current_role', true) = 'ADMIN')
    WITH CHECK (current_setting('app.current_role', true) = 'ADMIN');

-- Explicit least-privilege grants to uspb_app (guarded if role exists)
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'uspb_app') THEN
        GRANT SELECT, INSERT, UPDATE ON businesses TO uspb_app;
        GRANT SELECT, INSERT, UPDATE ON garbage_fee_payments TO uspb_app;
        GRANT SELECT, INSERT, UPDATE ON garbage_fee_sequences TO uspb_app;
        GRANT SELECT ON garbage_fee_categories TO uspb_app;
    END IF;
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'uspb_backup') THEN
        GRANT SELECT ON businesses, garbage_fee_payments, garbage_fee_sequences, garbage_fee_categories TO uspb_backup;
    END IF;
END $$;
