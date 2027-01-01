package envcert

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/BalangodaUC/uspb_backend/pkg/database"
	"github.com/jmoiron/sqlx"
)

const certSelectColumns = `
	id, registration_no,
	business_name, business_name_si,
	owner_name, owner_name_si,
	owner_nic, contact_phone, contact_email,
	address, address_si, ward_no,
	business_category, business_category_si,
	special_conditions_si,
	status, validity_years,
	issued_date, expiry_date,
	inspection_notes, inspection_date, inspected_by,
	rejection_reason, renewal_count,
	created_by, updated_by, created_at, updated_at
`

// Repository defines PostgreSQL persistence operations for Environmental Certificates.
// Every query executes inside database.WithRLS with transaction-local session context.
type Repository interface {
	List(ctx context.Context, actor ActorContext, filter CertListFilter) (*CertListResult, error)
	GetStats(ctx context.Context, actor ActorContext) (*CertStats, error)
	ListApproved(ctx context.Context, actor ActorContext, page, limit int) (*CertListResult, error)
	ListExpiringSoon(ctx context.Context, actor ActorContext, days, page, limit int) (*CertListResult, error)
	GetByID(ctx context.Context, actor ActorContext, id int) (*EnvironmentalCert, error)
	ListRenewals(ctx context.Context, actor ActorContext, certID, page, limit int) (*RenewalHistoryResult, error)
	Create(ctx context.Context, actor ActorContext, input CreateCertInput) (*EnvironmentalCert, bool, error)
	UpdateDetails(ctx context.Context, actor ActorContext, id int, input UpdateCertInput) (*EnvironmentalCert, error)
	UpdateStatus(ctx context.Context, actor ActorContext, id int, input UpdateStatusInput) (*EnvironmentalCert, error)
	Renew(ctx context.Context, actor ActorContext, id int, input RenewCertInput) (*EnvironmentalCert, bool, error)
	FlagExpired(ctx context.Context, actor ActorContext) (*ExpiryCheckResult, error)
}

type repository struct {
	db *sqlx.DB
}

// NewRepository creates a repository backed by PostgreSQL.
func NewRepository(db *sqlx.DB) Repository {
	return &repository{db: db}
}

// NewRepositoryWithEnv verifies migration 000014 tables exist before serving traffic.
func NewRepositoryWithEnv(db *sqlx.DB, appEnv string) (Repository, error) {
	if db == nil {
		return nil, fmt.Errorf("envcert: database connection is nil")
	}
	var count int
	err := db.Get(&count, `
		SELECT COUNT(*)
		FROM information_schema.tables
		WHERE table_schema = 'public'
		  AND table_name IN ('env_cert_businesses', 'env_cert_renewals', 'env_cert_sequences')
	`)
	if err != nil {
		return nil, fmt.Errorf("envcert: database schema verification failed: %w", err)
	}
	if count != 3 {
		return nil, fmt.Errorf("envcert: database schema verification failed (run migration 000014_env_cert_hardening.up.sql): expected 3 environmental certificate tables, found %d (env=%s)", count, appEnv)
	}
	return &repository{db: db}, nil
}

func rlsFromActor(actor ActorContext) database.RLSContext {
	return database.RLSContext{
		UserID:   actor.UserID,
		Role:     actor.Role,
		SchoolID: actor.SchoolID,
		AuthFlow: actor.AuthFlow,
	}
}

func nullableUserID(id int) *int {
	if id <= 0 {
		return nil
	}
	v := id
	return &v
}

func writeAuditLog(ctx context.Context, tx *sqlx.Tx, actor ActorContext, action, targetID string, metadata map[string]any) error {
	metaJSON := []byte("{}")
	if len(metadata) > 0 {
		encoded, err := json.Marshal(metadata)
		if err != nil {
			return fmt.Errorf("marshal audit metadata: %w", err)
		}
		metaJSON = encoded
	}
	_, err := tx.ExecContext(ctx, `
		INSERT INTO audit_logs (actor_user_id, action, target_type, target_id, ip_address, metadata)
		VALUES ($1, $2, 'env_cert_business', $3, $4, $5::jsonb)
	`, nullableUserID(actor.UserID), action, targetID, actor.IP, string(metaJSON))
	return err
}

func nextSequenceNo(ctx context.Context, tx *sqlx.Tx, seqType string, year int) (string, error) {
	var seq int
	err := tx.GetContext(ctx, &seq, `
		INSERT INTO env_cert_sequences (seq_type, cert_year, last_val)
		VALUES ($1, $2, 1)
		ON CONFLICT (seq_type, cert_year)
		DO UPDATE SET last_val = env_cert_sequences.last_val + 1
		RETURNING last_val
	`, seqType, year)
	if err != nil {
		return "", fmt.Errorf("allocate sequence: %w", err)
	}
	return fmt.Sprintf("ENV-BAL-%d-%04d", year, seq), nil
}

func queryStatsTx(ctx context.Context, tx *sqlx.Tx, today time.Time) (*CertStats, error) {
	warnCutoff := today.AddDate(0, 0, DefaultExpiryWarnDays)
	var stats CertStats
	err := tx.GetContext(ctx, &stats, `
		SELECT
			COUNT(*) AS total_applications,
			COUNT(*) FILTER (WHERE status = 'PENDING') AS pending_count,
			COUNT(*) FILTER (WHERE status = 'UNDER_INSPECTION') AS inspecting_count,
			COUNT(*) FILTER (WHERE status = 'APPROVED' AND expiry_date >= $1::DATE) AS approved_active,
			COUNT(*) FILTER (WHERE status = 'APPROVED' AND expiry_date BETWEEN $1::DATE AND $2::DATE) AS expiring_soon_count,
			COUNT(*) FILTER (WHERE status = 'EXPIRED' OR (status = 'APPROVED' AND expiry_date < $1::DATE)) AS expired_count,
			COUNT(*) FILTER (WHERE status = 'REJECTED') AS rejected_count
		FROM env_cert_businesses
	`, today.Format("2006-01-02"), warnCutoff.Format("2006-01-02"))
	if err != nil {
		return nil, err
	}
	return &stats, nil
}

func (r *repository) GetStats(ctx context.Context, actor ActorContext) (*CertStats, error) {
	today := colomboToday()
	var stats *CertStats
	err := database.WithRLS(ctx, r.db, rlsFromActor(actor), func(tx *sqlx.Tx) error {
		var qErr error
		stats, qErr = queryStatsTx(ctx, tx, today)
		return qErr
	})
	return stats, err
}

func (r *repository) List(ctx context.Context, actor ActorContext, filter CertListFilter) (*CertListResult, error) {
	today := colomboToday()
	var result CertListResult
	result.Page = filter.Page
	result.Limit = filter.Limit
	result.Records = []EnvironmentalCert{}

	whereParts := []string{"1 = 1"}
	args := []any{}
	argIdx := 1

	if len(filter.Statuses) > 0 {
		placeholders := make([]string, len(filter.Statuses))
		for i, st := range filter.Statuses {
			placeholders[i] = fmt.Sprintf("$%d::env_cert_status", argIdx)
			args = append(args, st)
			argIdx++
		}
		whereParts = append(whereParts, fmt.Sprintf("status IN (%s)", strings.Join(placeholders, ", ")))
	}
	if filter.Search != "" {
		pattern := "%" + escapeLike(filter.Search) + "%"
		whereParts = append(whereParts, fmt.Sprintf(
			`(registration_no ILIKE $%d ESCAPE '\' OR business_name ILIKE $%d ESCAPE '\' OR COALESCE(business_name_si, '') ILIKE $%d ESCAPE '\' OR owner_name ILIKE $%d ESCAPE '\' OR COALESCE(owner_name_si, '') ILIKE $%d ESCAPE '\' OR owner_nic ILIKE $%d ESCAPE '\' OR business_category ILIKE $%d ESCAPE '\')`,
			argIdx, argIdx, argIdx, argIdx, argIdx, argIdx, argIdx,
		))
		args = append(args, pattern)
		argIdx++
	}

	whereSQL := strings.Join(whereParts, " AND ")
	offset := (filter.Page - 1) * filter.Limit

	err := database.WithRLS(ctx, r.db, rlsFromActor(actor), func(tx *sqlx.Tx) error {
		countSQL := `SELECT COUNT(*) FROM env_cert_businesses WHERE ` + whereSQL
		if err := tx.GetContext(ctx, &result.Total, countSQL, args...); err != nil {
			return err
		}

		listArgs := append(append([]any{}, args...), filter.Limit, offset)
		listSQL := fmt.Sprintf(
			`SELECT %s FROM env_cert_businesses WHERE %s ORDER BY created_at DESC, id DESC LIMIT $%d OFFSET $%d`,
			certSelectColumns, whereSQL, argIdx, argIdx+1,
		)
		if err := tx.SelectContext(ctx, &result.Records, listSQL, listArgs...); err != nil {
			return err
		}

		stats, err := queryStatsTx(ctx, tx, today)
		if err != nil {
			return err
		}
		result.Stats = stats
		return nil
	})
	if err != nil {
		return nil, err
	}
	for i := range result.Records {
		enrichCertComputedFields(&result.Records[i], today)
	}
	return &result, nil
}

func (r *repository) ListApproved(ctx context.Context, actor ActorContext, page, limit int) (*CertListResult, error) {
	today := colomboToday()
	todayStr := today.Format("2006-01-02")
	offset := (page - 1) * limit
	result := CertListResult{
		Records: []EnvironmentalCert{},
		Page:    page,
		Limit:   limit,
	}

	err := database.WithRLS(ctx, r.db, rlsFromActor(actor), func(tx *sqlx.Tx) error {
		if err := tx.GetContext(ctx, &result.Total, `
			SELECT COUNT(*)
			FROM env_cert_businesses
			WHERE status = 'APPROVED' AND expiry_date >= $1::DATE
		`, todayStr); err != nil {
			return err
		}
		query := fmt.Sprintf(`
			SELECT %s
			FROM env_cert_businesses
			WHERE status = 'APPROVED' AND expiry_date >= $1::DATE
			ORDER BY issued_date DESC NULLS LAST, id DESC
			LIMIT $2 OFFSET $3
		`, certSelectColumns)
		return tx.SelectContext(ctx, &result.Records, query, todayStr, limit, offset)
	})
	if err != nil {
		return nil, err
	}
	for i := range result.Records {
		enrichCertComputedFields(&result.Records[i], today)
	}
	return &result, nil
}

func (r *repository) ListExpiringSoon(ctx context.Context, actor ActorContext, days, page, limit int) (*CertListResult, error) {
	today := colomboToday()
	todayStr := today.Format("2006-01-02")
	cutoffStr := today.AddDate(0, 0, days).Format("2006-01-02")
	offset := (page - 1) * limit
	result := CertListResult{
		Records: []EnvironmentalCert{},
		Page:    page,
		Limit:   limit,
	}

	err := database.WithRLS(ctx, r.db, rlsFromActor(actor), func(tx *sqlx.Tx) error {
		if err := tx.GetContext(ctx, &result.Total, `
			SELECT COUNT(*)
			FROM env_cert_businesses
			WHERE status = 'EXPIRED'
			   OR (status = 'APPROVED' AND expiry_date IS NOT NULL AND expiry_date <= $1::DATE)
		`, cutoffStr); err != nil {
			return err
		}
		query := fmt.Sprintf(`
			SELECT %s
			FROM env_cert_businesses
			WHERE status = 'EXPIRED'
			   OR (status = 'APPROVED' AND expiry_date IS NOT NULL AND expiry_date <= $1::DATE)
			ORDER BY
				CASE WHEN status = 'EXPIRED' OR expiry_date < $2::DATE THEN 0 ELSE 1 END,
				expiry_date ASC NULLS LAST,
				id DESC
			LIMIT $3 OFFSET $4
		`, certSelectColumns)
		return tx.SelectContext(ctx, &result.Records, query, cutoffStr, todayStr, limit, offset)
	})
	if err != nil {
		return nil, err
	}
	for i := range result.Records {
		enrichCertComputedFields(&result.Records[i], today)
	}
	return &result, nil
}

func (r *repository) GetByID(ctx context.Context, actor ActorContext, id int) (*EnvironmentalCert, error) {
	today := colomboToday()
	var cert EnvironmentalCert
	err := database.WithRLS(ctx, r.db, rlsFromActor(actor), func(tx *sqlx.Tx) error {
		query := fmt.Sprintf(`SELECT %s FROM env_cert_businesses WHERE id = $1`, certSelectColumns)
		return tx.GetContext(ctx, &cert, query, id)
	})
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	enrichCertComputedFields(&cert, today)
	return &cert, nil
}

func (r *repository) ListRenewals(ctx context.Context, actor ActorContext, certID, page, limit int) (*RenewalHistoryResult, error) {
	offset := (page - 1) * limit
	res := RenewalHistoryResult{
		Records: []EnvCertRenewal{},
		Page:    page,
		Limit:   limit,
	}
	err := database.WithRLS(ctx, r.db, rlsFromActor(actor), func(tx *sqlx.Tx) error {
		var exists bool
		if err := tx.GetContext(ctx, &exists, `SELECT EXISTS(SELECT 1 FROM env_cert_businesses WHERE id = $1)`, certID); err != nil {
			return err
		}
		if !exists {
			return ErrNotFound
		}
		if err := tx.GetContext(ctx, &res.Total, `SELECT COUNT(*) FROM env_cert_renewals WHERE cert_id = $1`, certID); err != nil {
			return err
		}
		return tx.SelectContext(ctx, &res.Records, `
			SELECT id, cert_id, certificate_no, previous_issued_date, previous_expiry_date,
			       new_issued_date, new_expiry_date, validity_years, notes, renewed_by, created_at
			FROM env_cert_renewals
			WHERE cert_id = $1
			ORDER BY created_at DESC, id DESC
			LIMIT $2 OFFSET $3
		`, certID, limit, offset)
	})
	if err != nil {
		return nil, err
	}
	return &res, nil
}

func (r *repository) Create(ctx context.Context, actor ActorContext, input CreateCertInput) (*EnvironmentalCert, bool, error) {
	today := colomboToday()
	year := colomboYear()
	validityYears := DefaultValidityYears
	if input.ValidityYears != nil {
		validityYears = *input.ValidityYears
	}
	var idemPtr *string
	if input.IdempotencyKey != "" {
		k := input.IdempotencyKey
		idemPtr = &k
	}

	var cert EnvironmentalCert
	replayed := false
	err := database.WithRLS(ctx, r.db, rlsFromActor(actor), func(tx *sqlx.Tx) error {
		if idemPtr != nil {
			// Serialize concurrent requests sharing an Idempotency-Key before touching sequences.
			if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtext('envcert_create:' || $1))`, *idemPtr); err != nil {
				return err
			}
			query := fmt.Sprintf(`SELECT %s FROM env_cert_businesses WHERE idempotency_key = $1`, certSelectColumns)
			if err := tx.GetContext(ctx, &cert, query, *idemPtr); err == nil {
				sameActor := (cert.CreatedBy == nil && actor.UserID <= 0) ||
					(cert.CreatedBy != nil && *cert.CreatedBy == actor.UserID)
				if !sameActor || cert.BusinessName != input.BusinessName || cert.OwnerNIC != input.OwnerNIC {
					return fmt.Errorf("%w: Idempotency-Key was already used for a different certificate application", ErrConflict)
				}
				replayed = true
				return nil
			} else if !errors.Is(err, sql.ErrNoRows) {
				return err
			}
		}

		regNo, err := nextSequenceNo(ctx, tx, "APP", year)
		if err != nil {
			return err
		}

		insertSQL := fmt.Sprintf(`
			INSERT INTO env_cert_businesses (
				registration_no,
				business_name, business_name_si,
				owner_name, owner_name_si,
				owner_nic, contact_phone, contact_email,
				address, address_si, ward_no,
				business_category, business_category_si,
				special_conditions_si,
				status, validity_years,
				idempotency_key, created_by, updated_by
			) VALUES (
				$1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14,
				'PENDING', $15, $16, $17, $17
			)
			RETURNING %s
		`, certSelectColumns)

		if err := tx.GetContext(ctx, &cert, insertSQL,
			regNo,
			input.BusinessName, input.BusinessNameSi,
			input.OwnerName, input.OwnerNameSi,
			input.OwnerNIC, input.ContactPhone, input.ContactEmail,
			input.Address, input.AddressSi, input.WardNo,
			input.BusinessCategory, input.BusinessCategorySi,
			input.SpecialConditionsSi,
			validityYears,
			idemPtr, nullableUserID(actor.UserID),
		); err != nil {
			return err
		}

		return writeAuditLog(ctx, tx, actor, "ENV_CERT_CREATED", strconv.Itoa(cert.ID), map[string]any{
			"registration_no": cert.RegistrationNo,
			"category":        cert.BusinessCategory,
			"validity_years":  cert.ValidityYears,
			"has_sinhala":     cert.BusinessNameSi != nil && *cert.BusinessNameSi != "",
		})
	})
	if err != nil {
		return nil, false, err
	}
	enrichCertComputedFields(&cert, today)
	return &cert, replayed, nil
}

func (r *repository) UpdateDetails(ctx context.Context, actor ActorContext, id int, input UpdateCertInput) (*EnvironmentalCert, error) {
	today := colomboToday()
	var cert EnvironmentalCert
	err := database.WithRLS(ctx, r.db, rlsFromActor(actor), func(tx *sqlx.Tx) error {
		var existing EnvironmentalCert
		lockSQL := fmt.Sprintf(`SELECT %s FROM env_cert_businesses WHERE id = $1 FOR UPDATE`, certSelectColumns)
		if err := tx.GetContext(ctx, &existing, lockSQL, id); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}

		businessName := existing.BusinessName
		if input.BusinessName != nil {
			businessName = *input.BusinessName
		}
		businessNameSi := existing.BusinessNameSi
		if input.BusinessNameSi != nil {
			businessNameSi = emptyToNil(*input.BusinessNameSi)
		}
		ownerName := existing.OwnerName
		if input.OwnerName != nil {
			ownerName = *input.OwnerName
		}
		ownerNameSi := existing.OwnerNameSi
		if input.OwnerNameSi != nil {
			ownerNameSi = emptyToNil(*input.OwnerNameSi)
		}
		ownerNIC := existing.OwnerNIC
		if input.OwnerNIC != nil {
			ownerNIC = *input.OwnerNIC
		}
		contactPhone := existing.ContactPhone
		if input.ContactPhone != nil {
			contactPhone = *input.ContactPhone
		}
		contactEmail := existing.ContactEmail
		if input.ContactEmail != nil {
			contactEmail = emptyToNil(*input.ContactEmail)
		}
		address := existing.Address
		if input.Address != nil {
			address = *input.Address
		}
		addressSi := existing.AddressSi
		if input.AddressSi != nil {
			addressSi = emptyToNil(*input.AddressSi)
		}
		wardNo := existing.WardNo
		if input.WardNo != nil {
			wardNo = emptyToNil(*input.WardNo)
		}
		category := existing.BusinessCategory
		if input.BusinessCategory != nil {
			category = *input.BusinessCategory
		}
		categorySi := existing.BusinessCategorySi
		if input.BusinessCategorySi != nil {
			categorySi = emptyToNil(*input.BusinessCategorySi)
		}
		specialCondSi := existing.SpecialConditionsSi
		if input.SpecialConditionsSi != nil {
			specialCondSi = emptyToNil(*input.SpecialConditionsSi)
		}

		// Protect issued/expired legal identity & Gazette conditions: only ADMIN can modify them.
		// ENV_OFFICER can still correct *_si print typos and contact details.
		isIssuedOrExpired := existing.Status == StatusApproved || existing.Status == StatusExpired
		coreChanged := businessName != existing.BusinessName ||
			ownerName != existing.OwnerName ||
			ownerNIC != existing.OwnerNIC ||
			address != existing.Address ||
			derefStr(wardNo) != derefStr(existing.WardNo) ||
			category != existing.BusinessCategory ||
			derefStr(specialCondSi) != derefStr(existing.SpecialConditionsSi)
		if isIssuedOrExpired && coreChanged && actor.Role != RoleAdmin {
			return fmt.Errorf("%w: only system administrators can edit legal identity, category, or special conditions on issued or expired certificates", ErrForbidden)
		}

		changed := map[string]any{}
		recordChange := func(field, oldVal, newVal string) {
			if oldVal != newVal {
				changed[field] = map[string]string{"from": oldVal, "to": newVal}
			}
		}
		recordChange("business_name", existing.BusinessName, businessName)
		recordChange("business_name_si", derefStr(existing.BusinessNameSi), derefStr(businessNameSi))
		recordChange("owner_name", existing.OwnerName, ownerName)
		recordChange("owner_name_si", derefStr(existing.OwnerNameSi), derefStr(ownerNameSi))
		if existing.OwnerNIC != ownerNIC {
			changed["owner_nic"] = map[string]string{
				"from": maskNICForAudit(existing.OwnerNIC),
				"to":   maskNICForAudit(ownerNIC),
			}
		}
		recordChange("contact_phone", existing.ContactPhone, contactPhone)
		recordChange("contact_email", derefStr(existing.ContactEmail), derefStr(contactEmail))
		recordChange("address", existing.Address, address)
		recordChange("address_si", derefStr(existing.AddressSi), derefStr(addressSi))
		recordChange("ward_no", derefStr(existing.WardNo), derefStr(wardNo))
		recordChange("business_category", existing.BusinessCategory, category)
		recordChange("business_category_si", derefStr(existing.BusinessCategorySi), derefStr(categorySi))
		recordChange("special_conditions_si", derefStr(existing.SpecialConditionsSi), derefStr(specialCondSi))

		updateSQL := fmt.Sprintf(`
			UPDATE env_cert_businesses
			SET business_name = $1,
			    business_name_si = $2,
			    owner_name = $3,
			    owner_name_si = $4,
			    owner_nic = $5,
			    contact_phone = $6,
			    contact_email = $7,
			    address = $8,
			    address_si = $9,
			    ward_no = $10,
			    business_category = $11,
			    business_category_si = $12,
			    special_conditions_si = $13,
			    updated_by = $14,
			    updated_at = NOW()
			WHERE id = $15
			RETURNING %s
		`, certSelectColumns)

		if err := tx.GetContext(ctx, &cert, updateSQL,
			businessName, businessNameSi,
			ownerName, ownerNameSi,
			ownerNIC, contactPhone, contactEmail,
			address, addressSi, wardNo,
			category, categorySi,
			specialCondSi,
			nullableUserID(actor.UserID), id,
		); err != nil {
			return err
		}

		return writeAuditLog(ctx, tx, actor, "ENV_CERT_UPDATED", strconv.Itoa(cert.ID), map[string]any{
			"registration_no": cert.RegistrationNo,
			"changed_fields":  changed,
			"has_sinhala":     cert.BusinessNameSi != nil && *cert.BusinessNameSi != "",
		})
	})
	if err != nil {
		return nil, err
	}
	enrichCertComputedFields(&cert, today)
	return &cert, nil
}

func (r *repository) UpdateStatus(ctx context.Context, actor ActorContext, id int, input UpdateStatusInput) (*EnvironmentalCert, error) {
	today := colomboToday()
	todayStr := today.Format("2006-01-02")
	var cert EnvironmentalCert

	err := database.WithRLS(ctx, r.db, rlsFromActor(actor), func(tx *sqlx.Tx) error {
		var existing EnvironmentalCert
		lockSQL := fmt.Sprintf(`SELECT %s FROM env_cert_businesses WHERE id = $1 FOR UPDATE`, certSelectColumns)
		if err := tx.GetContext(ctx, &existing, lockSQL, id); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}

		if ok, err := isValidManualTransition(existing.Status, input.Status, actor.Role); !ok {
			return err
		}

		notes := existing.InspectionNotes
		if input.InspectionNotes != nil {
			notes = input.InspectionNotes
		}
		rejectionReason := existing.RejectionReason
		inspDate := existing.InspectionDate
		inspBy := existing.InspectedBy
		issuedDate := existing.IssuedDate
		expiryDate := existing.ExpiryDate
		validityYears := existing.ValidityYears

		switch input.Status {
		case StatusUnderInspection:
			inspDate = &today
			inspBy = nullableUserID(actor.UserID)
		case StatusApproved:
			if input.ValidityYears != nil {
				validityYears = *input.ValidityYears
			}
			exp := today.AddDate(validityYears, 0, 0)
			issuedDate = &today
			expiryDate = &exp
			if inspDate == nil {
				inspDate = &today
			}
			inspBy = nullableUserID(actor.UserID)
			rejectionReason = nil
		case StatusRejected:
			rejectionReason = input.RejectionReason
			if inspDate == nil {
				inspDate = &today
			}
			inspBy = nullableUserID(actor.UserID)
		case StatusPending:
			// ADMIN reopening a rejected application resets stale decision fields while preserving audit trail.
			rejectionReason = nil
			issuedDate = nil
			expiryDate = nil
			inspDate = nil
			inspBy = nil
			if input.InspectionNotes != nil {
				notes = input.InspectionNotes
			} else if input.RejectionReason != nil {
				notes = input.RejectionReason
			}
		}

		updateSQL := fmt.Sprintf(`
			UPDATE env_cert_businesses
			SET status = $1::env_cert_status,
			    inspection_notes = $2,
			    inspection_date = $3,
			    inspected_by = $4,
			    rejection_reason = $5,
			    validity_years = $6,
			    issued_date = $7,
			    expiry_date = $8,
			    updated_by = $9,
			    updated_at = NOW()
			WHERE id = $10 AND status = $11::env_cert_status
			RETURNING %s
		`, certSelectColumns)

		if err := tx.GetContext(ctx, &cert, updateSQL,
			input.Status, notes, inspDate, inspBy, rejectionReason,
			validityYears, issuedDate, expiryDate,
			nullableUserID(actor.UserID), id, existing.Status,
		); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return fmt.Errorf("%w: certificate status changed concurrently; please refresh", ErrConflict)
			}
			return err
		}

		meta := map[string]any{
			"registration_no": cert.RegistrationNo,
			"from_status":     existing.Status,
			"to_status":       cert.Status,
			"effective_date":  todayStr,
		}
		if cert.Status == StatusApproved && cert.ExpiryDate != nil {
			meta["validity_years"] = cert.ValidityYears
			meta["expiry_date"] = cert.ExpiryDate.Format("2006-01-02")
		}
		if cert.Status == StatusRejected && cert.RejectionReason != nil {
			meta["reason"] = *cert.RejectionReason
		}
		if existing.Status == StatusRejected && cert.Status == StatusPending {
			meta["previous_rejection_reason"] = derefStr(existing.RejectionReason)
			meta["previous_inspection_notes"] = derefStr(existing.InspectionNotes)
		}
		return writeAuditLog(ctx, tx, actor, "ENV_CERT_STATUS_UPDATED", strconv.Itoa(cert.ID), meta)
	})
	if err != nil {
		return nil, err
	}
	enrichCertComputedFields(&cert, today)
	return &cert, nil
}

func (r *repository) Renew(ctx context.Context, actor ActorContext, id int, input RenewCertInput) (*EnvironmentalCert, bool, error) {
	today := colomboToday()
	warnCutoff := today.AddDate(0, 0, DefaultExpiryWarnDays)
	validityYears := DefaultValidityYears
	if input.ValidityYears != nil {
		validityYears = *input.ValidityYears
	}
	var idemPtr *string
	if input.IdempotencyKey != "" {
		k := input.IdempotencyKey
		idemPtr = &k
	}

	var cert EnvironmentalCert
	replayed := false
	err := database.WithRLS(ctx, r.db, rlsFromActor(actor), func(tx *sqlx.Tx) error {
		if idemPtr != nil {
			if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtext('envcert_renew:' || $1))`, *idemPtr); err != nil {
				return err
			}
			var existingRenewal struct {
				CertID        int  `db:"cert_id"`
				ValidityYears int  `db:"validity_years"`
				RenewedBy     *int `db:"renewed_by"`
			}
			err := tx.GetContext(ctx, &existingRenewal, `
				SELECT cert_id, validity_years, renewed_by
				FROM env_cert_renewals
				WHERE idempotency_key = $1
			`, *idemPtr)
			if err == nil {
				sameActor := (existingRenewal.RenewedBy == nil && actor.UserID <= 0) ||
					(existingRenewal.RenewedBy != nil && *existingRenewal.RenewedBy == actor.UserID)
				if !sameActor || existingRenewal.CertID != id || existingRenewal.ValidityYears != validityYears {
					return fmt.Errorf("%w: idempotency key already used for a different renewal request", ErrConflict)
				}
				query := fmt.Sprintf(`SELECT %s FROM env_cert_businesses WHERE id = $1`, certSelectColumns)
				replayed = true
				return tx.GetContext(ctx, &cert, query, id)
			} else if !errors.Is(err, sql.ErrNoRows) {
				return err
			}
		}

		var existing EnvironmentalCert
		lockSQL := fmt.Sprintf(`SELECT %s FROM env_cert_businesses WHERE id = $1 FOR UPDATE`, certSelectColumns)
		if err := tx.GetContext(ctx, &existing, lockSQL, id); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}

		eligible := existing.Status == StatusExpired
		if existing.Status == StatusApproved && existing.ExpiryDate != nil {
			exp := time.Date(existing.ExpiryDate.Year(), existing.ExpiryDate.Month(), existing.ExpiryDate.Day(), 0, 0, 0, 0, time.UTC)
			eligible = !exp.After(warnCutoff)
		}
		if !eligible {
			return fmt.Errorf("%w: only expired certificates or active certificates expiring within %d days can be renewed", ErrConflict, DefaultExpiryWarnDays)
		}

		newIssued := today
		newExpiry := newIssued.AddDate(validityYears, 0, 0)
		// Preserve unexpired remaining validity days when renewing early (before expiry date).
		if existing.Status == StatusApproved && existing.ExpiryDate != nil {
			exp := time.Date(existing.ExpiryDate.Year(), existing.ExpiryDate.Month(), existing.ExpiryDate.Day(), 0, 0, 0, 0, time.UTC)
			if !exp.Before(today) {
				newExpiry = exp.AddDate(validityYears, 0, 0)
			}
		}

		if _, err := tx.ExecContext(ctx, `
			INSERT INTO env_cert_renewals (
				cert_id, certificate_no, previous_issued_date, previous_expiry_date,
				new_issued_date, new_expiry_date, validity_years, notes, idempotency_key, renewed_by
			) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		`,
			existing.ID, existing.RegistrationNo, existing.IssuedDate, existing.ExpiryDate,
			newIssued, newExpiry, validityYears, input.Notes, idemPtr, nullableUserID(actor.UserID),
		); err != nil {
			return err
		}

		updateSQL := fmt.Sprintf(`
			UPDATE env_cert_businesses
			SET status = 'APPROVED',
			    validity_years = $1,
			    issued_date = $2,
			    expiry_date = $3,
			    renewal_count = renewal_count + 1,
			    rejection_reason = NULL,
			    updated_by = $4,
			    updated_at = NOW()
			WHERE id = $5
			RETURNING %s
		`, certSelectColumns)

		if err := tx.GetContext(ctx, &cert, updateSQL,
			validityYears, newIssued, newExpiry, nullableUserID(actor.UserID), existing.ID,
		); err != nil {
			return err
		}

		return writeAuditLog(ctx, tx, actor, "ENV_CERT_RENEWED", strconv.Itoa(cert.ID), map[string]any{
			"registration_no": cert.RegistrationNo,
			"new_issued_date": newIssued.Format("2006-01-02"),
			"new_expiry_date": newExpiry.Format("2006-01-02"),
			"validity_years":  validityYears,
			"renewal_count":   cert.RenewalCount,
		})
	})
	if err != nil {
		return nil, false, err
	}
	enrichCertComputedFields(&cert, today)
	return &cert, replayed, nil
}

func (r *repository) FlagExpired(ctx context.Context, actor ActorContext) (*ExpiryCheckResult, error) {
	today := colomboToday()
	todayStr := today.Format("2006-01-02")
	var expiredCount int64

	err := database.WithRLS(ctx, r.db, rlsFromActor(actor), func(tx *sqlx.Tx) error {
		res, err := tx.ExecContext(ctx, `
			UPDATE env_cert_businesses
			SET status = 'EXPIRED',
			    updated_by = $1,
			    updated_at = NOW()
			WHERE status = 'APPROVED'
			  AND expiry_date IS NOT NULL
			  AND expiry_date < $2::DATE
		`, nullableUserID(actor.UserID), todayStr)
		if err != nil {
			return err
		}
		affected, affErr := res.RowsAffected()
		if affErr != nil {
			return affErr
		}
		expiredCount = affected

		return writeAuditLog(ctx, tx, actor, "ENV_CERT_EXPIRY_SCAN", "batch", map[string]any{
			"checked_date":  todayStr,
			"expired_count": expiredCount,
			"automated":     actor.UserID <= 0,
		})
	})
	if err != nil {
		return nil, err
	}
	return &ExpiryCheckResult{
		ExpiredCount: int(expiredCount),
		CheckedDate:  todayStr,
	}, nil
}

func emptyToNil(s string) *string {
	t := strings.TrimSpace(s)
	if t == "" {
		return nil
	}
	return &t
}

func derefStr(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
