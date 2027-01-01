-- Development-only sample seed data for Garbage Fee Management.
-- NEVER run this script against a production database.
-- Usage (dev only): psql "$DATABASE_URL" -f scripts/seed_garbage_fee_dev.sql

INSERT INTO businesses (id, registration_number, business_name, owner_name, owner_id_number, business_type, category_sinhala_name, category_id, price, ward, address, contact_number, status, created_at, updated_at)
VALUES
('biz-001', 'BAL-BUS-2024-001', 'Balangoda Commercial Hub', 'Sunil K. Perera', '197812345678', 'General / Mixed Trading', 'මිශ්‍ර වෙළෙඳාම', 14, 4500.00, 'Ward 01 - Balangoda Town', 'No. 12, Main Street, Balangoda', '0712345678', 'active', '2024-01-15T00:00:00+05:30', '2024-01-15T00:00:00+05:30'),
('biz-002', 'BAL-BUS-2024-002', 'K. G. Perera General Store', 'Kamala G. Perera', '198256789012', 'Retail Shops', 'සිල්ලර කඩ', 8, 2500.00, 'Ward 03 - Pettigala', 'No. 34, Temple Road, Balangoda', '0778901234', 'active', '2024-02-20T00:00:00+05:30', '2024-02-20T00:00:00+05:30'),
('biz-003', 'BAL-BUS-2024-003', 'Balangoda Bakery & Sweets', 'Priyantha D. Silva', '198590123456', 'Bakeries', 'බේකරි', 3, 6500.00, 'Ward 02 - Kirindigala', 'No. 7, New Town Road, Balangoda', '0714567890', 'active', '2024-03-10T00:00:00+05:30', '2024-03-10T00:00:00+05:30'),
('biz-004', 'BAL-BUS-2024-004', 'Sunrise Pharmacy (Pvt) Ltd', 'Dr. Nimal R. Fernando', '197523456789', 'Pharmacies', 'බෙහෙත් වෙළඳසැල්', 28, 3200.00, 'Ward 06 - Hospital Road', 'No. 56, Hospital Road, Balangoda', '0453456789', 'active', '2024-01-28T00:00:00+05:30', '2024-01-28T00:00:00+05:30'),
('biz-005', 'BAL-BUS-2024-005', 'Ratnapura Road Hardware', 'Lasantha P. Gunasekara', '198934567890', 'Hardware Stores', 'හාඩ්වෙයාර්', 13, 10000.00, 'Ward 04 - Meddekanda', 'No. 89, Ratnapura Road, Balangoda', '0459012345', 'active', '2024-04-05T00:00:00+05:30', '2024-04-05T00:00:00+05:30'),
('biz-006', 'BAL-BUS-2024-006', 'Lanka Textile Emporium', 'Sandya A. Wijesinghe', '199145678901', 'Clothing Stores', 'රෙදි කඩ', 4, 6500.00, 'Ward 01 - Balangoda Town', 'No. 23, Market Street, Balangoda', '0769876543', 'inactive', '2024-02-14T00:00:00+05:30', '2024-02-14T00:00:00+05:30'),
('biz-007', 'BAL-BUS-2024-007', 'City Supermarket (Pvt) Ltd', 'Ruwan C. Jayawardena', '198356789012', 'Supermarkets', 'සුපිරි වෙළඳසැල්', 7, 15600.00, 'Ward 12 - New Town', 'No. 45, New Road, Balangoda', '0712233445', 'active', '2024-01-05T00:00:00+05:30', '2024-01-05T00:00:00+05:30'),
('biz-008', 'BAL-BUS-2024-008', 'Green Valley Restaurant', 'Malkanthi S. Ranasinghe', '198767890123', 'Rice Shops, Restaurants, Tea & Coffee Shops', 'බත් කඩ, ආපනශාලා, තේ කඩ, කෝපි කඩ', 5, 3600.00, 'Ward 03 - Pettigala', 'No. 18, Court Road, Balangoda', '0783456789', 'active', '2024-03-25T00:00:00+05:30', '2024-03-25T00:00:00+05:30'),
('biz-009', 'BAL-BUS-2024-009', 'Balangoda IT Solutions', 'Kavinda T. Wickramasinghe', '199578901234', 'Printing Services', 'මුද්‍රණ කටයුතු', 18, 2400.00, 'Ward 07 - Barnes Ratwatte Mawatha', 'No. 5, Station Road, Balangoda', '0701234567', 'active', '2024-05-12T00:00:00+05:30', '2024-05-12T00:00:00+05:30'),
('biz-010', 'BAL-BUS-2024-010', 'Saman Guest Inn', 'Gamini S. Dissanayake', '197289012345', 'Guest Houses', 'ගෙස්ට් හවුස්', 1, 6000.00, 'Ward 05 - Rassagala Road', 'No. 3, Rassagala Road, Balangoda', '0452223344', 'active', '2024-01-20T00:00:00+05:30', '2024-01-20T00:00:00+05:30')
ON CONFLICT (id) DO NOTHING;

INSERT INTO garbage_fee_payments (id, business_id, business_name, registration_number, business_type, fee_year, amount, status, payment_date, receipt_number, notes, created_at, updated_at)
VALUES
('PAY-2026-001', 'biz-001', 'Balangoda Commercial Hub', 'BAL-BUS-2024-001', 'General / Mixed Trading', 2026, 4500.00, 'paid', '2026-02-14', 'REC-2026-0841', 'Annual fee paid in full via counter cash payment.', NOW(), NOW()),
('PAY-2026-002', 'biz-002', 'K. G. Perera General Store', 'BAL-BUS-2024-002', 'Retail Shops', 2026, 2500.00, 'paid', '2026-01-28', 'REC-2026-0412', 'Direct bank transfer payment confirmed.', NOW(), NOW()),
('PAY-2026-003', 'biz-003', 'Balangoda Bakery & Sweets', 'BAL-BUS-2024-003', 'Bakeries', 2026, 6500.00, 'unpaid', NULL, NULL, 'First payment notice issued in January 2026.', NOW(), NOW()),
('PAY-2026-004', 'biz-004', 'Sunrise Pharmacy (Pvt) Ltd', 'BAL-BUS-2024-004', 'Pharmacies', 2026, 3200.00, 'paid', '2026-03-05', 'REC-2026-1120', 'Paid at Urban Council revenue counter.', NOW(), NOW()),
('PAY-2026-005', 'biz-005', 'Ratnapura Road Hardware', 'BAL-BUS-2024-005', 'Hardware Stores', 2026, 10000.00, 'unpaid', NULL, NULL, 'Bill delivered. Awaiting proprietor confirmation.', NOW(), NOW()),
('PAY-2026-006', 'biz-006', 'Lanka Textile Emporium', 'BAL-BUS-2024-006', 'Clothing Stores', 2026, 6500.00, 'unpaid', NULL, NULL, 'Follow-up reminder scheduled for next week.', NOW(), NOW()),
('PAY-2026-007', 'biz-007', 'City Supermarket (Pvt) Ltd', 'BAL-BUS-2024-007', 'Supermarkets', 2026, 15600.00, 'paid', '2026-04-02', 'REC-2026-1590', 'Corporate cheque payment cleared.', NOW(), NOW()),
('PAY-2026-008', 'biz-008', 'Green Valley Restaurant', 'BAL-BUS-2024-008', 'Rice Shops, Restaurants, Tea & Coffee Shops', 2026, 3600.00, 'unpaid', NULL, NULL, 'Payment due date extended on request.', NOW(), NOW()),
('PAY-2026-009', 'biz-009', 'Balangoda IT Solutions', 'BAL-BUS-2024-009', 'Printing Services', 2026, 2400.00, 'paid', '2026-02-20', 'REC-2026-0955', 'Paid via online government portal.', NOW(), NOW()),
('PAY-2026-010', 'biz-010', 'Saman Guest Inn', 'BAL-BUS-2024-010', 'Guest Houses', 2026, 6000.00, 'unpaid', NULL, NULL, 'Seasonal assessment pending proprietor review.', NOW(), NOW())
ON CONFLICT DO NOTHING;

-- Sync sequence counters past seeded demo records (dev only)
INSERT INTO garbage_fee_sequences (seq_type, fee_year, last_val)
VALUES
  ('REG', 2024, 10),
  ('REC', 2026, 1590)
ON CONFLICT (seq_type, fee_year) DO UPDATE
  SET last_val = GREATEST(garbage_fee_sequences.last_val, EXCLUDED.last_val);
