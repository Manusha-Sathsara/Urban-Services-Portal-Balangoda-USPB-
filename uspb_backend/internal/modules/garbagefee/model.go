package garbagefee

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"strings"
	"time"
)

// Domain sentinel errors mapped safely to HTTP status codes in handler.go.
var (
	ErrValidation      = errors.New("validation failed")
	ErrNotFound        = errors.New("record not found")
	ErrConflict        = errors.New("record conflict")
	ErrForbidden       = errors.New("forbidden action")
	ErrAlreadyReversed = errors.New("payment already reversed")
)

const (
	MaxMoneyAmount    = 9999999999.99
	MinFeeYear        = 2000
	DefaultPageLimit  = 50
	MaxPageLimit      = 200
	MaxExportRowLimit = 2000
	MaxTextShortLen   = 100
	MaxTextMedLen     = 150
	MaxTextLongLen    = 255
	MaxNotesLen       = 2000
	RoleAdmin         = "ADMIN"
	RoleFeeOfficer    = "FEE_OFFICER"
)

var (
	oldNICRegex = regexp.MustCompile(`^\d{9}[VXvx]$`)
	newNICRegex = regexp.MustCompile(`^\d{12}$`)
	phoneRegex  = regexp.MustCompile(`^\+?\d{9,15}$`)
)

// ActorContext captures the authenticated caller for RLS, authorization, and audit logging.
type ActorContext struct {
	UserID   int
	Role     string
	SchoolID *int
	IP       string
}

// BusinessStatus represents active or inactive status.
type BusinessStatus string

const (
	BusinessStatusActive   BusinessStatus = "active"
	BusinessStatusInactive BusinessStatus = "inactive"
)

// PaymentStatus represents paid, unpaid, or reversed status.
type PaymentStatus string

const (
	PaymentStatusPaid     PaymentStatus = "paid"
	PaymentStatusUnpaid   PaymentStatus = "unpaid"
	PaymentStatusReversed PaymentStatus = "reversed"
)

// Business represents a registered municipal business in Balangoda UC.
type Business struct {
	ID                  string    `db:"id" json:"id"`
	RegistrationNumber  string    `db:"registration_number" json:"registrationNumber"`
	BusinessName        string    `db:"business_name" json:"businessName"`
	OwnerName           string    `db:"owner_name" json:"ownerName"`
	OwnerIDNumber       string    `db:"owner_id_number" json:"ownerIdNumber"`
	BusinessType        string    `db:"business_type" json:"businessType"`
	CategorySinhalaName string    `db:"category_sinhala_name" json:"categorySinhalaName"`
	CategoryID          *int      `db:"category_id" json:"categoryId,omitempty"`
	Price               float64   `db:"price" json:"price"`
	FeeOverrideReason   *string   `db:"fee_override_reason" json:"feeOverrideReason,omitempty"`
	Ward                string    `db:"ward" json:"ward"`
	Address             string    `db:"address" json:"address"`
	ContactNumber       string    `db:"contact_number" json:"contactNumber"`
	Status              string    `db:"status" json:"status"`
	CreatedBy           *int      `db:"created_by" json:"createdBy,omitempty"`
	UpdatedBy           *int      `db:"updated_by" json:"updatedBy,omitempty"`
	CreatedAt           time.Time `db:"created_at" json:"createdAt"`
	UpdatedAt           time.Time `db:"updated_at" json:"updatedAt"`
}

// PaymentRecord represents an annual garbage collection fee assessment or payment.
type PaymentRecord struct {
	ID                 string     `db:"id" json:"id"`
	BusinessID         string     `db:"business_id" json:"businessId"`
	BusinessName       string     `db:"business_name" json:"businessName"`
	RegistrationNumber string     `db:"registration_number" json:"registrationNumber"`
	BusinessType       string     `db:"business_type" json:"businessType"`
	FeeYear            int        `db:"fee_year" json:"feeYear"`
	Amount             float64    `db:"amount" json:"amount"`
	Status             string     `db:"status" json:"status"` // "paid", "unpaid", or "reversed"
	PaymentDate        *string    `db:"payment_date" json:"paymentDate,omitempty"`
	ReceiptNumber      *string    `db:"receipt_number" json:"receiptNumber,omitempty"`
	Notes              *string    `db:"notes" json:"notes,omitempty"`
	FeeOverrideReason  *string    `db:"fee_override_reason" json:"feeOverrideReason,omitempty"`
	IdempotencyKey     *string    `db:"idempotency_key" json:"idempotencyKey,omitempty"`
	IsReversed         bool       `db:"is_reversed" json:"isReversed"`
	ReversedAt         *time.Time `db:"reversed_at" json:"reversedAt,omitempty"`
	ReversedBy         *int       `db:"reversed_by" json:"reversedBy,omitempty"`
	ReversalReason     *string    `db:"reversal_reason" json:"reversalReason,omitempty"`
	CreatedBy          *int       `db:"created_by" json:"createdBy,omitempty"`
	UpdatedBy          *int       `db:"updated_by" json:"updatedBy,omitempty"`
	CreatedAt          time.Time  `db:"created_at" json:"createdAt"`
	UpdatedAt          time.Time  `db:"updated_at" json:"updatedAt"`
}

// BusinessCategory represents official gazetted business categories.
type BusinessCategory struct {
	ID             int      `db:"id" json:"id"`
	EnglishName    string   `db:"english_name" json:"englishName"`
	SinhalaName    string   `db:"sinhala_name" json:"sinhalaName"`
	Price          *float64 `db:"price" json:"price"` // nil for custom assessed
	FormattedPrice string   `db:"formatted_price" json:"formattedPrice"`
}

// DashboardStats represents top-level collection KPIs.
type DashboardStats struct {
	TotalBusinesses  int     `json:"totalBusinesses"`
	PaidBusinesses   int     `json:"paidBusinesses"`
	UnpaidBusinesses int     `json:"unpaidBusinesses"`
	TotalCollected   float64 `json:"totalCollected"`
	TotalExpected    float64 `json:"totalExpected"`
	CollectionRate   float64 `json:"collectionRate"` // percentage 0 - 100 (amount-based)
}

// BusinessFeeRecord represents a consolidated record for the dashboard table.
type BusinessFeeRecord struct {
	ID                  string  `json:"id"`
	BusinessID          string  `json:"businessId"`
	RegistrationNumber  string  `json:"registrationNumber"`
	BusinessName        string  `json:"businessName"`
	OwnerName           string  `json:"ownerName"`
	OwnerIDNumber       string  `json:"ownerIdNumber"`
	BusinessType        string  `json:"businessType"`
	CategorySinhalaName string  `json:"categorySinhalaName"`
	CategoryID          *int    `json:"categoryId,omitempty"`
	Address             string  `json:"address"`
	ContactNumber       string  `json:"contactNumber"`
	Ward                string  `json:"ward"`
	FeeYear             int     `json:"feeYear"`
	FeeAmount           float64 `json:"feeAmount"`
	Status              string  `json:"status"` // "paid", "unpaid", "overdue"
	PaymentDate         *string `json:"paymentDate,omitempty"`
	ReceiptNumber       *string `json:"receiptNumber,omitempty"`
}

// AnnualRecordItem represents a business's annual fee standing for report generation.
type AnnualRecordItem struct {
	BusinessID          string  `json:"businessId"`
	RegistrationNumber  string  `json:"registrationNumber"`
	BusinessName        string  `json:"businessName"`
	OwnerName           string  `json:"ownerName"`
	OwnerIDNumber       string  `json:"ownerIdNumber"`
	Address             string  `json:"address"`
	ContactNumber       string  `json:"contactNumber"`
	BusinessType        string  `json:"businessType"`
	CategorySinhalaName string  `json:"categorySinhalaName"`
	FeeYear             int     `json:"feeYear"`
	Amount              float64 `json:"amount"`
	PaymentStatus       string  `json:"paymentStatus"` // "paid", "unpaid", "reversed"
	PaymentDate         *string `json:"paymentDate,omitempty"`
	BusinessStatus      string  `json:"businessStatus"` // "active" or "inactive"
	ReceiptNumber       *string `json:"receiptNumber,omitempty"`
	Notes               *string `json:"notes,omitempty"`
}

// DashboardResponse represents the response for the dashboard page.
type DashboardResponse struct {
	Year           int                 `json:"year"`
	AvailableYears []int               `json:"availableYears"`
	Stats          DashboardStats      `json:"stats"`
	Records        []BusinessFeeRecord `json:"records"`
	Total          int                 `json:"total"`
	Page           int                 `json:"page"`
	Limit          int                 `json:"limit"`
	BusinessTypes  []string            `json:"businessTypes"`
}

// AnnualRecordsResponse represents the response for the annual records page.
type AnnualRecordsResponse struct {
	Year           int                `json:"year"`
	AvailableYears []int              `json:"availableYears"`
	Stats          DashboardStats     `json:"stats"`
	Records        []AnnualRecordItem `json:"records"`
	Total          int                `json:"total"`
	Page           int                `json:"page"`
	Limit          int                `json:"limit"`
}

// CreateBusinessRequest represents request payload to register a business.
type CreateBusinessRequest struct {
	BusinessName        string   `json:"businessName"`
	RegistrationNumber  string   `json:"registrationNumber"`
	OwnerName           string   `json:"ownerName"`
	OwnerIDNumber       string   `json:"ownerIdNumber"`
	BusinessType        string   `json:"businessType"`
	CategorySinhalaName string   `json:"categorySinhalaName"`
	CategoryID          *int     `json:"categoryId"`
	Price               *float64 `json:"price"`
	FeeOverrideReason   *string  `json:"feeOverrideReason"`
	Ward                string   `json:"ward"`
	Address             string   `json:"address"`
	ContactNumber       string   `json:"contactNumber"`
	Status              string   `json:"status"`  // defaults to "active"
	FeeYear             *int     `json:"feeYear"` // optional year to register initial assessment for
}

// UpdateBusinessRequest represents request payload to update an existing business.
type UpdateBusinessRequest struct {
	BusinessName        *string  `json:"businessName"`
	RegistrationNumber  *string  `json:"registrationNumber"`
	OwnerName           *string  `json:"ownerName"`
	OwnerIDNumber       *string  `json:"ownerIdNumber"`
	BusinessType        *string  `json:"businessType"`
	CategorySinhalaName *string  `json:"categorySinhalaName"`
	CategoryID          *int     `json:"categoryId"`
	Price               *float64 `json:"price"`
	FeeOverrideReason   *string  `json:"feeOverrideReason"`
	Ward                *string  `json:"ward"`
	Address             *string  `json:"address"`
	ContactNumber       *string  `json:"contactNumber"`
	Status              *string  `json:"status"`
}

// CreatePaymentRequest represents request payload to record a payment.
type CreatePaymentRequest struct {
	BusinessID        string   `json:"businessId"`
	FeeYear           int      `json:"feeYear"`
	Amount            *float64 `json:"amount"`
	Status            string   `json:"status"` // "paid" or "unpaid"
	PaymentDate       *string  `json:"paymentDate"`
	ReceiptNumber     *string  `json:"receiptNumber"`
	Notes             *string  `json:"notes"`
	FeeOverrideReason *string  `json:"feeOverrideReason"`
	IdempotencyKey    string   `json:"idempotencyKey"`
}

// UpdatePaymentRequest represents request payload to update an existing unpaid payment or metadata.
type UpdatePaymentRequest struct {
	Amount            *float64 `json:"amount"`
	Status            *string  `json:"status"`
	PaymentDate       *string  `json:"paymentDate"`
	ReceiptNumber     *string  `json:"receiptNumber"`
	Notes             *string  `json:"notes"`
	FeeOverrideReason *string  `json:"feeOverrideReason"`
}

// ReversePaymentRequest represents request payload for an append-only payment reversal.
type ReversePaymentRequest struct {
	Reason string `json:"reason"`
}

// BusinessFilterParams holds query params for filtering businesses.
type BusinessFilterParams struct {
	Search string `query:"search"`
	Status string `query:"status"` // "active", "inactive", or "all"
	Type   string `query:"type"`
	Page   int    `query:"page"`
	Limit  int    `query:"limit"`
}

// PaymentFilterParams holds query params for filtering payments.
type PaymentFilterParams struct {
	Search          string `query:"search"`
	FeeYear         int    `query:"year"`
	Status          string `query:"status"` // "paid", "unpaid", "reversed", or "all"
	Type            string `query:"type"`
	BusinessID      string `query:"businessId"`
	IncludeReversed bool   `query:"includeReversed"`
	Page            int    `query:"page"`
	Limit           int    `query:"limit"`
}

// DashboardFilterParams holds query params for dashboard retrieval.
type DashboardFilterParams struct {
	Year   int
	Search string
	Status string
	Type   string
	Page   int
	Limit  int
}

// colomboLoc returns the Asia/Colombo fixed offset (+05:30; Sri Lanka has no DST).
func colomboLoc() *time.Location {
	if loc, err := time.LoadLocation("Asia/Colombo"); err == nil {
		return loc
	}
	return time.FixedZone("Asia/Colombo", 5*3600+30*60)
}

func colomboNow() time.Time {
	return time.Now().In(colomboLoc())
}

func colomboToday() string {
	return colomboNow().Format("2006-01-02")
}

func colomboYear() int {
	return colomboNow().Year()
}

// toCents converts a finite monetary float64 into integer cents safely.
func toCents(amount float64) (int64, error) {
	if math.IsNaN(amount) || math.IsInf(amount, 0) {
		return 0, fmt.Errorf("%w: monetary amount must be a finite number", ErrValidation)
	}
	if amount < 0 || amount > MaxMoneyAmount {
		return 0, fmt.Errorf("%w: monetary amount must be between 0 and %.2f", ErrValidation, MaxMoneyAmount)
	}
	scaled := amount * 100
	rounded := math.Round(scaled)
	if math.Abs(scaled-rounded) > 1e-6 {
		return 0, fmt.Errorf("%w: monetary amount cannot have more than 2 decimal places", ErrValidation)
	}
	return int64(rounded), nil
}

func fromCents(cents int64) float64 {
	return float64(cents) / 100.0
}

func validateMoney(amount float64, allowZero bool) (int64, error) {
	cents, err := toCents(amount)
	if err != nil {
		return 0, err
	}
	if !allowZero && cents <= 0 {
		return 0, fmt.Errorf("%w: amount must be greater than 0", ErrValidation)
	}
	return cents, nil
}

func validateFeeYear(year int) error {
	maxYear := colomboYear() + 1
	if year < MinFeeYear || year > maxYear {
		return fmt.Errorf("%w: fee year must be between %d and %d", ErrValidation, MinFeeYear, maxYear)
	}
	return nil
}

func validateDateString(d string) (string, error) {
	trimmed := strings.TrimSpace(d)
	parsed, err := time.Parse("2006-01-02", trimmed)
	if err != nil || parsed.Format("2006-01-02") != trimmed {
		return "", fmt.Errorf("%w: date must use YYYY-MM-DD format", ErrValidation)
	}
	return trimmed, nil
}

func validateOptionalNIC(nic string) (string, error) {
	trimmed := strings.TrimSpace(nic)
	if trimmed == "" {
		return "", nil
	}
	if !oldNICRegex.MatchString(trimmed) && !newNICRegex.MatchString(trimmed) {
		return "", fmt.Errorf("%w: owner NIC must be 9 digits followed by V/X or 12 digits", ErrValidation)
	}
	return strings.ToUpper(trimmed), nil
}

func validatePhone(phone string) (string, error) {
	trimmed := strings.TrimSpace(phone)
	cleaned := strings.NewReplacer(" ", "", "-", "", "(", "", ")", "").Replace(trimmed)
	if !phoneRegex.MatchString(cleaned) {
		return "", fmt.Errorf("%w: contact number must contain 9 to 15 digits", ErrValidation)
	}
	return cleaned, nil
}

func escapeLike(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return r.Replace(s)
}

func normalizePagination(page, limit, maxLimit int) (int, int) {
	if page < 1 {
		page = 1
	}
	if limit <= 0 {
		limit = DefaultPageLimit
	}
	if limit > maxLimit {
		limit = maxLimit
	}
	return page, limit
}

func nullIfEmpty(s *string) *string {
	if s == nil {
		return nil
	}
	t := strings.TrimSpace(*s)
	if t == "" {
		return nil
	}
	return &t
}
