ALTER TABLE environmental_certificates
  DROP COLUMN IF EXISTS business_name_si,
  DROP COLUMN IF EXISTS owner_name_si,
  DROP COLUMN IF EXISTS address_si;