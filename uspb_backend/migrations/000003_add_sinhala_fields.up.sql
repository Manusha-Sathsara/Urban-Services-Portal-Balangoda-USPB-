ALTER TABLE environmental_certificates
  ADD COLUMN IF NOT EXISTS business_name_si TEXT,
  ADD COLUMN IF NOT EXISTS owner_name_si TEXT,
  ADD COLUMN IF NOT EXISTS address_si TEXT;