package garbagefee

import "time"

// BusinessStatus represents active or inactive status
type BusinessStatus string

const (
	BusinessStatusActive   BusinessStatus = "active"
	BusinessStatusInactive BusinessStatus = "inactive"
)

// PaymentStatus represents paid or unpaid status
type PaymentStatus string

const (
	PaymentStatusPaid   PaymentStatus = "paid"
	PaymentStatusUnpaid PaymentStatus = "unpaid"
)

// Business represents a registered municipal business in Balangoda UC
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
	Ward                string    `db:"ward" json:"ward"`
	Address             string    `db:"address" json:"address"`
	ContactNumber       string    `db:"contact_number" json:"contactNumber"`
	Status              string    `db:"status" json:"status"` // "active" or "inactive"
	CreatedAt           time.Time `db:"created_at" json:"createdAt"`
	UpdatedAt           time.Time `db:"updated_at" json:"updatedAt"`
}

// PaymentRecord represents an annual garbage collection fee assessment or payment
type PaymentRecord struct {
	ID                 string     `db:"id" json:"id"`
	BusinessID         string     `db:"business_id" json:"businessId"`
	BusinessName       string     `db:"business_name" json:"businessName"`
	RegistrationNumber string     `db:"registration_number" json:"registrationNumber"`
	BusinessType       string     `db:"business_type" json:"businessType"`
	FeeYear            int        `db:"fee_year" json:"feeYear"`
	Amount             float64    `db:"amount" json:"amount"`
	Status             string     `db:"status" json:"status"` // "paid" or "unpaid"
	PaymentDate        *string    `db:"payment_date" json:"paymentDate,omitempty"`
	ReceiptNumber      *string    `db:"receipt_number" json:"receiptNumber,omitempty"`
	Notes              *string    `db:"notes" json:"notes,omitempty"`
	CreatedAt          time.Time  `db:"created_at" json:"createdAt"`
	UpdatedAt          time.Time  `db:"updated_at" json:"updatedAt"`
}

// BusinessCategory represents official gazetted business categories
type BusinessCategory struct {
	ID             int      `json:"id"`
	EnglishName    string   `json:"englishName"`
	SinhalaName    string   `json:"sinhalaName"`
	Price          *float64 `json:"price"` // nil for custom assessed
	FormattedPrice string   `json:"formattedPrice"`
}

// DashboardStats represents top-level collection KPIs
type DashboardStats struct {
	TotalBusinesses  int     `json:"totalBusinesses"`
	PaidBusinesses   int     `json:"paidBusinesses"`
	UnpaidBusinesses int     `json:"unpaidBusinesses"`
	TotalCollected   float64 `json:"totalCollected"`
	TotalExpected    float64 `json:"totalExpected"`
	CollectionRate   float64 `json:"collectionRate"` // percentage 0 - 100
}

// BusinessFeeRecord represents a consolidated record for the dashboard table
type BusinessFeeRecord struct {
	ID                  string  `json:"id"`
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
}

// AnnualRecordItem represents a business's annual fee standing for report generation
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
	PaymentStatus       string  `json:"paymentStatus"` // "paid" or "unpaid"
	PaymentDate         *string `json:"paymentDate,omitempty"`
	BusinessStatus      string  `json:"businessStatus"` // "active" or "inactive"
	ReceiptNumber       *string `json:"receiptNumber,omitempty"`
	Notes               *string `json:"notes,omitempty"`
}

// DashboardResponse represents the response for the dashboard page
type DashboardResponse struct {
	Year           int                 `json:"year"`
	AvailableYears []int               `json:"availableYears"`
	Stats          DashboardStats      `json:"stats"`
	Records        []BusinessFeeRecord `json:"records"`
	BusinessTypes  []string            `json:"businessTypes"`
}

// AnnualRecordsResponse represents the response for the annual records page
type AnnualRecordsResponse struct {
	Year           int                `json:"year"`
	AvailableYears []int              `json:"availableYears"`
	Stats          DashboardStats     `json:"stats"`
	Records        []AnnualRecordItem `json:"records"`
	Total          int                `json:"total"`
}

// CreateBusinessRequest represents request payload to register a business
type CreateBusinessRequest struct {
	BusinessName        string   `json:"businessName"`
	RegistrationNumber  string   `json:"registrationNumber"`
	OwnerName           string   `json:"ownerName"`
	OwnerIDNumber       string   `json:"ownerIdNumber"`
	BusinessType        string   `json:"businessType"`
	CategorySinhalaName string   `json:"categorySinhalaName"`
	CategoryID          *int     `json:"categoryId"`
	Price               *float64 `json:"price"`
	Ward                string   `json:"ward"`
	Address             string   `json:"address"`
	ContactNumber       string   `json:"contactNumber"`
	Status              string   `json:"status"` // defaults to "active"
	FeeYear             *int     `json:"feeYear"` // optional year to register initial assessment for
}

// UpdateBusinessRequest represents request payload to update an existing business
type UpdateBusinessRequest struct {
	BusinessName        *string  `json:"businessName"`
	RegistrationNumber  *string  `json:"registrationNumber"`
	OwnerName           *string  `json:"ownerName"`
	OwnerIDNumber       *string  `json:"ownerIdNumber"`
	BusinessType        *string  `json:"businessType"`
	CategorySinhalaName *string  `json:"categorySinhalaName"`
	CategoryID          *int     `json:"categoryId"`
	Price               *float64 `json:"price"`
	Ward                *string  `json:"ward"`
	Address             *string  `json:"address"`
	ContactNumber       *string  `json:"contactNumber"`
	Status              *string  `json:"status"`
}

// CreatePaymentRequest represents request payload to record a payment
type CreatePaymentRequest struct {
	BusinessID    string   `json:"businessId"`
	FeeYear       int      `json:"feeYear"`
	Amount        float64  `json:"amount"`
	Status        string   `json:"status"` // "paid" or "unpaid"
	PaymentDate   *string  `json:"paymentDate"`
	ReceiptNumber *string  `json:"receiptNumber"`
	Notes         *string  `json:"notes"`
}

// UpdatePaymentRequest represents request payload to update an existing payment
type UpdatePaymentRequest struct {
	Amount        *float64 `json:"amount"`
	Status        *string  `json:"status"`
	PaymentDate   *string  `json:"paymentDate"`
	ReceiptNumber *string  `json:"receiptNumber"`
	Notes         *string  `json:"notes"`
}

// BusinessFilterParams holds query params for filtering businesses
type BusinessFilterParams struct {
	Search string `query:"search"`
	Status string `query:"status"` // "active", "inactive", or "all"
	Type   string `query:"type"`
	Page   int    `query:"page"`
	Limit  int    `query:"limit"`
}

// PaymentFilterParams holds query params for filtering payments
type PaymentFilterParams struct {
	Search     string `query:"search"`
	FeeYear    int    `query:"year"`
	Status     string `query:"status"` // "paid", "unpaid", or "all"
	Type       string `query:"type"`
	BusinessID string `query:"businessId"`
	Page       int    `query:"page"`
	Limit      int    `query:"limit"`
}
