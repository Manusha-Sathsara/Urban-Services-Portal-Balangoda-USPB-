-- Dev-only sample seed data for Environmental Certificate Management.
-- DO NOT run in production. Run manually as uspb_app or postgres inside local dev:
--   psql -U postgres -d uspb_auth_db -f uspb_backend/scripts/seed_env_cert_dev.sql
--
-- Sets transaction-local RLS context so FORCE RLS allows inserting sample records.

BEGIN;

SELECT set_config('app.current_role', 'ADMIN', true),
       set_config('app.current_user_id', '', true),
       set_config('app.auth_flow', 'true', true);

INSERT INTO env_cert_businesses (
    registration_no,
    business_name, business_name_si,
    owner_name, owner_name_si,
    owner_nic, contact_phone, contact_email,
    address, address_si, ward_no,
    business_category, business_category_si,
    status, validity_years,
    issued_date, expiry_date,
    inspection_notes, inspection_date,
    renewal_count
) VALUES
(
    'ENV-BAL-2026-0001',
    'Samanala Printing Press', 'සමනල මුද්‍රණාලය',
    'Nimal Perera', 'නිමල් පෙරේරා',
    '198512345678', '0771234567', 'samanala.press@example.lk',
    'No. 42, Main Street, Balangoda', 'අංක 42, ප්‍රධාන වීදිය, බළන්ගොඩ', 'Ward 01 - Balangoda Town',
    'Printing Services', 'මුද්‍රණ කටයුතු',
    'APPROVED', 1,
    (NOW() AT TIME ZONE 'Asia/Colombo')::DATE - INTERVAL '280 days',
    (NOW() AT TIME ZONE 'Asia/Colombo')::DATE + INTERVAL '85 days',
    'Noise and waste ink disposal verified compliant.',
    (NOW() AT TIME ZONE 'Asia/Colombo')::DATE - INTERVAL '285 days',
    0
),
(
    'ENV-BAL-2026-0002',
    'Kalthota Eco Tea Factory', 'කල්තොට හරිත තේ කර්මාන්තශාලාව',
    'Kamani Silva', 'කාමනී සිල්වා',
    '875641234V', '0719876543', 'kalthota.tea@example.lk',
    'No. 18, Ratnapura Road, Balangoda', 'අංක 18, රත්නපුර පාර, බළන්ගොඩ', 'Ward 04 - Meddekanda',
    'Tea Processing / Manufacturing', 'තේ සැකසුම් කර්මාන්තය',
    'APPROVED', 3,
    (NOW() AT TIME ZONE 'Asia/Colombo')::DATE - INTERVAL '120 days',
    (NOW() AT TIME ZONE 'Asia/Colombo')::DATE + INTERVAL '975 days',
    'Effluent settling tanks and solid waste segregation meet Gazette limits.',
    (NOW() AT TIME ZONE 'Asia/Colombo')::DATE - INTERVAL '125 days',
    0
),
(
    'ENV-BAL-2025-0001',
    'Balangoda Auto Service Center', 'බළන්ගොඩ ඔටෝ සර්විස් සෙන්ටර්',
    'Sunil Jayawardena', 'සුනිල් ජයවර්ධන',
    '197901122334', '0765544332', NULL,
    'No. 7, Barnes Ratwatte Mawatha, Balangoda', 'අංක 7, බාන්ස් රත්වත්ත මාවත, බළන්ගොඩ', 'Ward 07 - Barnes Ratwatte Mawatha',
    'Vehicle Service Station', 'වාහන සේවා මධ්‍යස්ථානය',
    'EXPIRED', 1,
    (NOW() AT TIME ZONE 'Asia/Colombo')::DATE - INTERVAL '400 days',
    (NOW() AT TIME ZONE 'Asia/Colombo')::DATE - INTERVAL '35 days',
    'Oil trap maintenance required before annual renewal.',
    (NOW() AT TIME ZONE 'Asia/Colombo')::DATE - INTERVAL '405 days',
    0
),
(
    'ENV-BAL-2027-0001',
    'Hilltop Bakery & Confectionery', 'හිල්ටොප් බේකරි සහ රසකැවිලි',
    'Ruwan Bandara', 'රුවන් බණ්ඩාර',
    '199204567890', '0778899001', 'hilltop.bakery@example.lk',
    'No. 15, Thumbagoda Road, Balangoda', 'අංක 15, තුම්බගොඩ පාර, බළන්ගොඩ', 'Ward 03 - Pettigala',
    'Food Production / Bakery', 'ආහාර නිෂ්පාදන / බේකරි',
    'UNDER_INSPECTION', 1,
    NULL, NULL,
    'Site visit scheduled to inspect chimney height and wastewater drain.',
    (NOW() AT TIME ZONE 'Asia/Colombo')::DATE,
    0
),
(
    'ENV-BAL-2027-0002',
    'New Gem Craft Workshop', 'නිව් ජෙම් ක්‍රාෆ්ට් වැඩමුළුව',
    'Chaminda Kumara', 'චමින්ද කුමාර',
    '902345678V', '0701122334', NULL,
    'No. 91, Weligepola Road, Balangoda', 'අංක 91, වැලිගෙපොල පාර, බළන්ගොඩ', 'Ward 05 - Thumbagoda',
    'Light Manufacturing', 'සැහැල්ලු නිෂ්පාදන කටයුතු',
    'PENDING', 1,
    NULL, NULL,
    NULL, NULL,
    0
)
ON CONFLICT (registration_no) DO NOTHING;

-- Advance atomic sequences so newly created dev records never collide with seeds
INSERT INTO env_cert_sequences (seq_type, cert_year, last_val)
SELECT
    'APP',
    split_part(registration_no, '-', 3)::INT,
    MAX(split_part(registration_no, '-', 4)::INT)
FROM env_cert_businesses
WHERE registration_no ~ '^ENV-BAL-\d{4}-\d+$'
GROUP BY split_part(registration_no, '-', 3)::INT
ON CONFLICT (seq_type, cert_year) DO UPDATE
    SET last_val = GREATEST(env_cert_sequences.last_val, EXCLUDED.last_val);

COMMIT;
