package garbagefee

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/BalangodaUC/uspb_backend/pkg/database"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jmoiron/sqlx"
)

// Repository abstracts RLS-aware persistence for Garbage Fee Management.
type Repository interface {
	GetBusinesses(ctx context.Context, actor ActorContext, filter BusinessFilterParams) ([]Business, int, error)
	GetBusinessByID(ctx context.Context, actor ActorContext, id string) (*Business, error)
	GetBusinessByRegNo(ctx context.Context, actor ActorContext, regNo string) (*Business, error)
	CreateBusinessTx(ctx context.Context, actor ActorContext, business *Business, autoRegYear int, initialPayment *PaymentRecord, auditMeta map[string]any) error
	UpdateBusinessTx(ctx context.Context, actor ActorContext, business *Business, auditAction string, auditMeta map[string]any) error

	GetPayments(ctx context.Context, actor ActorContext, filter PaymentFilterParams) ([]PaymentRecord, int, error)
	GetPaymentByID(ctx context.Context, actor ActorContext, id string) (*PaymentRecord, error)
	GetActivePaymentByBusinessAndYear(ctx context.Context, actor ActorContext, businessID string, year int) (*PaymentRecord, error)
	GetPaymentByIdempotencyKey(ctx context.Context, actor ActorContext, key string) (*PaymentRecord, error)
	RecordPaymentTx(ctx context.Context, actor ActorContext, payment *PaymentRecord, autoReceipt bool, auditMeta map[string]any) (*PaymentRecord, error)
	UpdatePaymentTx(ctx context.Context, actor ActorContext, payment *PaymentRecord, autoReceipt bool, auditMeta map[string]any) error
	ReversePaymentTx(ctx context.Context, actor ActorContext, id, reason string) (*PaymentRecord, error)

	GetDashboard(ctx context.Context, actor ActorContext, filter DashboardFilterParams) (*DashboardResponse, error)
	GetAnnualRecords(ctx context.Context, actor ActorContext, filter DashboardFilterParams) (*AnnualRecordsResponse, error)
	GetCategories(ctx context.Context, actor ActorContext) ([]BusinessCategory, error)
	GetAvailableYears(ctx context.Context, actor ActorContext) ([]int, error)
	PeekNextRegistrationNumber(ctx context.Context, actor ActorContext, year int) (string, error)
	PeekNextReceiptNumber(ctx context.Context, actor ActorContext, year int) (string, error)
}

// NewRepository creates a repository with explicit development defaults.
func NewRepository(db *sqlx.DB) Repository {
	repo, _ := NewRepositoryWithEnv(db, "development")
	return repo
}

// NewRepositoryWithEnv creates an environment-aware repository.
// Production strictly requires a connected PostgreSQL database with applied migrations (no runtime DDL, no in-memory fallback).
// Only explicit "development" or "test" environments may fall back to the in-memory store when db is nil.
func NewRepositoryWithEnv(db *sqlx.DB, appEnv string) (Repository, error) {
	env := strings.ToLower(strings.TrimSpace(appEnv))
	isDevOrTest := env == "development" || env == "test"

	if db != nil {
		repo := &sqlxRepository{db: db}
		if err := repo.verifySchema(); err != nil {
			return nil, fmt.Errorf("garbagefee: database schema verification failed (run migrations before starting): %w", err)
		}
		log.Println("[INFO] GarbageFee: PostgreSQL repository initialized (RLS-enforced, no runtime DDL)")
		return repo, nil
	}

	if !isDevOrTest {
		return nil, fmt.Errorf("garbagefee: database connection is required when APP_ENV=%q", env)
	}
	log.Println("[INFO] GarbageFee: Using in-memory repository (development/test only)")
	return newMemoryRepository(), nil
}

// =============================================================================
// PostgreSQL Implementation (RLS-enforced, transactional, audited)
// =============================================================================

type sqlxRepository struct {
	db *sqlx.DB
}

func (r *sqlxRepository) verifySchema() error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	// Check metadata without touching RLS-protected rows or issuing runtime DDL.
	var count int
	err := r.db.GetContext(ctx, &count, `
		SELECT COUNT(*)
		FROM information_schema.tables
		WHERE table_schema = 'public'
		  AND table_name IN ('businesses', 'garbage_fee_payments', 'garbage_fee_sequences', 'garbage_fee_categories')
	`)
	if err != nil {
		return err
	}
	if count < 4 {
		return fmt.Errorf("expected 4 garbage fee tables (run migration 000012_garbage_fee_hardening.up.sql), found %d", count)
	}
	return nil
}

func rlsFromActor(actor ActorContext) database.RLSContext {
	return database.RLSContext{
		UserID:   actor.UserID,
		Role:     actor.Role,
		SchoolID: actor.SchoolID,
	}
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func writeAuditTx(ctx context.Context, tx *sqlx.Tx, actor ActorContext, action, targetType, targetID string, meta map[string]any) error {
	rawMeta := []byte("{}")
	if meta != nil {
		if b, err := json.Marshal(meta); err == nil {
			rawMeta = b
		}
	}
	var actorID *int
	if actor.UserID > 0 {
		id := actor.UserID
		actorID = &id
	}
	_, err := tx.ExecContext(ctx, `
		INSERT INTO audit_logs (actor_user_id, action, target_type, target_id, ip_address, metadata)
		VALUES ($1, $2, $3, $4, $5, $6)
	`, actorID, action, targetType, targetID, actor.IP, rawMeta)
	return err
}

func nextSequenceTx(ctx context.Context, tx *sqlx.Tx, seqType string, year int) (int, error) {
	var next int
	err := tx.GetContext(ctx, &next, `
		INSERT INTO garbage_fee_sequences (seq_type, fee_year, last_val)
		VALUES ($1, $2, 1)
		ON CONFLICT (seq_type, fee_year) DO UPDATE
		SET last_val = garbage_fee_sequences.last_val + 1
		RETURNING last_val
	`, seqType, year)
	return next, err
}

func formatRegNo(year, seq int) string {
	return fmt.Sprintf("BAL-BUS-%d-%03d", year, seq)
}

func formatReceiptNo(year, seq int) string {
	return fmt.Sprintf("REC-%d-%04d", year, seq)
}

func mapScanErr(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if isUniqueViolation(err) {
		return fmt.Errorf("%w: duplicate unique identifier", ErrConflict)
	}
	return err
}

const businessColumns = `id, registration_number, business_name, owner_name, owner_id_number,
	business_type, category_sinhala_name, category_id, price, fee_override_reason,
	ward, address, contact_number, status, created_by, updated_by, created_at, updated_at`

const paymentColumns = `id, business_id, business_name, registration_number, business_type,
	fee_year, amount, status,
	CASE WHEN payment_date IS NULL THEN NULL ELSE TO_CHAR(payment_date, 'YYYY-MM-DD') END AS payment_date,
	receipt_number, notes, fee_override_reason, idempotency_key,
	is_reversed, reversed_at, reversed_by, reversal_reason,
	created_by, updated_by, created_at, updated_at`

func (r *sqlxRepository) GetBusinesses(ctx context.Context, actor ActorContext, filter BusinessFilterParams) ([]Business, int, error) {
	businesses := make([]Business, 0)
	var total int

	err := database.WithRLS(ctx, r.db, rlsFromActor(actor), func(tx *sqlx.Tx) error {
		where := []string{"1=1"}
		args := []interface{}{}
		argIdx := 1

		if q := strings.TrimSpace(strings.ToLower(filter.Search)); q != "" {
			pattern := "%" + escapeLike(q) + "%"
			where = append(where, fmt.Sprintf(`(
				LOWER(business_name) LIKE $%d ESCAPE '\' OR
				LOWER(owner_name) LIKE $%d ESCAPE '\' OR
				LOWER(registration_number) LIKE $%d ESCAPE '\' OR
				LOWER(owner_id_number) LIKE $%d ESCAPE '\' OR
				LOWER(address) LIKE $%d ESCAPE '\'
			)`, argIdx, argIdx, argIdx, argIdx, argIdx))
			args = append(args, pattern)
			argIdx++
		}

		if filter.Status != "" && filter.Status != "all" {
			where = append(where, fmt.Sprintf("status = $%d", argIdx))
			args = append(args, filter.Status)
			argIdx++
		}

		if filter.Type != "" && filter.Type != "all" {
			where = append(where, fmt.Sprintf("business_type = $%d", argIdx))
			args = append(args, filter.Type)
			argIdx++
		}

		whereSQL := strings.Join(where, " AND ")
		if err := tx.GetContext(ctx, &total, "SELECT COUNT(*) FROM businesses WHERE "+whereSQL, args...); err != nil {
			return err
		}

		page, limit := normalizePagination(filter.Page, filter.Limit, MaxPageLimit)
		offset := (page - 1) * limit
		query := fmt.Sprintf("SELECT %s FROM businesses WHERE %s ORDER BY created_at DESC, id DESC LIMIT $%d OFFSET $%d", businessColumns, whereSQL, argIdx, argIdx+1)
		args = append(args, limit, offset)

		return tx.SelectContext(ctx, &businesses, query, args...)
	})
	if businesses == nil {
		businesses = []Business{}
	}
	return businesses, total, err
}

func (r *sqlxRepository) GetBusinessByID(ctx context.Context, actor ActorContext, id string) (*Business, error) {
	var b Business
	err := database.WithRLS(ctx, r.db, rlsFromActor(actor), func(tx *sqlx.Tx) error {
		return tx.GetContext(ctx, &b, "SELECT "+businessColumns+" FROM businesses WHERE id = $1 OR registration_number = $1", id)
	})
	if err != nil {
		return nil, mapScanErr(err)
	}
	return &b, nil
}

func (r *sqlxRepository) GetBusinessByRegNo(ctx context.Context, actor ActorContext, regNo string) (*Business, error) {
	var b Business
	err := database.WithRLS(ctx, r.db, rlsFromActor(actor), func(tx *sqlx.Tx) error {
		return tx.GetContext(ctx, &b, "SELECT "+businessColumns+" FROM businesses WHERE registration_number = $1", regNo)
	})
	if err != nil {
		return nil, mapScanErr(err)
	}
	return &b, nil
}

func (r *sqlxRepository) CreateBusinessTx(ctx context.Context, actor ActorContext, b *Business, autoRegYear int, initialPayment *PaymentRecord, auditMeta map[string]any) error {
	err := database.WithRLS(ctx, r.db, rlsFromActor(actor), func(tx *sqlx.Tx) error {
		if b.RegistrationNumber == "" {
			seq, err := nextSequenceTx(ctx, tx, "REG", autoRegYear)
			if err != nil {
				return err
			}
			b.RegistrationNumber = formatRegNo(autoRegYear, seq)
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO businesses (
				id, registration_number, business_name, owner_name, owner_id_number,
				business_type, category_sinhala_name, category_id, price, fee_override_reason,
				ward, address, contact_number, status, created_by, updated_by, created_at, updated_at
			) VALUES (
				$1, $2, $3, $4, $5,
				$6, $7, $8, $9, $10,
				$11, $12, $13, $14, $15, $16, $17, $18
			)
		`, b.ID, b.RegistrationNumber, b.BusinessName, b.OwnerName, b.OwnerIDNumber,
			b.BusinessType, b.CategorySinhalaName, b.CategoryID, b.Price, b.FeeOverrideReason,
			b.Ward, b.Address, b.ContactNumber, b.Status, b.CreatedBy, b.UpdatedBy, b.CreatedAt, b.UpdatedAt); err != nil {
			return err
		}

		if initialPayment != nil {
			initialPayment.BusinessID = b.ID
			initialPayment.BusinessName = b.BusinessName
			initialPayment.RegistrationNumber = b.RegistrationNumber
			initialPayment.BusinessType = b.BusinessType
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO garbage_fee_payments (
					id, business_id, business_name, registration_number, business_type,
					fee_year, amount, status, payment_date, receipt_number, notes,
					fee_override_reason, idempotency_key, is_reversed, created_by, updated_by, created_at, updated_at
				) VALUES (
					$1, $2, $3, $4, $5,
					$6, $7, $8, NULLIF($9, '')::DATE, $10, $11,
					$12, $13, FALSE, $14, $15, $16, $17
				)
			`, initialPayment.ID, initialPayment.BusinessID, initialPayment.BusinessName, initialPayment.RegistrationNumber, initialPayment.BusinessType,
				initialPayment.FeeYear, initialPayment.Amount, initialPayment.Status, derefStr(initialPayment.PaymentDate), initialPayment.ReceiptNumber, initialPayment.Notes,
				initialPayment.FeeOverrideReason, initialPayment.IdempotencyKey, initialPayment.CreatedBy, initialPayment.UpdatedBy, initialPayment.CreatedAt, initialPayment.UpdatedAt); err != nil {
				return err
			}
		}

		if auditMeta == nil {
			auditMeta = map[string]any{}
		}
		auditMeta["registration_number"] = b.RegistrationNumber
		auditMeta["price"] = b.Price
		auditMeta["status"] = b.Status
		if b.FeeOverrideReason != nil {
			auditMeta["fee_override_reason"] = *b.FeeOverrideReason
		}
		return writeAuditTx(ctx, tx, actor, "GF_BUSINESS_CREATED", "business", b.ID, auditMeta)
	})
	return mapScanErr(err)
}

func (r *sqlxRepository) UpdateBusinessTx(ctx context.Context, actor ActorContext, b *Business, auditAction string, auditMeta map[string]any) error {
	err := database.WithRLS(ctx, r.db, rlsFromActor(actor), func(tx *sqlx.Tx) error {
		res, err := tx.ExecContext(ctx, `
			UPDATE businesses SET
				registration_number = $1,
				business_name = $2,
				owner_name = $3,
				owner_id_number = $4,
				business_type = $5,
				category_sinhala_name = $6,
				category_id = $7,
				price = $8,
				fee_override_reason = $9,
				ward = $10,
				address = $11,
				contact_number = $12,
				status = $13,
				updated_by = $14,
				updated_at = $15
			WHERE id = $16
		`, b.RegistrationNumber, b.BusinessName, b.OwnerName, b.OwnerIDNumber, b.BusinessType,
			b.CategorySinhalaName, b.CategoryID, b.Price, b.FeeOverrideReason, b.Ward,
			b.Address, b.ContactNumber, b.Status, b.UpdatedBy, b.UpdatedAt, b.ID)
		if err != nil {
			return err
		}
		if rows, _ := res.RowsAffected(); rows == 0 {
			return ErrNotFound
		}

		// Keep denormalized snapshots in sync on unpaid, non-reversed obligations (paid receipts stay immutable).
		if _, err := tx.ExecContext(ctx, `
			UPDATE garbage_fee_payments
			SET business_name = $1, registration_number = $2, business_type = $3, updated_at = $4
			WHERE business_id = $5 AND status = 'unpaid' AND is_reversed = FALSE
		`, b.BusinessName, b.RegistrationNumber, b.BusinessType, b.UpdatedAt, b.ID); err != nil {
			return err
		}

		if auditMeta == nil {
			auditMeta = map[string]any{}
		}
		auditMeta["registration_number"] = b.RegistrationNumber
		auditMeta["price"] = b.Price
		auditMeta["status"] = b.Status
		return writeAuditTx(ctx, tx, actor, auditAction, "business", b.ID, auditMeta)
	})
	return mapScanErr(err)
}

func (r *sqlxRepository) GetPayments(ctx context.Context, actor ActorContext, filter PaymentFilterParams) ([]PaymentRecord, int, error) {
	payments := make([]PaymentRecord, 0)
	var total int

	err := database.WithRLS(ctx, r.db, rlsFromActor(actor), func(tx *sqlx.Tx) error {
		where := []string{"1=1"}
		args := []interface{}{}
		argIdx := 1

		if !filter.IncludeReversed && filter.Status != "reversed" {
			where = append(where, "is_reversed = FALSE")
		}
		if filter.FeeYear > 0 {
			where = append(where, fmt.Sprintf("fee_year = $%d", argIdx))
			args = append(args, filter.FeeYear)
			argIdx++
		}
		if q := strings.TrimSpace(strings.ToLower(filter.Search)); q != "" {
			pattern := "%" + escapeLike(q) + "%"
			where = append(where, fmt.Sprintf(`(
				LOWER(business_name) LIKE $%d ESCAPE '\' OR
				LOWER(registration_number) LIKE $%d ESCAPE '\' OR
				LOWER(COALESCE(receipt_number, '')) LIKE $%d ESCAPE '\'
			)`, argIdx, argIdx, argIdx))
			args = append(args, pattern)
			argIdx++
		}
		if filter.Status != "" && filter.Status != "all" {
			where = append(where, fmt.Sprintf("status = $%d", argIdx))
			args = append(args, filter.Status)
			argIdx++
		}
		if filter.Type != "" && filter.Type != "all" {
			where = append(where, fmt.Sprintf("business_type = $%d", argIdx))
			args = append(args, filter.Type)
			argIdx++
		}
		if filter.BusinessID != "" {
			where = append(where, fmt.Sprintf("business_id = $%d", argIdx))
			args = append(args, filter.BusinessID)
			argIdx++
		}

		whereSQL := strings.Join(where, " AND ")
		if err := tx.GetContext(ctx, &total, "SELECT COUNT(*) FROM garbage_fee_payments WHERE "+whereSQL, args...); err != nil {
			return err
		}

		page, limit := normalizePagination(filter.Page, filter.Limit, MaxPageLimit)
		offset := (page - 1) * limit
		query := fmt.Sprintf("SELECT %s FROM garbage_fee_payments WHERE %s ORDER BY created_at DESC, id DESC LIMIT $%d OFFSET $%d", paymentColumns, whereSQL, argIdx, argIdx+1)
		args = append(args, limit, offset)
		return tx.SelectContext(ctx, &payments, query, args...)
	})
	if payments == nil {
		payments = []PaymentRecord{}
	}
	return payments, total, err
}

func (r *sqlxRepository) GetPaymentByID(ctx context.Context, actor ActorContext, id string) (*PaymentRecord, error) {
	var p PaymentRecord
	err := database.WithRLS(ctx, r.db, rlsFromActor(actor), func(tx *sqlx.Tx) error {
		return tx.GetContext(ctx, &p, "SELECT "+paymentColumns+" FROM garbage_fee_payments WHERE id = $1", id)
	})
	if err != nil {
		return nil, mapScanErr(err)
	}
	return &p, nil
}

func (r *sqlxRepository) GetActivePaymentByBusinessAndYear(ctx context.Context, actor ActorContext, businessID string, year int) (*PaymentRecord, error) {
	var p PaymentRecord
	err := database.WithRLS(ctx, r.db, rlsFromActor(actor), func(tx *sqlx.Tx) error {
		return tx.GetContext(ctx, &p, "SELECT "+paymentColumns+" FROM garbage_fee_payments WHERE business_id = $1 AND fee_year = $2 AND is_reversed = FALSE", businessID, year)
	})
	if err != nil {
		return nil, mapScanErr(err)
	}
	return &p, nil
}

func (r *sqlxRepository) GetPaymentByIdempotencyKey(ctx context.Context, actor ActorContext, key string) (*PaymentRecord, error) {
	var p PaymentRecord
	err := database.WithRLS(ctx, r.db, rlsFromActor(actor), func(tx *sqlx.Tx) error {
		return tx.GetContext(ctx, &p, "SELECT "+paymentColumns+" FROM garbage_fee_payments WHERE idempotency_key = $1", key)
	})
	if err != nil {
		return nil, mapScanErr(err)
	}
	return &p, nil
}

func (r *sqlxRepository) RecordPaymentTx(ctx context.Context, actor ActorContext, p *PaymentRecord, autoReceipt bool, auditMeta map[string]any) (*PaymentRecord, error) {
	var out *PaymentRecord
	err := database.WithRLS(ctx, r.db, rlsFromActor(actor), func(tx *sqlx.Tx) error {
		if p.IdempotencyKey != nil && strings.TrimSpace(*p.IdempotencyKey) != "" {
			var existing PaymentRecord
			err := tx.GetContext(ctx, &existing, "SELECT "+paymentColumns+" FROM garbage_fee_payments WHERE idempotency_key = $1", *p.IdempotencyKey)
			if err == nil {
				out = &existing
				return nil
			}
			if !errors.Is(err, sql.ErrNoRows) {
				return err
			}
		}

		// Lock the business row to serialize concurrent payments for the same business/year.
		var lockedID string
		if err := tx.GetContext(ctx, &lockedID, "SELECT id FROM businesses WHERE id = $1 FOR UPDATE", p.BusinessID); err != nil {
			return mapScanErr(err)
		}

		var existingID string
		err := tx.GetContext(ctx, &existingID, "SELECT id FROM garbage_fee_payments WHERE business_id = $1 AND fee_year = $2 AND is_reversed = FALSE FOR UPDATE", p.BusinessID, p.FeeYear)
		if err == nil {
			return fmt.Errorf("%w: an active fee record already exists for this business and year; use update or reversal instead", ErrConflict)
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}

		if p.Status == string(PaymentStatusPaid) && autoReceipt && (p.ReceiptNumber == nil || strings.TrimSpace(*p.ReceiptNumber) == "") {
			seq, err := nextSequenceTx(ctx, tx, "REC", p.FeeYear)
			if err != nil {
				return err
			}
			rec := formatReceiptNo(p.FeeYear, seq)
			p.ReceiptNumber = &rec
		}

		if _, err := tx.ExecContext(ctx, `
			INSERT INTO garbage_fee_payments (
				id, business_id, business_name, registration_number, business_type,
				fee_year, amount, status, payment_date, receipt_number, notes,
				fee_override_reason, idempotency_key, is_reversed, created_by, updated_by, created_at, updated_at
			) VALUES (
				$1, $2, $3, $4, $5,
				$6, $7, $8, NULLIF($9, '')::DATE, $10, $11,
				$12, $13, FALSE, $14, $15, $16, $17
			)
		`, p.ID, p.BusinessID, p.BusinessName, p.RegistrationNumber, p.BusinessType,
			p.FeeYear, p.Amount, p.Status, derefStr(p.PaymentDate), p.ReceiptNumber, p.Notes,
			p.FeeOverrideReason, p.IdempotencyKey, p.CreatedBy, p.UpdatedBy, p.CreatedAt, p.UpdatedAt); err != nil {
			return mapScanErr(err)
		}

		if auditMeta == nil {
			auditMeta = map[string]any{}
		}
		auditMeta["business_id"] = p.BusinessID
		auditMeta["fee_year"] = p.FeeYear
		auditMeta["amount"] = p.Amount
		auditMeta["status"] = p.Status
		auditMeta["receipt_number"] = derefStr(p.ReceiptNumber)
		if err := writeAuditTx(ctx, tx, actor, "GF_PAYMENT_RECORDED", "garbage_fee_payment", p.ID, auditMeta); err != nil {
			return err
		}

		copied := *p
		out = &copied
		return nil
	})
	return out, err
}

func (r *sqlxRepository) UpdatePaymentTx(ctx context.Context, actor ActorContext, p *PaymentRecord, autoReceipt bool, auditMeta map[string]any) error {
	err := database.WithRLS(ctx, r.db, rlsFromActor(actor), func(tx *sqlx.Tx) error {
		if p.Status == string(PaymentStatusPaid) && autoReceipt && (p.ReceiptNumber == nil || strings.TrimSpace(*p.ReceiptNumber) == "") {
			seq, err := nextSequenceTx(ctx, tx, "REC", p.FeeYear)
			if err != nil {
				return err
			}
			rec := formatReceiptNo(p.FeeYear, seq)
			p.ReceiptNumber = &rec
		}
		res, err := tx.ExecContext(ctx, `
			UPDATE garbage_fee_payments SET
				amount = $1,
				status = $2,
				payment_date = NULLIF($3, '')::DATE,
				receipt_number = $4,
				notes = $5,
				fee_override_reason = $6,
				updated_by = $7,
				updated_at = $8
			WHERE id = $9 AND is_reversed = FALSE
		`, p.Amount, p.Status, derefStr(p.PaymentDate), p.ReceiptNumber, p.Notes, p.FeeOverrideReason, p.UpdatedBy, p.UpdatedAt, p.ID)
		if err != nil {
			return mapScanErr(err)
		}
		if rows, _ := res.RowsAffected(); rows == 0 {
			return ErrNotFound
		}

		if auditMeta == nil {
			auditMeta = map[string]any{}
		}
		auditMeta["amount"] = p.Amount
		auditMeta["status"] = p.Status
		auditMeta["receipt_number"] = derefStr(p.ReceiptNumber)
		return writeAuditTx(ctx, tx, actor, "GF_PAYMENT_UPDATED", "garbage_fee_payment", p.ID, auditMeta)
	})
	return err
}

func (r *sqlxRepository) ReversePaymentTx(ctx context.Context, actor ActorContext, id, reason string) (*PaymentRecord, error) {
	var out PaymentRecord
	err := database.WithRLS(ctx, r.db, rlsFromActor(actor), func(tx *sqlx.Tx) error {
		err := tx.GetContext(ctx, &out, "SELECT "+paymentColumns+" FROM garbage_fee_payments WHERE id = $1 FOR UPDATE", id)
		if err != nil {
			return mapScanErr(err)
		}
		if out.IsReversed || out.Status == string(PaymentStatusReversed) {
			return ErrAlreadyReversed
		}

		now := time.Now().UTC()
		var actorID *int
		if actor.UserID > 0 {
			uid := actor.UserID
			actorID = &uid
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE garbage_fee_payments
			SET is_reversed = TRUE,
				status = 'reversed',
				reversed_at = $1,
				reversed_by = $2,
				reversal_reason = $3,
				updated_by = $2,
				updated_at = $1
			WHERE id = $4
		`, now, actorID, reason, id); err != nil {
			return err
		}

		out.IsReversed = true
		out.Status = string(PaymentStatusReversed)
		out.ReversedAt = &now
		out.ReversedBy = actorID
		out.ReversalReason = &reason
		out.UpdatedBy = actorID
		out.UpdatedAt = now

		return writeAuditTx(ctx, tx, actor, "GF_PAYMENT_REVERSED", "garbage_fee_payment", id, map[string]any{
			"business_id":    out.BusinessID,
			"fee_year":       out.FeeYear,
			"amount":         out.Amount,
			"receipt_number": derefStr(out.ReceiptNumber),
			"reason":         reason,
		})
	})
	if err != nil {
		return nil, err
	}
	return &out, nil
}

func (r *sqlxRepository) GetCategories(ctx context.Context, actor ActorContext) ([]BusinessCategory, error) {
	cats := make([]BusinessCategory, 0)
	err := database.WithRLS(ctx, r.db, rlsFromActor(actor), func(tx *sqlx.Tx) error {
		return tx.SelectContext(ctx, &cats, `
			SELECT id, english_name, sinhala_name, price, formatted_price
			FROM garbage_fee_categories
			ORDER BY id ASC
		`)
	})
	if err != nil {
		return nil, err
	}
	return cats, nil
}

func (r *sqlxRepository) GetAvailableYears(ctx context.Context, actor ActorContext) ([]int, error) {
	years := make([]int, 0)
	err := database.WithRLS(ctx, r.db, rlsFromActor(actor), func(tx *sqlx.Tx) error {
		return tx.SelectContext(ctx, &years, `
			SELECT DISTINCT fee_year FROM garbage_fee_payments
			WHERE is_reversed = FALSE
			ORDER BY fee_year DESC
		`)
	})
	if err != nil {
		return nil, err
	}
	return mergeCurrentYear(years), nil
}

func (r *sqlxRepository) GetDashboard(ctx context.Context, actor ActorContext, filter DashboardFilterParams) (*DashboardResponse, error) {
	page, limit := normalizePagination(filter.Page, filter.Limit, MaxPageLimit)
	offset := (page - 1) * limit
	resp := &DashboardResponse{
		Year:           filter.Year,
		AvailableYears: []int{},
		Records:        []BusinessFeeRecord{},
		BusinessTypes:  []string{},
		Page:           page,
		Limit:          limit,
	}

	err := database.WithRLS(ctx, r.db, rlsFromActor(actor), func(tx *sqlx.Tx) error {
		var years []int
		if err := tx.SelectContext(ctx, &years, `SELECT DISTINCT fee_year FROM garbage_fee_payments WHERE is_reversed = FALSE ORDER BY fee_year DESC`); err != nil {
			return err
		}
		resp.AvailableYears = mergeCurrentYear(years)

		// Compute authoritative KPIs in PostgreSQL (active businesses OR businesses with an active payment record for the year).
		var kpi struct {
			Total          int     `db:"total"`
			Paid           int     `db:"paid"`
			Unpaid         int     `db:"unpaid"`
			TotalExpected  float64 `db:"total_expected"`
			TotalCollected float64 `db:"total_collected"`
		}
		if err := tx.GetContext(ctx, &kpi, `
			WITH year_rows AS (
				SELECT
					b.id AS business_id,
					COALESCE(p.amount, b.price) AS amount,
					COALESCE(p.status, 'unpaid') AS status
				FROM businesses b
				LEFT JOIN garbage_fee_payments p
					ON p.business_id = b.id AND p.fee_year = $1 AND p.is_reversed = FALSE
				WHERE (b.status = 'active' AND EXTRACT(YEAR FROM b.created_at AT TIME ZONE 'Asia/Colombo')::INT <= $1)
				   OR p.id IS NOT NULL
			)
			SELECT
				COUNT(*) AS total,
				COALESCE(SUM(CASE WHEN status = 'paid' THEN 1 ELSE 0 END), 0) AS paid,
				COALESCE(SUM(CASE WHEN status <> 'paid' THEN 1 ELSE 0 END), 0) AS unpaid,
				COALESCE(SUM(amount), 0) AS total_expected,
				COALESCE(SUM(CASE WHEN status = 'paid' THEN amount ELSE 0 END), 0) AS total_collected
			FROM year_rows
		`, filter.Year); err != nil {
			return err
		}

		expectedCents, _ := toCents(kpi.TotalExpected)
		collectedCents, _ := toCents(kpi.TotalCollected)
		resp.Stats = buildStats(kpi.Total, kpi.Paid, kpi.Unpaid, expectedCents, collectedCents)

		var types []string
		if err := tx.SelectContext(ctx, &types, `
			SELECT DISTINCT b.business_type
			FROM businesses b
			LEFT JOIN garbage_fee_payments p
				ON p.business_id = b.id AND p.fee_year = $1 AND p.is_reversed = FALSE
			WHERE ((b.status = 'active' AND EXTRACT(YEAR FROM b.created_at AT TIME ZONE 'Asia/Colombo')::INT <= $1) OR p.id IS NOT NULL)
			  AND b.business_type <> ''
			ORDER BY b.business_type ASC
		`, filter.Year); err != nil {
			return err
		}
		if types != nil {
			resp.BusinessTypes = types
		}

		where := []string{"1=1"}
		args := []interface{}{filter.Year}
		argIdx := 2
		if q := strings.TrimSpace(strings.ToLower(filter.Search)); q != "" {
			pat := "%" + escapeLike(q) + "%"
			where = append(where, fmt.Sprintf(`(
				LOWER(business_name) LIKE $%d ESCAPE '\' OR
				LOWER(registration_number) LIKE $%d ESCAPE '\' OR
				LOWER(owner_name) LIKE $%d ESCAPE '\' OR
				LOWER(owner_id_number) LIKE $%d ESCAPE '\' OR
				LOWER(address) LIKE $%d ESCAPE '\' OR
				LOWER(contact_number) LIKE $%d ESCAPE '\' OR
				LOWER(COALESCE(receipt_number, '')) LIKE $%d ESCAPE '\'
			)`, argIdx, argIdx, argIdx, argIdx, argIdx, argIdx, argIdx))
			args = append(args, pat)
			argIdx++
		}
		if filter.Status == "paid" {
			where = append(where, "status = 'paid'")
		} else if filter.Status == "unpaid" {
			where = append(where, "status <> 'paid'")
		}
		if filter.Type != "" && filter.Type != "all" {
			where = append(where, fmt.Sprintf("business_type = $%d", argIdx))
			args = append(args, filter.Type)
			argIdx++
		}

		baseCTE := `
			WITH year_rows AS (
				SELECT
					COALESCE(p.id, 'unbilled-' || b.id || '-' || $1::TEXT) AS id,
					b.id AS business_id,
					b.registration_number,
					b.business_name,
					b.owner_name,
					b.owner_id_number,
					b.business_type,
					b.category_sinhala_name,
					b.category_id,
					b.address,
					b.contact_number,
					b.ward,
					$1::INT AS fee_year,
					COALESCE(p.amount, b.price) AS fee_amount,
					COALESCE(p.status, 'unpaid') AS status,
					CASE WHEN p.payment_date IS NULL THEN NULL ELSE TO_CHAR(p.payment_date, 'YYYY-MM-DD') END AS payment_date,
					p.receipt_number,
					b.created_at
				FROM businesses b
				LEFT JOIN garbage_fee_payments p
					ON p.business_id = b.id AND p.fee_year = $1 AND p.is_reversed = FALSE
				WHERE (b.status = 'active' AND EXTRACT(YEAR FROM b.created_at AT TIME ZONE 'Asia/Colombo')::INT <= $1)
				   OR p.id IS NOT NULL
			)
		`
		whereSQL := strings.Join(where, " AND ")
		if err := tx.GetContext(ctx, &resp.Total, baseCTE+"SELECT COUNT(*) FROM year_rows WHERE "+whereSQL, args...); err != nil {
			return err
		}

		args = append(args, limit, offset)
		var rows []struct {
			ID                  string  `db:"id"`
			BusinessID          string  `db:"business_id"`
			RegistrationNumber  string  `db:"registration_number"`
			BusinessName        string  `db:"business_name"`
			OwnerName           string  `db:"owner_name"`
			OwnerIDNumber       string  `db:"owner_id_number"`
			BusinessType        string  `db:"business_type"`
			CategorySinhalaName string  `db:"category_sinhala_name"`
			CategoryID          *int    `db:"category_id"`
			Address             string  `db:"address"`
			ContactNumber       string  `db:"contact_number"`
			Ward                string  `db:"ward"`
			FeeYear             int     `db:"fee_year"`
			FeeAmount           float64 `db:"fee_amount"`
			Status              string  `db:"status"`
			PaymentDate         *string `db:"payment_date"`
			ReceiptNumber       *string `db:"receipt_number"`
		}
		query := fmt.Sprintf(`%s SELECT id, business_id, registration_number, business_name, owner_name, owner_id_number,
			business_type, category_sinhala_name, category_id, address, contact_number, ward,
			fee_year, fee_amount, status, payment_date, receipt_number
			FROM year_rows WHERE %s ORDER BY created_at DESC, business_id DESC LIMIT $%d OFFSET $%d`,
			baseCTE, whereSQL, argIdx, argIdx+1)
		if err := tx.SelectContext(ctx, &rows, query, args...); err != nil {
			return err
		}
		for _, row := range rows {
			resp.Records = append(resp.Records, BusinessFeeRecord{
				ID:                  row.ID,
				BusinessID:          row.BusinessID,
				RegistrationNumber:  row.RegistrationNumber,
				BusinessName:        row.BusinessName,
				OwnerName:           row.OwnerName,
				OwnerIDNumber:       row.OwnerIDNumber,
				BusinessType:        row.BusinessType,
				CategorySinhalaName: row.CategorySinhalaName,
				CategoryID:          row.CategoryID,
				Address:             row.Address,
				ContactNumber:       row.ContactNumber,
				Ward:                row.Ward,
				FeeYear:             row.FeeYear,
				FeeAmount:           row.FeeAmount,
				Status:              row.Status,
				PaymentDate:         row.PaymentDate,
				ReceiptNumber:       row.ReceiptNumber,
			})
		}
		return nil
	})
	return resp, err
}

func (r *sqlxRepository) GetAnnualRecords(ctx context.Context, actor ActorContext, filter DashboardFilterParams) (*AnnualRecordsResponse, error) {
	page, limit := normalizePagination(filter.Page, filter.Limit, MaxExportRowLimit)
	offset := (page - 1) * limit
	resp := &AnnualRecordsResponse{
		Year:           filter.Year,
		AvailableYears: []int{},
		Records:        []AnnualRecordItem{},
		Page:           page,
		Limit:          limit,
	}

	err := database.WithRLS(ctx, r.db, rlsFromActor(actor), func(tx *sqlx.Tx) error {
		var years []int
		if err := tx.SelectContext(ctx, &years, `SELECT DISTINCT fee_year FROM garbage_fee_payments WHERE is_reversed = FALSE ORDER BY fee_year DESC`); err != nil {
			return err
		}
		resp.AvailableYears = mergeCurrentYear(years)

		var kpi struct {
			Total          int     `db:"total"`
			Paid           int     `db:"paid"`
			Unpaid         int     `db:"unpaid"`
			TotalExpected  float64 `db:"total_expected"`
			TotalCollected float64 `db:"total_collected"`
		}
		if err := tx.GetContext(ctx, &kpi, `
			WITH annual_rows AS (
				SELECT
					COALESCE(p.amount, b.price) AS amount,
					COALESCE(p.status, 'unpaid') AS payment_status
				FROM businesses b
				LEFT JOIN garbage_fee_payments p
					ON p.business_id = b.id AND p.fee_year = $1 AND p.is_reversed = FALSE
				WHERE (b.status = 'active' AND EXTRACT(YEAR FROM b.created_at AT TIME ZONE 'Asia/Colombo')::INT <= $1)
				   OR p.id IS NOT NULL
			)
			SELECT
				COUNT(*) AS total,
				COALESCE(SUM(CASE WHEN payment_status = 'paid' THEN 1 ELSE 0 END), 0) AS paid,
				COALESCE(SUM(CASE WHEN payment_status <> 'paid' THEN 1 ELSE 0 END), 0) AS unpaid,
				COALESCE(SUM(amount), 0) AS total_expected,
				COALESCE(SUM(CASE WHEN payment_status = 'paid' THEN amount ELSE 0 END), 0) AS total_collected
			FROM annual_rows
		`, filter.Year); err != nil {
			return err
		}

		expectedCents, _ := toCents(kpi.TotalExpected)
		collectedCents, _ := toCents(kpi.TotalCollected)
		resp.Stats = buildStats(kpi.Total, kpi.Paid, kpi.Unpaid, expectedCents, collectedCents)

		where := []string{"1=1"}
		args := []interface{}{filter.Year}
		argIdx := 2
		if q := strings.TrimSpace(strings.ToLower(filter.Search)); q != "" {
			pat := "%" + escapeLike(q) + "%"
			where = append(where, fmt.Sprintf(`(
				LOWER(business_name) LIKE $%d ESCAPE '\' OR
				LOWER(registration_number) LIKE $%d ESCAPE '\' OR
				LOWER(owner_name) LIKE $%d ESCAPE '\' OR
				LOWER(owner_id_number) LIKE $%d ESCAPE '\' OR
				LOWER(address) LIKE $%d ESCAPE '\' OR
				LOWER(COALESCE(receipt_number, '')) LIKE $%d ESCAPE '\'
			)`, argIdx, argIdx, argIdx, argIdx, argIdx, argIdx))
			args = append(args, pat)
			argIdx++
		}
		if filter.Status != "" && filter.Status != "all" {
			where = append(where, fmt.Sprintf("payment_status = $%d", argIdx))
			args = append(args, filter.Status)
			argIdx++
		}
		if filter.Type != "" && filter.Type != "all" {
			where = append(where, fmt.Sprintf("business_type = $%d", argIdx))
			args = append(args, filter.Type)
			argIdx++
		}

		baseCTE := `
			WITH annual_rows AS (
				SELECT
					b.id AS business_id,
					b.registration_number,
					b.business_name,
					b.owner_name,
					b.owner_id_number,
					b.address,
					b.contact_number,
					b.business_type,
					b.category_sinhala_name,
					$1::INT AS fee_year,
					COALESCE(p.amount, b.price) AS amount,
					COALESCE(p.status, 'unpaid') AS payment_status,
					CASE WHEN p.payment_date IS NULL THEN NULL ELSE TO_CHAR(p.payment_date, 'YYYY-MM-DD') END AS payment_date,
					b.status AS business_status,
					p.receipt_number,
					p.notes,
					b.created_at
				FROM businesses b
				LEFT JOIN garbage_fee_payments p
					ON p.business_id = b.id AND p.fee_year = $1 AND p.is_reversed = FALSE
				WHERE (b.status = 'active' AND EXTRACT(YEAR FROM b.created_at AT TIME ZONE 'Asia/Colombo')::INT <= $1)
				   OR p.id IS NOT NULL
			)
		`
		whereSQL := strings.Join(where, " AND ")
		if err := tx.GetContext(ctx, &resp.Total, baseCTE+"SELECT COUNT(*) FROM annual_rows WHERE "+whereSQL, args...); err != nil {
			return err
		}

		args = append(args, limit, offset)
		var rows []struct {
			BusinessID          string  `db:"business_id"`
			RegistrationNumber  string  `db:"registration_number"`
			BusinessName        string  `db:"business_name"`
			OwnerName           string  `db:"owner_name"`
			OwnerIDNumber       string  `db:"owner_id_number"`
			Address             string  `db:"address"`
			ContactNumber       string  `db:"contact_number"`
			BusinessType        string  `db:"business_type"`
			CategorySinhalaName string  `db:"category_sinhala_name"`
			FeeYear             int     `db:"fee_year"`
			Amount              float64 `db:"amount"`
			PaymentStatus       string  `db:"payment_status"`
			PaymentDate         *string `db:"payment_date"`
			BusinessStatus      string  `db:"business_status"`
			ReceiptNumber       *string `db:"receipt_number"`
			Notes               *string `db:"notes"`
		}
		query := fmt.Sprintf(`%s SELECT business_id, registration_number, business_name, owner_name, owner_id_number,
			address, contact_number, business_type, category_sinhala_name, fee_year,
			amount, payment_status, payment_date, business_status, receipt_number, notes
			FROM annual_rows WHERE %s ORDER BY registration_number ASC LIMIT $%d OFFSET $%d`,
			baseCTE, whereSQL, argIdx, argIdx+1)
		if err := tx.SelectContext(ctx, &rows, query, args...); err != nil {
			return err
		}
		for _, row := range rows {
			resp.Records = append(resp.Records, AnnualRecordItem{
				BusinessID:          row.BusinessID,
				RegistrationNumber:  row.RegistrationNumber,
				BusinessName:        row.BusinessName,
				OwnerName:           row.OwnerName,
				OwnerIDNumber:       row.OwnerIDNumber,
				Address:             row.Address,
				ContactNumber:       row.ContactNumber,
				BusinessType:        row.BusinessType,
				CategorySinhalaName: row.CategorySinhalaName,
				FeeYear:             row.FeeYear,
				Amount:              row.Amount,
				PaymentStatus:       row.PaymentStatus,
				PaymentDate:         row.PaymentDate,
				BusinessStatus:      row.BusinessStatus,
				ReceiptNumber:       row.ReceiptNumber,
				Notes:               row.Notes,
			})
		}
		return nil
	})
	return resp, err
}

func (r *sqlxRepository) PeekNextRegistrationNumber(ctx context.Context, actor ActorContext, year int) (string, error) {
	var lastVal int
	err := database.WithRLS(ctx, r.db, rlsFromActor(actor), func(tx *sqlx.Tx) error {
		err := tx.GetContext(ctx, &lastVal, "SELECT last_val FROM garbage_fee_sequences WHERE seq_type = 'REG' AND fee_year = $1", year)
		if errors.Is(err, sql.ErrNoRows) {
			lastVal = 0
			return nil
		}
		return err
	})
	if err != nil {
		return "", err
	}
	return formatRegNo(year, lastVal+1), nil
}

func (r *sqlxRepository) PeekNextReceiptNumber(ctx context.Context, actor ActorContext, year int) (string, error) {
	var lastVal int
	err := database.WithRLS(ctx, r.db, rlsFromActor(actor), func(tx *sqlx.Tx) error {
		err := tx.GetContext(ctx, &lastVal, "SELECT last_val FROM garbage_fee_sequences WHERE seq_type = 'REC' AND fee_year = $1", year)
		if errors.Is(err, sql.ErrNoRows) {
			lastVal = 0
			return nil
		}
		return err
	})
	if err != nil {
		return "", err
	}
	return formatReceiptNo(year, lastVal+1), nil
}

func mergeCurrentYear(years []int) []int {
	cur := colomboYear()
	seen := map[int]bool{cur: true}
	out := []int{cur}
	for _, y := range years {
		if !seen[y] {
			seen[y] = true
			out = append(out, y)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i] > out[j] })
	return out
}

func buildStats(total, paid, unpaid int, expectedCents, collectedCents int64) DashboardStats {
	rate := 0.0
	if expectedCents > 0 {
		rate = float64((collectedCents*1000)/expectedCents) / 10.0
	}
	return DashboardStats{
		TotalBusinesses:  total,
		PaidBusinesses:   paid,
		UnpaidBusinesses: unpaid,
		TotalCollected:   fromCents(collectedCents),
		TotalExpected:    fromCents(expectedCents),
		CollectionRate:   rate,
	}
}

func derefStr(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// =============================================================================
// Thread-Safe In-Memory Implementation (Development / Unit Tests Only)
// =============================================================================

type memoryRepository struct {
	mu         sync.RWMutex
	businesses []Business
	payments   []PaymentRecord
	sequences  map[string]int
	auditLogs  []string
}

func newMemoryRepository() *memoryRepository {
	return &memoryRepository{
		businesses: []Business{},
		payments:   []PaymentRecord{},
		sequences:  map[string]int{},
		auditLogs:  []string{},
	}
}

func (m *memoryRepository) nextSeq(seqType string, year int) int {
	key := fmt.Sprintf("%s-%d", seqType, year)
	m.sequences[key]++
	return m.sequences[key]
}

func (m *memoryRepository) GetBusinesses(_ context.Context, _ ActorContext, filter BusinessFilterParams) ([]Business, int, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	result := make([]Business, 0)
	q := strings.TrimSpace(strings.ToLower(filter.Search))
	for _, b := range m.businesses {
		if q != "" &&
			!strings.Contains(strings.ToLower(b.BusinessName), q) &&
			!strings.Contains(strings.ToLower(b.OwnerName), q) &&
			!strings.Contains(strings.ToLower(b.RegistrationNumber), q) &&
			!strings.Contains(strings.ToLower(b.OwnerIDNumber), q) &&
			!strings.Contains(strings.ToLower(b.Address), q) {
			continue
		}
		if filter.Status != "" && filter.Status != "all" && b.Status != filter.Status {
			continue
		}
		if filter.Type != "" && filter.Type != "all" && b.BusinessType != filter.Type {
			continue
		}
		result = append(result, b)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].CreatedAt.After(result[j].CreatedAt) })

	total := len(result)
	page, limit := normalizePagination(filter.Page, filter.Limit, MaxPageLimit)
	start := (page - 1) * limit
	if start >= total {
		return []Business{}, total, nil
	}
	end := start + limit
	if end > total {
		end = total
	}
	return result[start:end], total, nil
}

func (m *memoryRepository) GetBusinessByID(_ context.Context, _ ActorContext, id string) (*Business, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, b := range m.businesses {
		if b.ID == id || b.RegistrationNumber == id {
			c := b
			return &c, nil
		}
	}
	return nil, ErrNotFound
}

func (m *memoryRepository) GetBusinessByRegNo(_ context.Context, _ ActorContext, regNo string) (*Business, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, b := range m.businesses {
		if b.RegistrationNumber == regNo {
			c := b
			return &c, nil
		}
	}
	return nil, ErrNotFound
}

func (m *memoryRepository) CreateBusinessTx(_ context.Context, _ ActorContext, b *Business, autoRegYear int, initialPayment *PaymentRecord, _ map[string]any) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if b.RegistrationNumber == "" {
		b.RegistrationNumber = formatRegNo(autoRegYear, m.nextSeq("REG", autoRegYear))
	}
	for _, ex := range m.businesses {
		if ex.RegistrationNumber == b.RegistrationNumber {
			return fmt.Errorf("%w: registration number already exists", ErrConflict)
		}
	}
	m.businesses = append(m.businesses, *b)
	if initialPayment != nil {
		initialPayment.BusinessID = b.ID
		initialPayment.BusinessName = b.BusinessName
		initialPayment.RegistrationNumber = b.RegistrationNumber
		initialPayment.BusinessType = b.BusinessType
		m.payments = append(m.payments, *initialPayment)
	}
	m.auditLogs = append(m.auditLogs, "GF_BUSINESS_CREATED:"+b.ID)
	return nil
}

func (m *memoryRepository) UpdateBusinessTx(_ context.Context, _ ActorContext, b *Business, auditAction string, _ map[string]any) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	found := false
	for i, ex := range m.businesses {
		if ex.ID == b.ID {
			m.businesses[i] = *b
			found = true
			break
		}
	}
	if !found {
		return ErrNotFound
	}
	for i, p := range m.payments {
		if p.BusinessID == b.ID && p.Status == string(PaymentStatusUnpaid) && !p.IsReversed {
			m.payments[i].BusinessName = b.BusinessName
			m.payments[i].RegistrationNumber = b.RegistrationNumber
			m.payments[i].BusinessType = b.BusinessType
		}
	}
	m.auditLogs = append(m.auditLogs, auditAction+":"+b.ID)
	return nil
}

func (m *memoryRepository) GetPayments(_ context.Context, _ ActorContext, filter PaymentFilterParams) ([]PaymentRecord, int, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	result := make([]PaymentRecord, 0)
	q := strings.TrimSpace(strings.ToLower(filter.Search))
	for _, p := range m.payments {
		if !filter.IncludeReversed && filter.Status != "reversed" && p.IsReversed {
			continue
		}
		if filter.FeeYear > 0 && p.FeeYear != filter.FeeYear {
			continue
		}
		if q != "" &&
			!strings.Contains(strings.ToLower(p.BusinessName), q) &&
			!strings.Contains(strings.ToLower(p.RegistrationNumber), q) &&
			!strings.Contains(strings.ToLower(derefStr(p.ReceiptNumber)), q) {
			continue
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
	sort.Slice(result, func(i, j int) bool { return result[i].CreatedAt.After(result[j].CreatedAt) })
	total := len(result)
	page, limit := normalizePagination(filter.Page, filter.Limit, MaxPageLimit)
	start := (page - 1) * limit
	if start >= total {
		return []PaymentRecord{}, total, nil
	}
	end := start + limit
	if end > total {
		end = total
	}
	return result[start:end], total, nil
}

func (m *memoryRepository) GetPaymentByID(_ context.Context, _ ActorContext, id string) (*PaymentRecord, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, p := range m.payments {
		if p.ID == id {
			c := p
			return &c, nil
		}
	}
	return nil, ErrNotFound
}

func (m *memoryRepository) GetActivePaymentByBusinessAndYear(_ context.Context, _ ActorContext, businessID string, year int) (*PaymentRecord, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, p := range m.payments {
		if p.BusinessID == businessID && p.FeeYear == year && !p.IsReversed {
			c := p
			return &c, nil
		}
	}
	return nil, ErrNotFound
}

func (m *memoryRepository) GetPaymentByIdempotencyKey(_ context.Context, _ ActorContext, key string) (*PaymentRecord, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, p := range m.payments {
		if p.IdempotencyKey != nil && *p.IdempotencyKey == key {
			c := p
			return &c, nil
		}
	}
	return nil, ErrNotFound
}

func (m *memoryRepository) RecordPaymentTx(_ context.Context, _ ActorContext, p *PaymentRecord, autoReceipt bool, _ map[string]any) (*PaymentRecord, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if p.IdempotencyKey != nil && *p.IdempotencyKey != "" {
		for _, ex := range m.payments {
			if ex.IdempotencyKey != nil && *ex.IdempotencyKey == *p.IdempotencyKey {
				c := ex
				return &c, nil
			}
		}
	}
	for _, ex := range m.payments {
		if ex.BusinessID == p.BusinessID && ex.FeeYear == p.FeeYear && !ex.IsReversed {
			return nil, fmt.Errorf("%w: an active fee record already exists for this business and year", ErrConflict)
		}
	}
	if p.Status == string(PaymentStatusPaid) && autoReceipt && (p.ReceiptNumber == nil || strings.TrimSpace(*p.ReceiptNumber) == "") {
		rec := formatReceiptNo(p.FeeYear, m.nextSeq("REC", p.FeeYear))
		p.ReceiptNumber = &rec
	}
	if p.ReceiptNumber != nil && !p.IsReversed {
		for _, ex := range m.payments {
			if !ex.IsReversed && ex.ReceiptNumber != nil && *ex.ReceiptNumber == *p.ReceiptNumber {
				return nil, fmt.Errorf("%w: receipt number already exists", ErrConflict)
			}
		}
	}
	m.payments = append(m.payments, *p)
	m.auditLogs = append(m.auditLogs, "GF_PAYMENT_RECORDED:"+p.ID)
	c := *p
	return &c, nil
}

func (m *memoryRepository) UpdatePaymentTx(_ context.Context, _ ActorContext, p *PaymentRecord, autoReceipt bool, _ map[string]any) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if p.Status == string(PaymentStatusPaid) && autoReceipt && (p.ReceiptNumber == nil || strings.TrimSpace(*p.ReceiptNumber) == "") {
		rec := formatReceiptNo(p.FeeYear, m.nextSeq("REC", p.FeeYear))
		p.ReceiptNumber = &rec
	}
	for i, ex := range m.payments {
		if ex.ID == p.ID && !ex.IsReversed {
			m.payments[i] = *p
			m.auditLogs = append(m.auditLogs, "GF_PAYMENT_UPDATED:"+p.ID)
			return nil
		}
	}
	return ErrNotFound
}

func (m *memoryRepository) ReversePaymentTx(_ context.Context, actor ActorContext, id, reason string) (*PaymentRecord, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i, ex := range m.payments {
		if ex.ID == id {
			if ex.IsReversed {
				return nil, ErrAlreadyReversed
			}
			now := time.Now().UTC()
			var uid *int
			if actor.UserID > 0 {
				v := actor.UserID
				uid = &v
			}
			ex.IsReversed = true
			ex.Status = string(PaymentStatusReversed)
			ex.ReversedAt = &now
			ex.ReversedBy = uid
			ex.ReversalReason = &reason
			ex.UpdatedBy = uid
			ex.UpdatedAt = now
			m.payments[i] = ex
			m.auditLogs = append(m.auditLogs, "GF_PAYMENT_REVERSED:"+id)
			c := ex
			return &c, nil
		}
	}
	return nil, ErrNotFound
}

func (m *memoryRepository) GetCategories(_ context.Context, _ ActorContext) ([]BusinessCategory, error) {
	out := make([]BusinessCategory, len(GazettedBusinessCategories))
	copy(out, GazettedBusinessCategories)
	return out, nil
}

func (m *memoryRepository) GetAvailableYears(_ context.Context, _ ActorContext) ([]int, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var years []int
	for _, p := range m.payments {
		if !p.IsReversed {
			years = append(years, p.FeeYear)
		}
	}
	return mergeCurrentYear(years), nil
}

func (m *memoryRepository) GetDashboard(_ context.Context, _ ActorContext, filter DashboardFilterParams) (*DashboardResponse, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	page, limit := normalizePagination(filter.Page, filter.Limit, MaxPageLimit)
	records := make([]BusinessFeeRecord, 0)
	typeSet := map[string]bool{}
	var expectedCents, collectedCents int64
	var paid, unpaid int
	var years []int

	payMap := map[string]PaymentRecord{}
	for _, p := range m.payments {
		if !p.IsReversed {
			years = append(years, p.FeeYear)
			if p.FeeYear == filter.Year {
				payMap[p.BusinessID] = p
			}
		}
	}

	q := strings.TrimSpace(strings.ToLower(filter.Search))
	for _, b := range m.businesses {
		p, hasP := payMap[b.ID]
		if !hasP && (b.Status != "active" || b.CreatedAt.In(colomboLoc()).Year() > filter.Year) {
			continue
		}
		amt := b.Price
		st := "unpaid"
		id := fmt.Sprintf("unbilled-%s-%d", b.ID, filter.Year)
		var pDate, recNo *string
		if hasP {
			amt = p.Amount
			st = p.Status
			id = p.ID
			pDate = p.PaymentDate
			recNo = p.ReceiptNumber
		}
		c, _ := toCents(amt)
		expectedCents += c
		if st == "paid" {
			paid++
			collectedCents += c
		} else {
			unpaid++
		}
		if b.BusinessType != "" {
			typeSet[b.BusinessType] = true
		}
		if q != "" &&
			!strings.Contains(strings.ToLower(b.BusinessName), q) &&
			!strings.Contains(strings.ToLower(b.RegistrationNumber), q) &&
			!strings.Contains(strings.ToLower(b.OwnerName), q) &&
			!strings.Contains(strings.ToLower(b.OwnerIDNumber), q) &&
			!strings.Contains(strings.ToLower(b.Address), q) &&
			!strings.Contains(strings.ToLower(b.ContactNumber), q) &&
			!strings.Contains(strings.ToLower(derefStr(recNo)), q) {
			continue
		}
		if filter.Status == "paid" && st != "paid" {
			continue
		}
		if filter.Status == "unpaid" && st == "paid" {
			continue
		}
		if filter.Type != "" && filter.Type != "all" && b.BusinessType != filter.Type {
			continue
		}
		records = append(records, BusinessFeeRecord{
			ID: id, BusinessID: b.ID, RegistrationNumber: b.RegistrationNumber, BusinessName: b.BusinessName,
			OwnerName: b.OwnerName, OwnerIDNumber: b.OwnerIDNumber, BusinessType: b.BusinessType,
			CategorySinhalaName: b.CategorySinhalaName, CategoryID: b.CategoryID, Address: b.Address,
			ContactNumber: b.ContactNumber, Ward: b.Ward, FeeYear: filter.Year, FeeAmount: amt,
			Status: st, PaymentDate: pDate, ReceiptNumber: recNo,
		})
	}
	types := make([]string, 0, len(typeSet))
	for t := range typeSet {
		types = append(types, t)
	}
	sort.Strings(types)
	total := len(records)
	start := (page - 1) * limit
	if start >= total {
		records = []BusinessFeeRecord{}
	} else {
		end := start + limit
		if end > total {
			end = total
		}
		records = records[start:end]
	}
	return &DashboardResponse{
		Year: filter.Year, AvailableYears: mergeCurrentYear(years),
		Stats:   buildStats(paid+unpaid, paid, unpaid, expectedCents, collectedCents),
		Records: records, Total: total, Page: page, Limit: limit, BusinessTypes: types,
	}, nil
}

func (m *memoryRepository) GetAnnualRecords(_ context.Context, _ ActorContext, filter DashboardFilterParams) (*AnnualRecordsResponse, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	page, limit := normalizePagination(filter.Page, filter.Limit, MaxExportRowLimit)
	records := make([]AnnualRecordItem, 0)
	var expectedCents, collectedCents int64
	var paid, unpaid int
	var years []int

	payMap := map[string]PaymentRecord{}
	for _, p := range m.payments {
		if !p.IsReversed {
			years = append(years, p.FeeYear)
			if p.FeeYear == filter.Year {
				payMap[p.BusinessID] = p
			}
		}
	}
	q := strings.TrimSpace(strings.ToLower(filter.Search))
	for _, b := range m.businesses {
		p, hasP := payMap[b.ID]
		if !hasP && (b.Status != "active" || b.CreatedAt.In(colomboLoc()).Year() > filter.Year) {
			continue
		}
		amt := b.Price
		st := "unpaid"
		var pDate, recNo, notes *string
		if hasP {
			amt = p.Amount
			st = p.Status
			pDate = p.PaymentDate
			recNo = p.ReceiptNumber
			notes = p.Notes
		}
		c, _ := toCents(amt)
		expectedCents += c
		if st == "paid" {
			paid++
			collectedCents += c
		} else {
			unpaid++
		}
		if q != "" &&
			!strings.Contains(strings.ToLower(b.BusinessName), q) &&
			!strings.Contains(strings.ToLower(b.RegistrationNumber), q) &&
			!strings.Contains(strings.ToLower(b.OwnerName), q) &&
			!strings.Contains(strings.ToLower(b.OwnerIDNumber), q) &&
			!strings.Contains(strings.ToLower(b.Address), q) &&
			!strings.Contains(strings.ToLower(derefStr(recNo)), q) {
			continue
		}
		if filter.Status != "" && filter.Status != "all" && st != filter.Status {
			continue
		}
		if filter.Type != "" && filter.Type != "all" && b.BusinessType != filter.Type {
			continue
		}
		records = append(records, AnnualRecordItem{
			BusinessID: b.ID, RegistrationNumber: b.RegistrationNumber, BusinessName: b.BusinessName,
			OwnerName: b.OwnerName, OwnerIDNumber: b.OwnerIDNumber, Address: b.Address,
			ContactNumber: b.ContactNumber, BusinessType: b.BusinessType, CategorySinhalaName: b.CategorySinhalaName,
			FeeYear: filter.Year, Amount: amt, PaymentStatus: st, PaymentDate: pDate,
			BusinessStatus: b.Status, ReceiptNumber: recNo, Notes: notes,
		})
	}
	total := len(records)
	start := (page - 1) * limit
	if start >= total {
		records = []AnnualRecordItem{}
	} else {
		end := start + limit
		if end > total {
			end = total
		}
		records = records[start:end]
	}
	return &AnnualRecordsResponse{
		Year: filter.Year, AvailableYears: mergeCurrentYear(years),
		Stats:   buildStats(paid+unpaid, paid, unpaid, expectedCents, collectedCents),
		Records: records, Total: total, Page: page, Limit: limit,
	}, nil
}

func (m *memoryRepository) PeekNextRegistrationNumber(_ context.Context, _ ActorContext, year int) (string, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return formatRegNo(year, m.sequences[fmt.Sprintf("REG-%d", year)]+1), nil
}

func (m *memoryRepository) PeekNextReceiptNumber(_ context.Context, _ ActorContext, year int) (string, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return formatReceiptNo(year, m.sequences[fmt.Sprintf("REC-%d", year)]+1), nil
}
