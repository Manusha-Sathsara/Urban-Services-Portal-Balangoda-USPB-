package envcert

import (
	"errors"
	"fmt"
	"net/mail"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	StatusPending         = "PENDING"
	StatusUnderInspection = "UNDER_INSPECTION"
	StatusApproved        = "APPROVED"
	StatusRejected        = "REJECTED"
	StatusExpired         = "EXPIRED"

	DefaultPageLimit      = 20
	MaxPageLimit          = 100
	MaxPageNumber         = 10000
	DefaultExpiryWarnDays = 90
	MaxExpiryWarnDays     = 365
	DefaultValidityYears  = 1
	MinValidityYears      = 1
	MaxValidityYears      = 3

	RoleAdmin      = "ADMIN"
	RoleEnvOfficer = "ENV_OFFICER"

	maxRegistrationNoRunes = 64
	maxBusinessNameRunes   = 255
	maxOwnerNameRunes      = 255
	maxEmailRunes          = 255
	maxAddressRunes        = 1000
	maxWardRunes           = 50
	maxCategoryRunes       = 100
	maxCategorySiRunes     = 150
	maxNotesRunes          = 2000
	maxConditionsSiRunes   = 4000
	maxIdempotencyKeyRunes = 128
	maxSearchRunes         = 120
)

var (
	// ErrValidation marks client input or business-rule validation failures (HTTP 400).
	ErrValidation = errors.New("validation failed")
	// ErrNotFound marks missing records (HTTP 404).
	ErrNotFound = errors.New("environmental certificate not found")
	// ErrConflict marks illegal state transitions or uniqueness conflicts (HTTP 409).
	ErrConflict = errors.New("state transition or record conflict")
	// ErrForbidden marks role-restricted actions (HTTP 403).
	ErrForbidden = errors.New("forbidden")

	oldNICRegex = regexp.MustCompile(`^\d{9}[VXvx]$`)
	newNICRegex = regexp.MustCompile(`^\d{12}$`)
	phoneRegex  = regexp.MustCompile(`^\+?\d{9,15}$`)
)

// ActorContext carries trusted identity metadata extracted from JWT middleware locals.
type ActorContext struct {
	UserID   int
	Role     string
	SchoolID *int
	IP       string
	AuthFlow bool
}

// EnvironmentalCert represents a record in public.env_cert_businesses.
type EnvironmentalCert struct {
	ID                  int        `db:"id" json:"id"`
	RegistrationNo      string     `db:"registration_no" json:"registration_no"`
	BusinessName        string     `db:"business_name" json:"business_name"`
	BusinessNameSi      *string    `db:"business_name_si" json:"business_name_si,omitempty"`
	OwnerName           string     `db:"owner_name" json:"owner_name"`
	OwnerNameSi         *string    `db:"owner_name_si" json:"owner_name_si,omitempty"`
	OwnerNIC            string     `db:"owner_nic" json:"owner_nic"`
	ContactPhone        string     `db:"contact_phone" json:"contact_phone"`
	ContactEmail        *string    `db:"contact_email" json:"contact_email,omitempty"`
	Address             string     `db:"address" json:"address"`
	AddressSi           *string    `db:"address_si" json:"address_si,omitempty"`
	WardNo              *string    `db:"ward_no" json:"ward_no,omitempty"`
	BusinessCategory    string     `db:"business_category" json:"business_category"`
	BusinessCategorySi  *string    `db:"business_category_si" json:"business_category_si,omitempty"`
	SpecialConditionsSi *string    `db:"special_conditions_si" json:"special_conditions_si,omitempty"`
	Status              string     `db:"status" json:"status"`
	ValidityYears       int        `db:"validity_years" json:"validity_years"`
	IssuedDate          *time.Time `db:"issued_date" json:"issued_date,omitempty"`
	ExpiryDate          *time.Time `db:"expiry_date" json:"expiry_date,omitempty"`
	InspectionNotes     *string    `db:"inspection_notes" json:"inspection_notes,omitempty"`
	InspectionDate      *time.Time `db:"inspection_date" json:"inspection_date,omitempty"`
	InspectedBy         *int       `db:"inspected_by" json:"inspected_by,omitempty"`
	RejectionReason     *string    `db:"rejection_reason" json:"rejection_reason,omitempty"`
	RenewalCount        int        `db:"renewal_count" json:"renewal_count"`
	CreatedBy           *int       `db:"created_by" json:"created_by,omitempty"`
	UpdatedBy           *int       `db:"updated_by" json:"updated_by,omitempty"`
	CreatedAt           time.Time  `db:"created_at" json:"created_at"`
	UpdatedAt           time.Time  `db:"updated_at" json:"updated_at"`

	// Computed dynamically (never stored as an enum status)
	IsRenewalDue bool `db:"-" json:"is_renewal_due"`
	IsExpired    bool `db:"-" json:"is_expired"`
}

// EnvCertRenewal represents an immutable append-only record in public.env_cert_renewals.
type EnvCertRenewal struct {
	ID                 int64      `db:"id" json:"id"`
	CertID             int        `db:"cert_id" json:"cert_id"`
	CertificateNo      string     `db:"certificate_no" json:"certificate_no"`
	PreviousIssuedDate *time.Time `db:"previous_issued_date" json:"previous_issued_date,omitempty"`
	PreviousExpiryDate *time.Time `db:"previous_expiry_date" json:"previous_expiry_date,omitempty"`
	NewIssuedDate      time.Time  `db:"new_issued_date" json:"new_issued_date"`
	NewExpiryDate      time.Time  `db:"new_expiry_date" json:"new_expiry_date"`
	ValidityYears      int        `db:"validity_years" json:"validity_years"`
	Notes              *string    `db:"notes" json:"notes,omitempty"`
	RenewedBy          *int       `db:"renewed_by" json:"renewed_by,omitempty"`
	CreatedAt          time.Time  `db:"created_at" json:"created_at"`
}

// CertStats summarizes counts across the environmental certificate pipeline.
type CertStats struct {
	TotalApplications int `db:"total_applications" json:"total_applications"`
	PendingCount      int `db:"pending_count" json:"pending_count"`
	InspectingCount   int `db:"inspecting_count" json:"inspecting_count"`
	ApprovedActive    int `db:"approved_active" json:"approved_active"`
	ExpiringSoonCount int `db:"expiring_soon_count" json:"expiring_soon_count"`
	ExpiredCount      int `db:"expired_count" json:"expired_count"`
	RejectedCount     int `db:"rejected_count" json:"rejected_count"`
}

// CertListFilter specifies pagination and safe filtering criteria.
type CertListFilter struct {
	Statuses []string
	Search   string
	Page     int
	Limit    int
}

// CertListResult wraps paginated certificate records with aggregate stats.
type CertListResult struct {
	Records []EnvironmentalCert `json:"records"`
	Total   int                 `json:"total"`
	Page    int                 `json:"page"`
	Limit   int                 `json:"limit"`
	Stats   *CertStats          `json:"stats,omitempty"`
}

// RenewalHistoryResult wraps paginated append-only renewal records.
type RenewalHistoryResult struct {
	Records []EnvCertRenewal `json:"records"`
	Total   int              `json:"total"`
	Page    int              `json:"page"`
	Limit   int              `json:"limit"`
}

// ExpiryCheckResult summarizes an expiry scan run.
type ExpiryCheckResult struct {
	ExpiredCount int    `json:"expired_count"`
	CheckedDate  string `json:"checked_date"`
}

// CreateCertInput contains client-supplied intake fields.
// Status, RegistrationNo, IssuedDate, ExpiryDate, and CreatedBy are always server-controlled.
type CreateCertInput struct {
	BusinessName        string  `json:"business_name"`
	BusinessNameSi      *string `json:"business_name_si"`
	OwnerName           string  `json:"owner_name"`
	OwnerNameSi         *string `json:"owner_name_si"`
	OwnerNIC            string  `json:"owner_nic"`
	ContactPhone        string  `json:"contact_phone"`
	ContactEmail        *string `json:"contact_email"`
	Address             string  `json:"address"`
	AddressSi           *string `json:"address_si"`
	WardNo              *string `json:"ward_no"`
	BusinessCategory    string  `json:"business_category"`
	BusinessCategorySi  *string `json:"business_category_si"`
	SpecialConditionsSi *string `json:"special_conditions_si"`
	ValidityYears       *int    `json:"validity_years"`
	IdempotencyKey      string  `json:"-"`
}

// UpdateCertInput updates descriptive and Sinhala print fields without mutating workflow status.
type UpdateCertInput struct {
	BusinessName        *string `json:"business_name"`
	BusinessNameSi      *string `json:"business_name_si"`
	OwnerName           *string `json:"owner_name"`
	OwnerNameSi         *string `json:"owner_name_si"`
	OwnerNIC            *string `json:"owner_nic"`
	ContactPhone        *string `json:"contact_phone"`
	ContactEmail        *string `json:"contact_email"`
	Address             *string `json:"address"`
	AddressSi           *string `json:"address_si"`
	WardNo              *string `json:"ward_no"`
	BusinessCategory    *string `json:"business_category"`
	BusinessCategorySi  *string `json:"business_category_si"`
	SpecialConditionsSi *string `json:"special_conditions_si"`
}

// UpdateStatusInput represents a workflow transition request.
type UpdateStatusInput struct {
	Status          string  `json:"status"`
	InspectionNotes *string `json:"inspection_notes"`
	RejectionReason *string `json:"rejection_reason"`
	ValidityYears   *int    `json:"validity_years"`
}

// RenewCertInput represents a renewal request for an expired or expiring-soon certificate.
type RenewCertInput struct {
	ValidityYears  *int    `json:"validity_years"`
	Notes          *string `json:"notes"`
	IdempotencyKey string  `json:"-"`
}

func colomboLocation() *time.Location {
	loc, err := time.LoadLocation("Asia/Colombo")
	if err != nil {
		return time.FixedZone("Asia/Colombo", 5*3600+30*60)
	}
	return loc
}

func colomboToday() time.Time {
	now := time.Now().In(colomboLocation())
	return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
}

func colomboYear() int {
	return time.Now().In(colomboLocation()).Year()
}

func enrichCertComputedFields(cert *EnvironmentalCert, today time.Time) {
	if cert == nil {
		return
	}
	cert.IsRenewalDue = false
	cert.IsExpired = cert.Status == StatusExpired
	if cert.Status != StatusApproved || cert.ExpiryDate == nil {
		return
	}
	exp := time.Date(cert.ExpiryDate.Year(), cert.ExpiryDate.Month(), cert.ExpiryDate.Day(), 0, 0, 0, 0, time.UTC)
	if exp.Before(today) {
		cert.IsExpired = true
		return
	}
	warnCutoff := today.AddDate(0, 0, DefaultExpiryWarnDays)
	if !exp.After(warnCutoff) {
		cert.IsRenewalDue = true
	}
}

// sanitizeSinhalaSafeText validates UTF-8, strips control, BiDi override, and stray
// zero-width characters while strictly PRESERVING U+200D (Zero-Width Joiner), which
// is required for Sinhala rakaranshaya/yansaya conjunct shaping (e.g. ශ්‍රී, මිශ්‍ර, මුද්‍රණ).
func sanitizeSinhalaSafeText(raw string, maxRunes int, allowNewlines bool, fieldLabel string) (string, error) {
	if !utf8.ValidString(raw) {
		return "", fmt.Errorf("%w: %s contains invalid UTF-8 text", ErrValidation, fieldLabel)
	}
	var b strings.Builder
	b.Grow(len(raw))
	for _, r := range raw {
		// Always preserve Sinhala ZWJ conjunct joiner.
		if r == '\u200d' {
			b.WriteRune(r)
			continue
		}
		// Strip BiDi overrides/isolates, directional marks, and extraneous zero-width marks.
		if r == '\u200b' || r == '\u200c' || r == '\u200e' || r == '\u200f' ||
			r == '\u061c' || r == '\ufeff' ||
			(r >= '\u202a' && r <= '\u202e') ||
			(r >= '\u2066' && r <= '\u2069') {
			continue
		}
		if allowNewlines && (r == '\n' || r == '\r') {
			if r == '\n' {
				b.WriteRune('\n')
			}
			continue
		}
		if r == '\t' {
			b.WriteRune(' ')
			continue
		}
		if unicode.IsControl(r) {
			continue
		}
		b.WriteRune(r)
	}
	cleaned := strings.TrimSpace(b.String())
	if utf8.RuneCountInString(cleaned) > maxRunes {
		return "", fmt.Errorf("%w: %s must be at most %d characters", ErrValidation, fieldLabel, maxRunes)
	}
	return cleaned, nil
}

func sanitizeRequiredText(raw string, maxRunes int, allowNewlines bool, fieldLabel string) (string, error) {
	cleaned, err := sanitizeSinhalaSafeText(raw, maxRunes, allowNewlines, fieldLabel)
	if err != nil {
		return "", err
	}
	visible := strings.TrimSpace(strings.ReplaceAll(cleaned, "\u200d", ""))
	if visible == "" {
		return "", fmt.Errorf("%w: %s is required", ErrValidation, fieldLabel)
	}
	return cleaned, nil
}

func sanitizeOptionalText(raw *string, maxRunes int, allowNewlines bool, fieldLabel string) (*string, error) {
	if raw == nil {
		return nil, nil
	}
	cleaned, err := sanitizeSinhalaSafeText(*raw, maxRunes, allowNewlines, fieldLabel)
	if err != nil {
		return nil, err
	}
	if cleaned == "" {
		return nil, nil
	}
	return &cleaned, nil
}

func sanitizeIdempotencyKey(raw string) (string, error) {
	cleaned, err := sanitizeSinhalaSafeText(raw, maxIdempotencyKeyRunes, false, "Idempotency-Key")
	if err != nil {
		return "", err
	}
	return cleaned, nil
}

func validateNIC(raw string) (string, error) {
	cleaned := strings.TrimSpace(raw)
	if !oldNICRegex.MatchString(cleaned) && !newNICRegex.MatchString(cleaned) {
		return "", fmt.Errorf("%w: owner NIC must be 9 digits followed by V/X or 12 digits", ErrValidation)
	}
	return strings.ToUpper(cleaned), nil
}

func validatePhone(raw string) (string, error) {
	cleaned := strings.NewReplacer(" ", "", "-", "", "(", "", ")", "").Replace(strings.TrimSpace(raw))
	if !phoneRegex.MatchString(cleaned) {
		return "", fmt.Errorf("%w: contact phone must contain 9 to 15 digits", ErrValidation)
	}
	return cleaned, nil
}

func validateOptionalEmail(raw *string) (*string, error) {
	if raw == nil {
		return nil, nil
	}
	cleaned := strings.TrimSpace(*raw)
	if cleaned == "" {
		return nil, nil
	}
	if utf8.RuneCountInString(cleaned) > maxEmailRunes {
		return nil, fmt.Errorf("%w: contact email must be at most %d characters", ErrValidation, maxEmailRunes)
	}
	parsed, err := mail.ParseAddress(cleaned)
	if err != nil || parsed.Address != cleaned {
		return nil, fmt.Errorf("%w: contact email is invalid", ErrValidation)
	}
	return &cleaned, nil
}

func validateValidityYears(raw *int, fallback int) (int, error) {
	if raw == nil {
		return fallback, nil
	}
	if *raw < MinValidityYears || *raw > MaxValidityYears {
		return 0, fmt.Errorf("%w: validity period must be between %d and %d years", ErrValidation, MinValidityYears, MaxValidityYears)
	}
	return *raw, nil
}

func normalizeStatus(raw string) (string, error) {
	s := strings.ToUpper(strings.TrimSpace(raw))
	switch s {
	case StatusPending, StatusUnderInspection, StatusApproved, StatusRejected, StatusExpired:
		return s, nil
	default:
		return "", fmt.Errorf("%w: invalid certificate status", ErrValidation)
	}
}

func normalizePagination(page, limit int) (int, int) {
	if page < 1 {
		page = 1
	}
	if page > MaxPageNumber {
		page = MaxPageNumber
	}
	if limit <= 0 {
		limit = DefaultPageLimit
	}
	if limit > MaxPageLimit {
		limit = MaxPageLimit
	}
	return page, limit
}

func maskNICForAudit(nic string) string {
	t := strings.TrimSpace(nic)
	if len(t) <= 4 {
		return "****"
	}
	return "******" + t[len(t)-4:]
}

func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

func sanitizeLogValue(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if r == '\r' || r == '\n' || unicode.IsControl(r) {
			b.WriteRune(' ')
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// isValidManualTransition enforces the Environmental Certificate state machine.
// APPROVED -> EXPIRED is reserved for automated/manual expiry scans.
// EXPIRED -> APPROVED is reserved for the transactional Renew endpoint.
func isValidManualTransition(from, to, actorRole string) (bool, error) {
	if from == to {
		return false, fmt.Errorf("%w: certificate is already %s", ErrConflict, to)
	}
	switch from {
	case StatusPending:
		if to == StatusUnderInspection || to == StatusRejected {
			return true, nil
		}
	case StatusUnderInspection:
		if to == StatusApproved || to == StatusRejected {
			return true, nil
		}
	case StatusRejected:
		if to == StatusPending {
			if actorRole != RoleAdmin {
				return false, fmt.Errorf("%w: only system administrators can reopen a rejected application", ErrForbidden)
			}
			return true, nil
		}
	}
	return false, fmt.Errorf("%w: cannot change status from %s to %s", ErrConflict, from, to)
}
