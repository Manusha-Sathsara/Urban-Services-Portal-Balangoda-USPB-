-- Balangoda Urban Council - Garbage Fee Management Schema Migration

CREATE TABLE IF NOT EXISTS businesses (
    id VARCHAR(100) PRIMARY KEY,
    registration_number VARCHAR(100) UNIQUE NOT NULL,
    business_name VARCHAR(255) NOT NULL,
    owner_name VARCHAR(255) NOT NULL,
    owner_id_number VARCHAR(100) NOT NULL DEFAULT '',
    business_type VARCHAR(255) NOT NULL,
    category_sinhala_name VARCHAR(255) NOT NULL DEFAULT '',
    category_id INT NULL,
    price NUMERIC(12, 2) NOT NULL DEFAULT 0.00,
    ward VARCHAR(150) NOT NULL DEFAULT '',
    address TEXT NOT NULL,
    contact_number VARCHAR(50) NOT NULL,
    status VARCHAR(50) NOT NULL DEFAULT 'active',
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS garbage_fee_payments (
    id VARCHAR(100) PRIMARY KEY,
    business_id VARCHAR(100) NOT NULL REFERENCES businesses(id) ON DELETE CASCADE,
    business_name VARCHAR(255) NOT NULL,
    registration_number VARCHAR(100) NOT NULL,
    business_type VARCHAR(255) NOT NULL,
    fee_year INT NOT NULL,
    amount NUMERIC(12, 2) NOT NULL DEFAULT 0.00,
    status VARCHAR(50) NOT NULL DEFAULT 'unpaid',
    payment_date VARCHAR(50) NULL,
    receipt_number VARCHAR(100) NULL,
    notes TEXT NULL,
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT uq_business_fee_year UNIQUE (business_id, fee_year)
);

CREATE INDEX IF NOT EXISTS idx_businesses_reg_no ON businesses(registration_number);
CREATE INDEX IF NOT EXISTS idx_businesses_status ON businesses(status);
CREATE INDEX IF NOT EXISTS idx_payments_year ON garbage_fee_payments(fee_year);
CREATE INDEX IF NOT EXISTS idx_payments_status ON garbage_fee_payments(status);

