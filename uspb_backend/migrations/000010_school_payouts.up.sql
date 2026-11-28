-- 000010_school_payouts.up.sql
-- Municipal cash payouts issued by ADMIN or GARBAGE_SUPERVISOR to participating schools.

CREATE TABLE IF NOT EXISTS school_payouts (
    id SERIAL PRIMARY KEY,
    school_id INT NOT NULL REFERENCES schools(id) ON DELETE RESTRICT,
    amount_lkr NUMERIC(12, 2) NOT NULL CHECK (amount_lkr > 0),
    payment_method VARCHAR(32) NOT NULL CHECK (payment_method IN ('cheque', 'bank_transfer', 'cash', 'eco_grant')),
    reference_no VARCHAR(100) NOT NULL DEFAULT '',
    notes TEXT NOT NULL DEFAULT '',
    status VARCHAR(20) NOT NULL DEFAULT 'paid' CHECK (status IN ('paid', 'reversed')),
    recorded_by INT NOT NULL REFERENCES users(id),
    reversed_by INT NULL REFERENCES users(id),
    reversal_reason TEXT NOT NULL DEFAULT '',
    reversed_at TIMESTAMPTZ NULL,
    paid_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_school_payouts_school_id ON school_payouts(school_id, paid_at DESC);

ALTER TABLE school_payouts ENABLE ROW LEVEL SECURITY;
ALTER TABLE school_payouts FORCE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS school_payouts_council_all ON school_payouts;
CREATE POLICY school_payouts_council_all ON school_payouts
    FOR ALL
    USING (current_setting('app.current_role', true) IN ('ADMIN', 'GARBAGE_SUPERVISOR'))
    WITH CHECK (current_setting('app.current_role', true) IN ('ADMIN', 'GARBAGE_SUPERVISOR'));

DROP POLICY IF EXISTS school_payouts_teacher_select ON school_payouts;
CREATE POLICY school_payouts_teacher_select ON school_payouts
    FOR SELECT
    USING (
        current_setting('app.current_role', true) = 'TEACHER'
        AND school_id = NULLIF(current_setting('app.current_school_id', true), '')::INT
    );

GRANT SELECT, INSERT, UPDATE ON school_payouts TO uspb_app;
GRANT USAGE, SELECT ON SEQUENCE school_payouts_id_seq TO uspb_app;
