package garbagefee

import (
	"fmt"
	"log"
	"math"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jmoiron/sqlx"
)

// Repository interface abstracts data persistence for garbage fee management
type Repository interface {
	GetBusinesses(filter BusinessFilterParams) ([]Business, int, error)
	GetBusinessByID(id string) (*Business, error)
	GetBusinessByRegNo(regNo string) (*Business, error)
	CreateBusiness(business *Business) error
	UpdateBusiness(business *Business) error
	DeleteBusiness(id string) error

	GetPayments(filter PaymentFilterParams) ([]PaymentRecord, int, error)
	GetPaymentByID(id string) (*PaymentRecord, error)
	GetPaymentByBusinessAndYear(businessID string, year int) (*PaymentRecord, error)
	CreatePayment(payment *PaymentRecord) error
	UpdatePayment(payment *PaymentRecord) error
	DeletePayment(id string) error

	GetAvailableYears() ([]int, error)
	GetDashboardStats(year int) (*DashboardStats, error)
	GetNextRegistrationNumber(year int) (string, error)
	GetNextReceiptNumber(year int) (string, error)
}

// NewRepository creates a new repository instance using development defaults.
// If db is not nil and reachable, it returns a PostgreSQL repository (auto-creating tables if needed).
// Otherwise it falls back to a thread-safe in-memory repository pre-seeded with Balangoda municipal data.
func NewRepository(db *sqlx.DB) Repository {
	repo, _ := NewRepositoryWithEnv(db, "development")
	return repo
}

// NewRepositoryWithEnv creates a new repository instance with environment-aware failure handling.
// When appEnv is "production", it returns an error if db is nil or schema initialization fails,
// and it skips seeding demo data. In non-production environments it falls back to an in-memory store.
func NewRepositoryWithEnv(db *sqlx.DB, appEnv string) (Repository, error) {
	isProd := appEnv == "production"
	if db != nil {
		repo := &sqlxRepository{db: db}
		if err := repo.initSchema(isProd); err == nil {
			log.Println("[INFO] GarbageFee: PostgreSQL repository initialized with schema check")
			return repo, nil
		} else {
			if isProd {
				return nil, fmt.Errorf("garbagefee: postgresql schema initialization failed in production: %w", err)
			}
			log.Printf("[WARN] GarbageFee: PostgreSQL schema check failed (%v), falling back to in-memory store", err)
		}
	} else if isProd {
		return nil, fmt.Errorf("garbagefee: database connection is required in production")
	}
	log.Println("[INFO] GarbageFee: Using resilient in-memory repository pre-seeded with Balangoda data")
	return newMemoryRepository(), nil
}

// =============================================================================
// PostgreSQL Implementation
// =============================================================================

type sqlxRepository struct {
	db *sqlx.DB
}

func (r *sqlxRepository) initSchema(skipSeed bool) error {
	schema := `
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
	`
	_, err := r.db.Exec(schema)
	if err != nil {
		return err
	}

	if !skipSeed {
		// Seed if empty
		var count int
		if err := r.db.Get(&count, "SELECT COUNT(*) FROM businesses"); err == nil && count == 0 {
			r.seedInitialData()
		}
	}

	return nil
}

func (r *sqlxRepository) seedInitialData() {
	mem := newMemoryRepository()
	for _, b := range mem.businesses {
		_ = r.CreateBusiness(&b)
	}
	for _, p := range mem.payments {
		_ = r.CreatePayment(&p)
	}
	log.Println("[INFO] GarbageFee: Pre-seeded PostgreSQL database with initial Balangoda businesses and payment records")
}

func (r *sqlxRepository) GetBusinesses(filter BusinessFilterParams) ([]Business, int, error) {
	whereClauses := []string{"1=1"}
	args := []interface{}{}
	argIdx := 1

	if filter.Search != "" {
		q := "%" + strings.ToLower(filter.Search) + "%"
		whereClauses = append(whereClauses, fmt.Sprintf("(LOWER(business_name) LIKE $%d OR LOWER(owner_name) LIKE $%d OR LOWER(registration_number) LIKE $%d OR LOWER(owner_id_number) LIKE $%d OR LOWER(address) LIKE $%d)", argIdx, argIdx, argIdx, argIdx, argIdx))
		args = append(args, q)
		argIdx++
	}

	if filter.Status != "" && filter.Status != "all" {
		whereClauses = append(whereClauses, fmt.Sprintf("status = $%d", argIdx))
		args = append(args, filter.Status)
		argIdx++
	}

	if filter.Type != "" && filter.Type != "all" {
		whereClauses = append(whereClauses, fmt.Sprintf("business_type = $%d", argIdx))
		args = append(args, filter.Type)
		argIdx++
	}

	whereSQL := strings.Join(whereClauses, " AND ")

	var total int
	countQuery := "SELECT COUNT(*) FROM businesses WHERE " + whereSQL
	if err := r.db.Get(&total, countQuery, args...); err != nil {
		return nil, 0, err
	}

	query := "SELECT id, registration_number, business_name, owner_name, owner_id_number, business_type, category_sinhala_name, category_id, price, ward, address, contact_number, status, created_at, updated_at FROM businesses WHERE " + whereSQL + " ORDER BY created_at DESC"

	if filter.Limit > 0 {
		query += fmt.Sprintf(" LIMIT $%d", argIdx)
		args = append(args, filter.Limit)
		argIdx++
		if filter.Page > 1 {
			offset := (filter.Page - 1) * filter.Limit
			query += fmt.Sprintf(" OFFSET $%d", argIdx)
			args = append(args, offset)
		}
	}

	var businesses []Business
	err := r.db.Select(&businesses, query, args...)
	return businesses, total, err
}

func (r *sqlxRepository) GetBusinessByID(id string) (*Business, error) {
	var b Business
	err := r.db.Get(&b, "SELECT id, registration_number, business_name, owner_name, owner_id_number, business_type, category_sinhala_name, category_id, price, ward, address, contact_number, status, created_at, updated_at FROM businesses WHERE id = $1 OR registration_number = $1", id)
	if err != nil {
		return nil, err
	}
	return &b, nil
}

func (r *sqlxRepository) GetBusinessByRegNo(regNo string) (*Business, error) {
	var b Business
	err := r.db.Get(&b, "SELECT id, registration_number, business_name, owner_name, owner_id_number, business_type, category_sinhala_name, category_id, price, ward, address, contact_number, status, created_at, updated_at FROM businesses WHERE registration_number = $1", regNo)
	if err != nil {
		return nil, err
	}
	return &b, nil
}

func (r *sqlxRepository) CreateBusiness(b *Business) error {
	query := `
	INSERT INTO businesses (
		id, registration_number, business_name, owner_name, owner_id_number,
		business_type, category_sinhala_name, category_id, price, ward,
		address, contact_number, status, created_at, updated_at
	) VALUES (
		:id, :registration_number, :business_name, :owner_name, :owner_id_number,
		:business_type, :category_sinhala_name, :category_id, :price, :ward,
		:address, :contact_number, :status, :created_at, :updated_at
	)`
	_, err := r.db.NamedExec(query, b)
	return err
}

func (r *sqlxRepository) UpdateBusiness(b *Business) error {
	query := `
	UPDATE businesses SET
		business_name = :business_name,
		owner_name = :owner_name,
		owner_id_number = :owner_id_number,
		business_type = :business_type,
		category_sinhala_name = :category_sinhala_name,
		category_id = :category_id,
		price = :price,
		ward = :ward,
		address = :address,
		contact_number = :contact_number,
		status = :status,
		updated_at = :updated_at
	WHERE id = :id`
	_, err := r.db.NamedExec(query, b)
	return err
}

func (r *sqlxRepository) DeleteBusiness(id string) error {
	_, err := r.db.Exec("DELETE FROM businesses WHERE id = $1", id)
	return err
}

func (r *sqlxRepository) GetPayments(filter PaymentFilterParams) ([]PaymentRecord, int, error) {
	whereClauses := []string{"1=1"}
	args := []interface{}{}
	argIdx := 1

	if filter.FeeYear > 0 {
		whereClauses = append(whereClauses, fmt.Sprintf("fee_year = $%d", argIdx))
		args = append(args, filter.FeeYear)
		argIdx++
	}

	if filter.Search != "" {
		q := "%" + strings.ToLower(filter.Search) + "%"
		whereClauses = append(whereClauses, fmt.Sprintf("(LOWER(business_name) LIKE $%d OR LOWER(registration_number) LIKE $%d OR LOWER(receipt_number) LIKE $%d)", argIdx, argIdx, argIdx))
		args = append(args, q)
		argIdx++
	}

	if filter.Status != "" && filter.Status != "all" {
		whereClauses = append(whereClauses, fmt.Sprintf("status = $%d", argIdx))
		args = append(args, filter.Status)
		argIdx++
	}

	if filter.Type != "" && filter.Type != "all" {
		whereClauses = append(whereClauses, fmt.Sprintf("business_type = $%d", argIdx))
		args = append(args, filter.Type)
		argIdx++
	}

	if filter.BusinessID != "" {
		whereClauses = append(whereClauses, fmt.Sprintf("business_id = $%d", argIdx))
		args = append(args, filter.BusinessID)
		argIdx++
	}

	whereSQL := strings.Join(whereClauses, " AND ")

	var total int
	countQuery := "SELECT COUNT(*) FROM garbage_fee_payments WHERE " + whereSQL
	if err := r.db.Get(&total, countQuery, args...); err != nil {
		return nil, 0, err
	}

	query := "SELECT id, business_id, business_name, registration_number, business_type, fee_year, amount, status, payment_date, receipt_number, notes, created_at, updated_at FROM garbage_fee_payments WHERE " + whereSQL + " ORDER BY created_at DESC"

	if filter.Limit > 0 {
		query += fmt.Sprintf(" LIMIT $%d", argIdx)
		args = append(args, filter.Limit)
		argIdx++
		if filter.Page > 1 {
			offset := (filter.Page - 1) * filter.Limit
			query += fmt.Sprintf(" OFFSET $%d", argIdx)
			args = append(args, offset)
		}
	}

	var payments []PaymentRecord
	err := r.db.Select(&payments, query, args...)
	return payments, total, err
}

func (r *sqlxRepository) GetPaymentByID(id string) (*PaymentRecord, error) {
	var p PaymentRecord
	err := r.db.Get(&p, "SELECT id, business_id, business_name, registration_number, business_type, fee_year, amount, status, payment_date, receipt_number, notes, created_at, updated_at FROM garbage_fee_payments WHERE id = $1", id)
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func (r *sqlxRepository) GetPaymentByBusinessAndYear(businessID string, year int) (*PaymentRecord, error) {
	var p PaymentRecord
	err := r.db.Get(&p, "SELECT id, business_id, business_name, registration_number, business_type, fee_year, amount, status, payment_date, receipt_number, notes, created_at, updated_at FROM garbage_fee_payments WHERE business_id = $1 AND fee_year = $2", businessID, year)
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func (r *sqlxRepository) CreatePayment(p *PaymentRecord) error {
	query := `
	INSERT INTO garbage_fee_payments (
		id, business_id, business_name, registration_number, business_type,
		fee_year, amount, status, payment_date, receipt_number, notes,
		created_at, updated_at
	) VALUES (
		:id, :business_id, :business_name, :registration_number, :business_type,
		:fee_year, :amount, :status, :payment_date, :receipt_number, :notes,
		:created_at, :updated_at
	)`
	_, err := r.db.NamedExec(query, p)
	return err
}

func (r *sqlxRepository) UpdatePayment(p *PaymentRecord) error {
	query := `
	UPDATE garbage_fee_payments SET
		amount = :amount,
		status = :status,
		payment_date = :payment_date,
		receipt_number = :receipt_number,
		notes = :notes,
		updated_at = :updated_at
	WHERE id = :id`
	_, err := r.db.NamedExec(query, p)
	return err
}

func (r *sqlxRepository) DeletePayment(id string) error {
	_, err := r.db.Exec("DELETE FROM garbage_fee_payments WHERE id = $1", id)
	return err
}

func (r *sqlxRepository) GetAvailableYears() ([]int, error) {
	var years []int
	err := r.db.Select(&years, "SELECT DISTINCT fee_year FROM garbage_fee_payments ORDER BY fee_year DESC")
	if err != nil || len(years) == 0 {
		return []int{2026, 2025, 2024}, nil
	}
	return years, nil
}

func (r *sqlxRepository) GetDashboardStats(year int) (*DashboardStats, error) {
	var totalExpected float64
	var totalCollected float64
	var totalBusinesses int
	var paidBusinesses int
	var unpaidBusinesses int

	row := r.db.QueryRow(`
		SELECT 
			COUNT(*),
			COALESCE(SUM(CASE WHEN status = 'paid' THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN status = 'unpaid' THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(amount), 0),
			COALESCE(SUM(CASE WHEN status = 'paid' THEN amount ELSE 0 END), 0)
		FROM garbage_fee_payments 
		WHERE fee_year = $1
	`, year)

	if err := row.Scan(&totalBusinesses, &paidBusinesses, &unpaidBusinesses, &totalExpected, &totalCollected); err != nil {
		return nil, err
	}

	var rate float64
	if totalExpected > 0 {
		rate = math.Round((totalCollected/totalExpected)*1000) / 10
	}

	return &DashboardStats{
		TotalBusinesses:  totalBusinesses,
		PaidBusinesses:   paidBusinesses,
		UnpaidBusinesses: unpaidBusinesses,
		TotalCollected:   totalCollected,
		TotalExpected:    totalExpected,
		CollectionRate:   rate,
	}, nil
}

func (r *sqlxRepository) GetNextRegistrationNumber(year int) (string, error) {
	var maxID string
	prefix := fmt.Sprintf("BAL-BUS-%d-%%", year)
	err := r.db.Get(&maxID, "SELECT registration_number FROM businesses WHERE registration_number LIKE $1 ORDER BY registration_number DESC LIMIT 1", prefix)
	if err != nil || maxID == "" {
		return fmt.Sprintf("BAL-BUS-%d-001", year), nil
	}
	parts := strings.Split(maxID, "-")
	if len(parts) >= 4 {
		seq, err := strconv.Atoi(parts[3])
		if err == nil {
			return fmt.Sprintf("BAL-BUS-%d-%03d", year, seq+1), nil
		}
	}
	return fmt.Sprintf("BAL-BUS-%d-001", year), nil
}

func (r *sqlxRepository) GetNextReceiptNumber(year int) (string, error) {
	var maxReceipt string
	prefix := fmt.Sprintf("REC-%d-%%", year)
	err := r.db.Get(&maxReceipt, "SELECT receipt_number FROM garbage_fee_payments WHERE receipt_number LIKE $1 ORDER BY receipt_number DESC LIMIT 1", prefix)
	if err != nil || maxReceipt == "" {
		return fmt.Sprintf("REC-%d-0001", year), nil
	}
	parts := strings.Split(maxReceipt, "-")
	if len(parts) >= 3 {
		seq, err := strconv.Atoi(parts[2])
		if err == nil {
			return fmt.Sprintf("REC-%d-%04d", year, seq+1), nil
		}
	}
	return fmt.Sprintf("REC-%d-0001", year), nil
}

// =============================================================================
// Thread-Safe In-Memory Implementation (Fallback & Scaffolding Mode)
// =============================================================================

type memoryRepository struct {
	mu         sync.RWMutex
	businesses []Business
	payments   []PaymentRecord
}

func newMemoryRepository() *memoryRepository {
	mem := &memoryRepository{
		businesses: make([]Business, 0),
		payments:   make([]PaymentRecord, 0),
	}
	mem.seed()
	return mem
}

func (m *memoryRepository) seed() {
	now := time.Now()

	// Initial Balangoda sample businesses
	rawBusinesses := []struct {
		id, regNo, name, owner, nic, bType, sinhala, ward, addr, phone, status string
		price                                                                  float64
		catID                                                                  *int
		createdAt                                                              string
	}{
		{"biz-001", "BAL-BUS-2024-001", "Balangoda Commercial Hub", "Sunil K. Perera", "197812345678", "General Trade / Retail", "මිශ්ර වෙළෙඳාම", "Ward 01 - Balangoda Town", "No. 12, Main Street, Balangoda", "0712345678", "active", 4500, nil, "2024-01-15T00:00:00Z"},
		{"biz-002", "BAL-BUS-2024-002", "K. G. Perera General Store", "Kamala G. Perera", "198256789012", "Retail Shops", "සිල්ලර කඩ", "Ward 03 - Pettigala", "No. 34, Temple Road, Balangoda", "0778901234", "active", 2500, intPtr(8), "2024-02-20T00:00:00Z"},
		{"biz-003", "BAL-BUS-2024-003", "Balangoda Bakery & Sweets", "Priyantha D. Silva", "198590123456", "Bakeries", "බේකරි", "Ward 02 - Kirindigala", "No. 7, New Town Road, Balangoda", "0714567890", "active", 6500, intPtr(3), "2024-03-10T00:00:00Z"},
		{"biz-004", "BAL-BUS-2024-004", "Sunrise Pharmacy (Pvt) Ltd", "Dr. Nimal R. Fernando", "197523456789", "Pharmacies", "බෙහෙත් වෙළඳසැල්", "Ward 06 - Hospital Road", "No. 56, Hospital Road, Balangoda", "0453456789", "active", 3200, intPtr(28), "2024-01-28T00:00:00Z"},
		{"biz-005", "BAL-BUS-2024-005", "Ratnapura Road Hardware", "Lasantha P. Gunasekara", "198934567890", "Hardware Stores", "හාඩ්වෙයාර්", "Ward 04 - Meddekanda", "No. 89, Ratnapura Road, Balangoda", "0459012345", "active", 10000, intPtr(13), "2024-04-05T00:00:00Z"},
		{"biz-006", "BAL-BUS-2024-006", "Lanka Textile Emporium", "Sandya A. Wijesinghe", "199145678901", "Clothing Stores", "රෙදි කඩ", "Ward 01 - Balangoda Town", "No. 23, Market Street, Balangoda", "0769876543", "inactive", 6500, intPtr(4), "2024-02-14T00:00:00Z"},
		{"biz-007", "BAL-BUS-2024-007", "City Supermarket (Pvt) Ltd", "Ruwan C. Jayawardena", "198356789012", "Supermarkets", "සුපිරි වෙළඳසැල්", "Ward 12 - New Town", "No. 45, New Road, Balangoda", "0712233445", "active", 15600, intPtr(7), "2024-01-05T00:00:00Z"},
		{"biz-008", "BAL-BUS-2024-008", "Green Valley Restaurant", "Malkanthi S. Ranasinghe", "198767890123", "Rice Shops, Restaurants, Tea & Coffee Shops", "බත් කඩ, ආපනශාලා, තේ කඩ, කෝපි කඩ", "Ward 03 - Pettigala", "No. 18, Court Road, Balangoda", "0783456789", "active", 3600, intPtr(5), "2024-03-25T00:00:00Z"},
		{"biz-009", "BAL-BUS-2024-009", "Balangoda IT Solutions", "Kavinda T. Wickramasinghe", "199578901234", "Printing Services", "මුද්රණ කටයුතු", "Ward 07 - Barnes Ratwatte Mawatha", "No. 5, Station Road, Balangoda", "0701234567", "active", 2400, intPtr(18), "2024-05-12T00:00:00Z"},
		{"biz-010", "BAL-BUS-2024-010", "Saman Guest Inn", "Gamini S. Dissanayake", "197289012345", "Guest Houses", "ගෙස්ට් හවුස්", "Ward 05 - Rassagala Road", "No. 3, Rassagala Road, Balangoda", "0452223344", "active", 6000, intPtr(1), "2024-01-20T00:00:00Z"},
	}

	for _, b := range rawBusinesses {
		parsedTime, _ := time.Parse(time.RFC3339, b.createdAt)
		if parsedTime.IsZero() {
			parsedTime = now
		}
		m.businesses = append(m.businesses, Business{
			ID:                  b.id,
			RegistrationNumber:  b.regNo,
			BusinessName:        b.name,
			OwnerName:           b.owner,
			OwnerIDNumber:       b.nic,
			BusinessType:        b.bType,
			CategorySinhalaName: b.sinhala,
			CategoryID:          b.catID,
			Price:               b.price,
			Ward:                b.ward,
			Address:             b.addr,
			ContactNumber:       b.phone,
			Status:              b.status,
			CreatedAt:           parsedTime,
			UpdatedAt:           parsedTime,
		})
	}

	// Payments across 2024, 2025, 2026
	type pSeed struct {
		id, bID, bName, regNo, bType string
		year                         int
		amt                          float64
		status                       string
		payDate, recNo, notes        *string
	}

	pDate := func(s string) *string { return &s }

	pData := []pSeed{
		// 2026
		{"PAY-2026-001", "biz-001", "Balangoda Commercial Hub", "BAL-BUS-2024-001", "General Trade / Retail", 2026, 4500, "paid", pDate("2026-02-14"), pDate("REC-2026-0841"), pDate("Annual fee paid in full via counter cash payment.")},
		{"PAY-2026-002", "biz-002", "K. G. Perera General Store", "BAL-BUS-2024-002", "Retail Shops", 2026, 2500, "paid", pDate("2026-01-28"), pDate("REC-2026-0412"), pDate("Direct bank transfer payment confirmed.")},
		{"PAY-2026-003", "biz-003", "Balangoda Bakery & Sweets", "BAL-BUS-2024-003", "Bakeries", 2026, 6500, "unpaid", nil, nil, pDate("First payment notice issued in January 2026.")},
		{"PAY-2026-004", "biz-004", "Sunrise Pharmacy (Pvt) Ltd", "BAL-BUS-2024-004", "Pharmacies", 2026, 3200, "paid", pDate("2026-03-05"), pDate("REC-2026-1120"), pDate("Paid at Urban Council revenue counter.")},
		{"PAY-2026-005", "biz-005", "Ratnapura Road Hardware", "BAL-BUS-2024-005", "Hardware Stores", 2026, 10000, "unpaid", nil, nil, pDate("Bill delivered. Awaiting proprietor confirmation.")},
		{"PAY-2026-006", "biz-006", "Lanka Textile Emporium", "BAL-BUS-2024-006", "Clothing Stores", 2026, 6500, "unpaid", nil, nil, pDate("Follow-up reminder scheduled for next week.")},
		{"PAY-2026-007", "biz-007", "City Supermarket (Pvt) Ltd", "BAL-BUS-2024-007", "Supermarkets", 2026, 15600, "paid", pDate("2026-04-02"), pDate("REC-2026-1590"), pDate("Corporate cheque payment cleared.")},
		{"PAY-2026-008", "biz-008", "Green Valley Restaurant", "BAL-BUS-2024-008", "Rice Shops, Restaurants, Tea & Coffee Shops", 2026, 3600, "unpaid", nil, nil, pDate("Payment due date extended on request.")},
		{"PAY-2026-009", "biz-009", "Balangoda IT Solutions", "BAL-BUS-2024-009", "Printing Services", 2026, 2400, "paid", pDate("2026-02-20"), pDate("REC-2026-0955"), pDate("Paid via online government portal.")},
		{"PAY-2026-010", "biz-010", "Saman Guest Inn", "BAL-BUS-2024-010", "Guest Houses", 2026, 6000, "unpaid", nil, nil, pDate("Seasonal assessment pending proprietor review.")},

		// 2025
		{"PAY-2025-001", "biz-001", "Balangoda Commercial Hub", "BAL-BUS-2024-001", "General Trade / Retail", 2025, 4500, "paid", pDate("2025-02-10"), pDate("REC-2025-0720"), pDate("Receipt archived in council ledger.")},
		{"PAY-2025-002", "biz-002", "K. G. Perera General Store", "BAL-BUS-2024-002", "Retail Shops", 2025, 2500, "paid", pDate("2025-01-20"), pDate("REC-2025-0210"), pDate("Paid at counter.")},
		{"PAY-2025-003", "biz-003", "Balangoda Bakery & Sweets", "BAL-BUS-2024-003", "Bakeries", 2025, 6500, "paid", pDate("2025-03-15"), pDate("REC-2025-1034"), pDate("Cash payment.")},
		{"PAY-2025-004", "biz-004", "Sunrise Pharmacy (Pvt) Ltd", "BAL-BUS-2024-004", "Pharmacies", 2025, 3200, "paid", pDate("2025-02-28"), pDate("REC-2025-0899"), pDate("Cheque payment.")},
		{"PAY-2025-007", "biz-007", "City Supermarket (Pvt) Ltd", "BAL-BUS-2024-007", "Supermarkets", 2025, 15600, "paid", pDate("2025-03-30"), pDate("REC-2025-1310"), pDate("Direct deposit.")},

		// 2024
		{"PAY-2024-001", "biz-001", "Balangoda Commercial Hub", "BAL-BUS-2024-001", "General Trade / Retail", 2024, 4500, "paid", pDate("2024-02-15"), pDate("REC-2024-0610"), pDate("Settled in full.")},
		{"PAY-2024-002", "biz-002", "K. G. Perera General Store", "BAL-BUS-2024-002", "Retail Shops", 2024, 2500, "paid", pDate("2024-01-25"), pDate("REC-2024-0150"), pDate("Cash counter.")},
	}

	for _, p := range pData {
		m.payments = append(m.payments, PaymentRecord{
			ID:                 p.id,
			BusinessID:         p.bID,
			BusinessName:       p.bName,
			RegistrationNumber: p.regNo,
			BusinessType:       p.bType,
			FeeYear:            p.year,
			Amount:             p.amt,
			Status:             p.status,
			PaymentDate:        p.payDate,
			ReceiptNumber:      p.recNo,
			Notes:              p.notes,
			CreatedAt:          now,
			UpdatedAt:          now,
		})
	}
}

func (m *memoryRepository) GetBusinesses(filter BusinessFilterParams) ([]Business, int, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	var result []Business
	q := strings.TrimSpace(strings.ToLower(filter.Search))

	for _, b := range m.businesses {
		if q != "" {
			nameMatch := strings.Contains(strings.ToLower(b.BusinessName), q)
			ownerMatch := strings.Contains(strings.ToLower(b.OwnerName), q)
			regMatch := strings.Contains(strings.ToLower(b.RegistrationNumber), q)
			nicMatch := strings.Contains(strings.ToLower(b.OwnerIDNumber), q)
			addrMatch := strings.Contains(strings.ToLower(b.Address), q)
			if !nameMatch && !ownerMatch && !regMatch && !nicMatch && !addrMatch {
				continue
			}
		}

		if filter.Status != "" && filter.Status != "all" && b.Status != filter.Status {
			continue
		}

		if filter.Type != "" && filter.Type != "all" && b.BusinessType != filter.Type {
			continue
		}

		result = append(result, b)
	}

	total := len(result)

	// Sort descending by created_at
	sort.Slice(result, func(i, j int) bool {
		return result[i].CreatedAt.After(result[j].CreatedAt)
	})

	// Pagination
	if filter.Limit > 0 {
		start := (filter.Page - 1) * filter.Limit
		if start < 0 {
			start = 0
		}
		if start >= total {
			return []Business{}, total, nil
		}
		end := start + filter.Limit
		if end > total {
			end = total
		}
		result = result[start:end]
	}

	return result, total, nil
}

func (m *memoryRepository) GetBusinessByID(id string) (*Business, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	for _, b := range m.businesses {
		if b.ID == id || b.RegistrationNumber == id {
			copy := b
			return &copy, nil
		}
	}
	return nil, fmt.Errorf("business not found with identifier %s", id)
}

func (m *memoryRepository) GetBusinessByRegNo(regNo string) (*Business, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	for _, b := range m.businesses {
		if b.RegistrationNumber == regNo {
			copy := b
			return &copy, nil
		}
	}
	return nil, fmt.Errorf("business not found with registration number %s", regNo)
}

func (m *memoryRepository) CreateBusiness(b *Business) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	for _, existing := range m.businesses {
		if existing.RegistrationNumber == b.RegistrationNumber {
			return fmt.Errorf("registration number %s already exists", b.RegistrationNumber)
		}
	}

	if b.CreatedAt.IsZero() {
		b.CreatedAt = time.Now()
	}
	b.UpdatedAt = time.Now()
	m.businesses = append(m.businesses, *b)
	return nil
}

func (m *memoryRepository) UpdateBusiness(b *Business) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	for i, existing := range m.businesses {
		if existing.ID == b.ID {
			b.UpdatedAt = time.Now()
			m.businesses[i] = *b
			return nil
		}
	}
	return fmt.Errorf("business not found with id %s", b.ID)
}

func (m *memoryRepository) DeleteBusiness(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	idx := -1
	for i, b := range m.businesses {
		if b.ID == id {
			idx = i
			break
		}
	}
	if idx == -1 {
		return fmt.Errorf("business not found with id %s", id)
	}

	m.businesses = append(m.businesses[:idx], m.businesses[idx+1:]...)

	// Cascade delete payments
	var remainingPayments []PaymentRecord
	for _, p := range m.payments {
		if p.BusinessID != id {
			remainingPayments = append(remainingPayments, p)
		}
	}
	m.payments = remainingPayments

	return nil
}

func (m *memoryRepository) GetPayments(filter PaymentFilterParams) ([]PaymentRecord, int, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	var result []PaymentRecord
	q := strings.TrimSpace(strings.ToLower(filter.Search))

	for _, p := range m.payments {
		if filter.FeeYear > 0 && p.FeeYear != filter.FeeYear {
			continue
		}

		if q != "" {
			nameMatch := strings.Contains(strings.ToLower(p.BusinessName), q)
			regMatch := strings.Contains(strings.ToLower(p.RegistrationNumber), q)
			recMatch := p.ReceiptNumber != nil && strings.Contains(strings.ToLower(*p.ReceiptNumber), q)
			if !nameMatch && !regMatch && !recMatch {
				continue
			}
		}

		if filter.Status != "" && filter.Status != "all" && p.Status != filter.Status {
			continue
		}

		if filter.Type != "" && filter.Type != "all" && p.BusinessType != filter.Type {
			continue
		}

		if filter.BusinessID != "" && p.BusinessID != filter.BusinessID {
			continue
		}

		result = append(result, p)
	}

	total := len(result)

	sort.Slice(result, func(i, j int) bool {
		return result[i].CreatedAt.After(result[j].CreatedAt)
	})

	if filter.Limit > 0 {
		start := (filter.Page - 1) * filter.Limit
		if start < 0 {
			start = 0
		}
		if start >= total {
			return []PaymentRecord{}, total, nil
		}
		end := start + filter.Limit
		if end > total {
			end = total
		}
		result = result[start:end]
	}

	return result, total, nil
}

func (m *memoryRepository) GetPaymentByID(id string) (*PaymentRecord, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	for _, p := range m.payments {
		if p.ID == id {
			copy := p
			return &copy, nil
		}
	}
	return nil, fmt.Errorf("payment record not found with id %s", id)
}

func (m *memoryRepository) GetPaymentByBusinessAndYear(businessID string, year int) (*PaymentRecord, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	for _, p := range m.payments {
		if p.BusinessID == businessID && p.FeeYear == year {
			copy := p
			return &copy, nil
		}
	}
	return nil, fmt.Errorf("payment record not found for business %s and year %d", businessID, year)
}

func (m *memoryRepository) CreatePayment(p *PaymentRecord) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	for _, existing := range m.payments {
		if existing.BusinessID == p.BusinessID && existing.FeeYear == p.FeeYear {
			return fmt.Errorf("payment record already exists for business %s in fee year %d", p.BusinessID, p.FeeYear)
		}
	}

	if p.CreatedAt.IsZero() {
		p.CreatedAt = time.Now()
	}
	p.UpdatedAt = time.Now()
	m.payments = append(m.payments, *p)
	return nil
}

func (m *memoryRepository) UpdatePayment(p *PaymentRecord) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	for i, existing := range m.payments {
		if existing.ID == p.ID {
			p.UpdatedAt = time.Now()
			m.payments[i] = *p
			return nil
		}
	}
	return fmt.Errorf("payment record not found with id %s", p.ID)
}

func (m *memoryRepository) DeletePayment(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	idx := -1
	for i, p := range m.payments {
		if p.ID == id {
			idx = i
			break
		}
	}
	if idx == -1 {
		return fmt.Errorf("payment record not found with id %s", id)
	}

	m.payments = append(m.payments[:idx], m.payments[idx+1:]...)
	return nil
}

func (m *memoryRepository) GetAvailableYears() ([]int, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	yearMap := make(map[int]bool)
	yearMap[2026] = true
	yearMap[2025] = true
	yearMap[2024] = true

	for _, p := range m.payments {
		yearMap[p.FeeYear] = true
	}

	years := make([]int, 0, len(yearMap))
	for y := range yearMap {
		years = append(years, y)
	}
	sort.Sort(sort.Reverse(sort.IntSlice(years)))
	return years, nil
}

func (m *memoryRepository) GetDashboardStats(year int) (*DashboardStats, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	totalBusinesses := 0
	paidBusinesses := 0
	unpaidBusinesses := 0
	var totalExpected float64
	var totalCollected float64

	for _, p := range m.payments {
		if p.FeeYear == year {
			totalBusinesses++
			totalExpected += p.Amount
			if p.Status == "paid" {
				paidBusinesses++
				totalCollected += p.Amount
			} else {
				unpaidBusinesses++
			}
		}
	}

	var rate float64
	if totalExpected > 0 {
		rate = math.Round((totalCollected/totalExpected)*1000) / 10
	}

	return &DashboardStats{
		TotalBusinesses:  totalBusinesses,
		PaidBusinesses:   paidBusinesses,
		UnpaidBusinesses: unpaidBusinesses,
		TotalCollected:   totalCollected,
		TotalExpected:    totalExpected,
		CollectionRate:   rate,
	}, nil
}

func (m *memoryRepository) GetNextRegistrationNumber(year int) (string, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	prefix := fmt.Sprintf("BAL-BUS-%d-", year)
	maxNum := 0

	for _, b := range m.businesses {
		if strings.HasPrefix(b.RegistrationNumber, prefix) {
			numPart := strings.TrimPrefix(b.RegistrationNumber, prefix)
			if n, err := strconv.Atoi(numPart); err == nil && n > maxNum {
				maxNum = n
			}
		}
	}

	return fmt.Sprintf("BAL-BUS-%d-%03d", year, maxNum+1), nil
}

func (m *memoryRepository) GetNextReceiptNumber(year int) (string, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	prefix := fmt.Sprintf("REC-%d-", year)
	maxNum := 0

	for _, p := range m.payments {
		if p.ReceiptNumber != nil && strings.HasPrefix(*p.ReceiptNumber, prefix) {
			numPart := strings.TrimPrefix(*p.ReceiptNumber, prefix)
			if n, err := strconv.Atoi(numPart); err == nil && n > maxNum {
				maxNum = n
			}
		}
	}

	return fmt.Sprintf("REC-%d-%04d", year, maxNum+1), nil
}

func intPtr(i int) *int {
	return &i
}
