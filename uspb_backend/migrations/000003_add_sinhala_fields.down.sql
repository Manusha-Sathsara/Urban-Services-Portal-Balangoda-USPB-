ALTER TABLE env_cert_businesses
  DROP COLUMN IF EXISTS business_name_si,
  DROP COLUMN IF EXISTS owner_name_si,
  DROP COLUMN IF EXISTS address_si;