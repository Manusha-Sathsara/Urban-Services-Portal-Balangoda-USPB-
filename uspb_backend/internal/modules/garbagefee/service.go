package garbagefee

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Service encapsulates validated, RLS-aware, audited Garbage Fee business logic.
type Service interface {
	ListBusinesses(ctx context.Context, actor ActorContext, filter BusinessFilterParams) ([]Business, int, error)
	GetBusiness(ctx context.Context, actor ActorContext, id string) (*Business, error)
	RegisterBusiness(ctx context.Context, actor ActorContext, req CreateBusinessRequest) (*Business, error)
	UpdateBusiness(ctx context.Context, actor ActorContext, id string, req UpdateBusinessRequest) (*Business, error)
	ToggleBusinessStatus(ctx context.Context, actor ActorContext, id string) (*Business, error)

	ListPayments(ctx context.Context, actor ActorContext, filter PaymentFilterParams) ([]PaymentRecord, int, error)
	GetPayment(ctx context.Context, actor ActorContext, id string) (*PaymentRecord, error)
	RecordPayment(ctx context.Context, actor ActorContext, req CreatePaymentRequest) (*PaymentRecord, error)
	UpdatePayment(ctx context.Context, actor ActorContext, id string, req UpdatePaymentRequest) (*PaymentRecord, error)
	ReversePayment(ctx context.Context, actor ActorContext, id, reason string) (*PaymentRecord, error)

	GetDashboard(ctx context.Context, actor ActorContext, filter DashboardFilterParams) (*DashboardResponse, error)
	GetAnnualRecords(ctx context.Context, actor ActorContext, filter DashboardFilterParams) (*AnnualRecordsResponse, error)
	ListCategories(ctx context.Context, actor ActorContext) ([]BusinessCategory, error)
	GetNextRegistrationNumber(ctx context.Context, actor ActorContext, year int) (string, error)
	GetNextReceiptNumber(ctx context.Context, actor ActorContext, year int) (string, error)
}

type service struct {
	repo Repository
}

// NewService creates a new garbage fee service instance.
func NewService(repo Repository) Service {
	return &service{repo: repo}
}

func (s *service) ListBusinesses(ctx context.Context, actor ActorContext, filter BusinessFilterParams) ([]Business, int, error) {
	if filter.Status != "" && filter.Status != "all" && filter.Status != "active" && filter.Status != "inactive" {
		return nil, 0, fmt.Errorf("%w: invalid status filter", ErrValidation)
	}
	filter.Page, filter.Limit = normalizePagination(filter.Page, filter.Limit, MaxPageLimit)
	return s.repo.GetBusinesses(ctx, actor, filter)
}

func (s *service) GetBusiness(ctx context.Context, actor ActorContext, id string) (*Business, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, fmt.Errorf("%w: business ID is required", ErrValidation)
	}
	return s.repo.GetBusinessByID(ctx, actor, id)
}

func findCategory(cats []BusinessCategory, id *int, name string) (*BusinessCategory, error) {
	if id != nil {
		if *id <= 0 {
			return nil, fmt.Errorf("%w: invalid category ID", ErrValidation)
		}
		for i := range cats {
			if cats[i].ID == *id {
				return &cats[i], nil
			}
		}
		return nil, fmt.Errorf("%w: unknown business category ID %d", ErrValidation, *id)
	}
	if norm := strings.TrimSpace(strings.ToLower(name)); norm != "" {
		for i := range cats {
			if strings.ToLower(cats[i].EnglishName) == norm || strings.ToLower(cats[i].SinhalaName) == norm {
				return &cats[i], nil
			}
		}
	}
	return nil, nil
}

func resolveTariff(actor ActorContext, cat *BusinessCategory, requestedPrice *float64, overrideReason *string) (float64, *string, error) {
	reason := nullIfEmpty(overrideReason)
	if cat != nil && cat.Price != nil {
		officialCents, _ := toCents(*cat.Price)
		if requestedPrice != nil {
			reqCents, err := validateMoney(*requestedPrice, false)
			if err != nil {
				return 0, nil, err
			}
			if reqCents != officialCents {
				if actor.Role != RoleAdmin || reason == nil {
					return 0, nil, fmt.Errorf("%w: fixed gazetted tariff for %s is LKR %.2f; overrides require ADMIN role and a written reason", ErrValidation, cat.EnglishName, *cat.Price)
				}
				return fromCents(reqCents), reason, nil
			}
		}
		return fromCents(officialCents), nil, nil
	}

	if requestedPrice == nil {
		return 0, reason, nil
	}
	cents, err := validateMoney(*requestedPrice, true)
	if err != nil {
		return 0, nil, err
	}
	return fromCents(cents), reason, nil
}

func (s *service) RegisterBusiness(ctx context.Context, actor ActorContext, req CreateBusinessRequest) (*Business, error) {
	req.BusinessName = strings.TrimSpace(req.BusinessName)
	req.OwnerName = strings.TrimSpace(req.OwnerName)
	req.Address = strings.TrimSpace(req.Address)
	req.Ward = strings.TrimSpace(req.Ward)
	req.BusinessType = strings.TrimSpace(req.BusinessType)
	req.CategorySinhalaName = strings.TrimSpace(req.CategorySinhalaName)

	if req.BusinessName == "" || len(req.BusinessName) > MaxTextLongLen {
		return nil, fmt.Errorf("%w: business name is required (max %d chars)", ErrValidation, MaxTextLongLen)
	}
	if req.OwnerName == "" || len(req.OwnerName) > MaxTextLongLen {
		return nil, fmt.Errorf("%w: owner name is required (max %d chars)", ErrValidation, MaxTextLongLen)
	}
	if req.Address == "" {
		return nil, fmt.Errorf("%w: address is required", ErrValidation)
	}
	nic, err := validateOptionalNIC(req.OwnerIDNumber)
	if err != nil {
		return nil, err
	}
	phone, err := validatePhone(req.ContactNumber)
	if err != nil {
		return nil, err
	}

	status := strings.TrimSpace(strings.ToLower(req.Status))
	if status == "" {
		status = string(BusinessStatusActive)
	} else if status != string(BusinessStatusActive) && status != string(BusinessStatusInactive) {
		return nil, fmt.Errorf("%w: status must be 'active' or 'inactive'", ErrValidation)
	}

	targetYear := colomboYear()
	if req.FeeYear != nil {
		if err := validateFeeYear(*req.FeeYear); err != nil {
			return nil, err
		}
		targetYear = *req.FeeYear
	}

	regNo := strings.TrimSpace(req.RegistrationNumber)
	if len(regNo) > MaxTextShortLen {
		return nil, fmt.Errorf("%w: registration number too long", ErrValidation)
	}

	cats, err := s.repo.GetCategories(ctx, actor)
	if err != nil {
		return nil, err
	}
	cat, err := findCategory(cats, req.CategoryID, req.BusinessType)
	if err != nil {
		return nil, err
	}
	if cat == nil && req.BusinessType == "" {
		return nil, fmt.Errorf("%w: business category or type is required", ErrValidation)
	}

	var catID *int
	bType := req.BusinessType
	sinhalaName := req.CategorySinhalaName
	if cat != nil {
		id := cat.ID
		catID = &id
		bType = cat.EnglishName
		sinhalaName = cat.SinhalaName
	}

	price, overrideReason, err := resolveTariff(actor, cat, req.Price, req.FeeOverrideReason)
	if err != nil {
		return nil, err
	}

	if req.Ward == "" {
		req.Ward = "Ward 01 - Balangoda Town"
	} else if len(req.Ward) > MaxTextMedLen {
		return nil, fmt.Errorf("%w: ward name too long", ErrValidation)
	}

	now := time.Now().UTC()
	var actorID *int
	if actor.UserID > 0 {
		id := actor.UserID
		actorID = &id
	}

	business := &Business{
		ID:                  "biz-" + uuid.NewString(),
		RegistrationNumber:  regNo,
		BusinessName:        req.BusinessName,
		OwnerName:           req.OwnerName,
		OwnerIDNumber:       nic,
		BusinessType:        bType,
		CategorySinhalaName: sinhalaName,
		CategoryID:          catID,
		Price:               price,
		FeeOverrideReason:   overrideReason,
		Ward:                req.Ward,
		Address:             req.Address,
		ContactNumber:       phone,
		Status:              status,
		CreatedBy:           actorID,
		UpdatedBy:           actorID,
		CreatedAt:           now,
		UpdatedAt:           now,
	}

	var initialPayment *PaymentRecord
	if status == string(BusinessStatusActive) {
		note := fmt.Sprintf("Initial annual assessment for %d.", targetYear)
		initialPayment = &PaymentRecord{
			ID:                "pay-" + uuid.NewString(),
			FeeYear:           targetYear,
			Amount:            business.Price,
			Status:            string(PaymentStatusUnpaid),
			Notes:             &note,
			FeeOverrideReason: overrideReason,
			CreatedBy:         actorID,
			UpdatedBy:         actorID,
			CreatedAt:         now,
			UpdatedAt:         now,
		}
	}

	if err := s.repo.CreateBusinessTx(ctx, actor, business, targetYear, initialPayment, nil); err != nil {
		return nil, err
	}
	return business, nil
}

func (s *service) UpdateBusiness(ctx context.Context, actor ActorContext, id string, req UpdateBusinessRequest) (*Business, error) {
	business, err := s.repo.GetBusinessByID(ctx, actor, strings.TrimSpace(id))
	if err != nil {
		return nil, err
	}

	if req.BusinessName != nil {
		v := strings.TrimSpace(*req.BusinessName)
		if v == "" || len(v) > MaxTextLongLen {
			return nil, fmt.Errorf("%w: invalid business name", ErrValidation)
		}
		business.BusinessName = v
	}
	if req.RegistrationNumber != nil {
		v := strings.TrimSpace(*req.RegistrationNumber)
		if v == "" || len(v) > MaxTextShortLen {
			return nil, fmt.Errorf("%w: invalid registration number", ErrValidation)
		}
		business.RegistrationNumber = v
	}
	if req.OwnerName != nil {
		v := strings.TrimSpace(*req.OwnerName)
		if v == "" || len(v) > MaxTextLongLen {
			return nil, fmt.Errorf("%w: invalid owner name", ErrValidation)
		}
		business.OwnerName = v
	}
	if req.OwnerIDNumber != nil {
		nic, err := validateOptionalNIC(*req.OwnerIDNumber)
		if err != nil {
			return nil, err
		}
		business.OwnerIDNumber = nic
	}
	if req.Address != nil {
		v := strings.TrimSpace(*req.Address)
		if v == "" {
			return nil, fmt.Errorf("%w: address cannot be empty", ErrValidation)
		}
		business.Address = v
	}
	if req.ContactNumber != nil {
		phone, err := validatePhone(*req.ContactNumber)
		if err != nil {
			return nil, err
		}
		business.ContactNumber = phone
	}
	if req.Ward != nil {
		v := strings.TrimSpace(*req.Ward)
		if len(v) > MaxTextMedLen {
			return nil, fmt.Errorf("%w: ward name too long", ErrValidation)
		}
		if v != "" {
			business.Ward = v
		}
	}
	if req.Status != nil {
		v := strings.TrimSpace(strings.ToLower(*req.Status))
		if v != string(BusinessStatusActive) && v != string(BusinessStatusInactive) {
			return nil, fmt.Errorf("%w: status must be 'active' or 'inactive'", ErrValidation)
		}
		business.Status = v
	}

	cats, err := s.repo.GetCategories(ctx, actor)
	if err != nil {
		return nil, err
	}
	var currentCat *BusinessCategory
	if req.CategoryID != nil {
		cat, err := findCategory(cats, req.CategoryID, "")
		if err != nil {
			return nil, err
		}
		currentCat = cat
		cid := cat.ID
		business.CategoryID = &cid
		business.BusinessType = cat.EnglishName
		business.CategorySinhalaName = cat.SinhalaName
	} else if req.BusinessType != nil {
		v := strings.TrimSpace(*req.BusinessType)
		if v == "" || len(v) > MaxTextLongLen {
			return nil, fmt.Errorf("%w: invalid business type", ErrValidation)
		}
		business.BusinessType = v
		if cat, _ := findCategory(cats, nil, v); cat != nil {
			currentCat = cat
			cid := cat.ID
			business.CategoryID = &cid
			business.CategorySinhalaName = cat.SinhalaName
		}
	} else if business.CategoryID != nil {
		currentCat, _ = findCategory(cats, business.CategoryID, "")
	}

	if req.Price != nil || (req.CategoryID != nil && currentCat != nil && currentCat.Price != nil) {
		price, reason, err := resolveTariff(actor, currentCat, req.Price, req.FeeOverrideReason)
		if err != nil {
			return nil, err
		}
		business.Price = price
		business.FeeOverrideReason = reason
	}

	if actor.UserID > 0 {
		uid := actor.UserID
		business.UpdatedBy = &uid
	}
	business.UpdatedAt = time.Now().UTC()

	if err := s.repo.UpdateBusinessTx(ctx, actor, business, "GF_BUSINESS_UPDATED", nil); err != nil {
		return nil, err
	}
	return business, nil
}

func (s *service) ToggleBusinessStatus(ctx context.Context, actor ActorContext, id string) (*Business, error) {
	business, err := s.repo.GetBusinessByID(ctx, actor, strings.TrimSpace(id))
	if err != nil {
		return nil, err
	}
	if business.Status == string(BusinessStatusActive) {
		business.Status = string(BusinessStatusInactive)
	} else {
		business.Status = string(BusinessStatusActive)
	}
	if actor.UserID > 0 {
		uid := actor.UserID
		business.UpdatedBy = &uid
	}
	business.UpdatedAt = time.Now().UTC()
	if err := s.repo.UpdateBusinessTx(ctx, actor, business, "GF_BUSINESS_STATUS_TOGGLED", nil); err != nil {
		return nil, err
	}
	return business, nil
}

func (s *service) ListPayments(ctx context.Context, actor ActorContext, filter PaymentFilterParams) ([]PaymentRecord, int, error) {
	if filter.Status != "" && filter.Status != "all" &&
		filter.Status != "paid" && filter.Status != "unpaid" && filter.Status != "reversed" {
		return nil, 0, fmt.Errorf("%w: invalid payment status filter", ErrValidation)
	}
	filter.Page, filter.Limit = normalizePagination(filter.Page, filter.Limit, MaxPageLimit)
	return s.repo.GetPayments(ctx, actor, filter)
}

func (s *service) GetPayment(ctx context.Context, actor ActorContext, id string) (*PaymentRecord, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, fmt.Errorf("%w: payment ID is required", ErrValidation)
	}
	return s.repo.GetPaymentByID(ctx, actor, id)
}

func (s *service) RecordPayment(ctx context.Context, actor ActorContext, req CreatePaymentRequest) (*PaymentRecord, error) {
	req.BusinessID = strings.TrimSpace(req.BusinessID)
	if req.BusinessID == "" {
		return nil, fmt.Errorf("%w: business ID is required", ErrValidation)
	}
	if err := validateFeeYear(req.FeeYear); err != nil {
		return nil, err
	}

	status := strings.TrimSpace(strings.ToLower(req.Status))
	if status != string(PaymentStatusPaid) && status != string(PaymentStatusUnpaid) {
		return nil, fmt.Errorf("%w: payment status must be 'paid' or 'unpaid'", ErrValidation)
	}

	business, err := s.repo.GetBusinessByID(ctx, actor, req.BusinessID)
	if err != nil {
		return nil, err
	}

	officialCents, err := toCents(business.Price)
	if err != nil {
		return nil, err
	}
	overrideReason := nullIfEmpty(req.FeeOverrideReason)

	var amount float64
	if req.Amount == nil {
		if status == string(PaymentStatusPaid) && officialCents <= 0 {
			return nil, fmt.Errorf("%w: assessed fee amount is required before marking paid", ErrValidation)
		}
		amount = fromCents(officialCents)
	} else {
		allowZero := status == string(PaymentStatusUnpaid)
		reqCents, err := validateMoney(*req.Amount, allowZero)
		if err != nil {
			return nil, err
		}
		if officialCents > 0 && reqCents != officialCents {
			if actor.Role != RoleAdmin || overrideReason == nil {
				return nil, fmt.Errorf("%w: payment amount (LKR %.2f) does not match assessed annual fee (LKR %.2f); overrides require ADMIN role and a written reason", ErrValidation, fromCents(reqCents), fromCents(officialCents))
			}
		}
		amount = fromCents(reqCents)
	}

	notes := nullIfEmpty(req.Notes)
	if notes != nil && len(*notes) > MaxNotesLen {
		return nil, fmt.Errorf("%w: notes exceed max length of %d", ErrValidation, MaxNotesLen)
	}

	var paymentDate *string
	var receiptNumber *string
	autoReceipt := false

	if status == string(PaymentStatusPaid) {
		if req.PaymentDate != nil && strings.TrimSpace(*req.PaymentDate) != "" {
			validDate, err := validateDateString(*req.PaymentDate)
			if err != nil {
				return nil, err
			}
			paymentDate = &validDate
		} else {
			today := colomboToday()
			paymentDate = &today
		}

		if req.ReceiptNumber != nil && strings.TrimSpace(*req.ReceiptNumber) != "" {
			// Prevent arbitrary receipt spoofing or sequence poisoning by non-admins.
			if actor.Role != RoleAdmin {
				return nil, fmt.Errorf("%w: receipt numbers are assigned automatically by the server; leave blank", ErrValidation)
			}
			rec := strings.TrimSpace(*req.ReceiptNumber)
			if len(rec) > MaxTextShortLen {
				return nil, fmt.Errorf("%w: receipt number too long", ErrValidation)
			}
			receiptNumber = &rec
		} else {
			autoReceipt = true
		}
	}

	var idemKey *string
	if k := strings.TrimSpace(req.IdempotencyKey); k != "" {
		if len(k) > 128 {
			return nil, fmt.Errorf("%w: idempotency key too long", ErrValidation)
		}
		idemKey = &k
	}

	now := time.Now().UTC()
	var actorID *int
	if actor.UserID > 0 {
		uid := actor.UserID
		actorID = &uid
	}

	record := &PaymentRecord{
		ID:                 "pay-" + uuid.NewString(),
		BusinessID:         business.ID,
		BusinessName:       business.BusinessName,
		RegistrationNumber: business.RegistrationNumber,
		BusinessType:       business.BusinessType,
		FeeYear:            req.FeeYear,
		Amount:             amount,
		Status:             status,
		PaymentDate:        paymentDate,
		ReceiptNumber:      receiptNumber,
		Notes:              notes,
		FeeOverrideReason:  overrideReason,
		IdempotencyKey:     idemKey,
		CreatedBy:          actorID,
		UpdatedBy:          actorID,
		CreatedAt:          now,
		UpdatedAt:          now,
	}

	return s.repo.RecordPaymentTx(ctx, actor, record, autoReceipt, nil)
}

func (s *service) UpdatePayment(ctx context.Context, actor ActorContext, id string, req UpdatePaymentRequest) (*PaymentRecord, error) {
	payment, err := s.repo.GetPaymentByID(ctx, actor, strings.TrimSpace(id))
	if err != nil {
		return nil, err
	}
	if payment.IsReversed || payment.Status == string(PaymentStatusReversed) {
		return nil, ErrAlreadyReversed
	}

	wasPaid := payment.Status == string(PaymentStatusPaid)
	if wasPaid {
		// Settled receipts are immutable except for harmless notes annotations; financial changes require reversal.
		if req.Status != nil && strings.TrimSpace(strings.ToLower(*req.Status)) != string(PaymentStatusPaid) {
			return nil, fmt.Errorf("%w: paid receipts cannot be reverted to unpaid; an ADMIN must reverse the payment with a reason", ErrConflict)
		}
		if req.Amount != nil {
			reqCents, err := validateMoney(*req.Amount, false)
			if err != nil {
				return nil, err
			}
			curCents, _ := toCents(payment.Amount)
			if reqCents != curCents {
				return nil, fmt.Errorf("%w: paid receipt amounts cannot be modified; reverse and re-record instead", ErrConflict)
			}
		}
		if req.ReceiptNumber != nil && strings.TrimSpace(*req.ReceiptNumber) != derefStr(payment.ReceiptNumber) {
			return nil, fmt.Errorf("%w: paid receipt numbers cannot be modified", ErrConflict)
		}
		if req.PaymentDate != nil && strings.TrimSpace(*req.PaymentDate) != derefStr(payment.PaymentDate) {
			return nil, fmt.Errorf("%w: paid receipt dates cannot be modified", ErrConflict)
		}
	}

	autoReceipt := false
	if req.Amount != nil && !wasPaid {
		reqCents, err := validateMoney(*req.Amount, true)
		if err != nil {
			return nil, err
		}
		business, err := s.repo.GetBusinessByID(ctx, actor, payment.BusinessID)
		if err != nil {
			return nil, err
		}
		officialCents, _ := toCents(business.Price)
		reason := nullIfEmpty(req.FeeOverrideReason)
		if officialCents > 0 && reqCents != officialCents {
			if actor.Role != RoleAdmin || reason == nil {
				return nil, fmt.Errorf("%w: amount does not match assessed annual fee (LKR %.2f); overrides require ADMIN role and reason", ErrValidation, fromCents(officialCents))
			}
		}
		payment.Amount = fromCents(reqCents)
		if reason != nil {
			payment.FeeOverrideReason = reason
		}
	}

	if req.Status != nil && !wasPaid {
		st := strings.TrimSpace(strings.ToLower(*req.Status))
		if st != string(PaymentStatusPaid) && st != string(PaymentStatusUnpaid) {
			return nil, fmt.Errorf("%w: status must be 'paid' or 'unpaid'", ErrValidation)
		}
		payment.Status = st
		if st == string(PaymentStatusPaid) {
			amtCents, _ := toCents(payment.Amount)
			if amtCents <= 0 {
				return nil, fmt.Errorf("%w: cannot mark a zero-amount record as paid", ErrValidation)
			}
			if req.PaymentDate != nil && strings.TrimSpace(*req.PaymentDate) != "" {
				validDate, err := validateDateString(*req.PaymentDate)
				if err != nil {
					return nil, err
				}
				payment.PaymentDate = &validDate
			} else if payment.PaymentDate == nil {
				today := colomboToday()
				payment.PaymentDate = &today
			}
			if req.ReceiptNumber != nil && strings.TrimSpace(*req.ReceiptNumber) != "" {
				if actor.Role != RoleAdmin {
					return nil, fmt.Errorf("%w: receipt numbers are assigned automatically by the server; leave blank", ErrValidation)
				}
				rec := strings.TrimSpace(*req.ReceiptNumber)
				payment.ReceiptNumber = &rec
			} else if payment.ReceiptNumber == nil || strings.TrimSpace(*payment.ReceiptNumber) == "" {
				autoReceipt = true
			}
		}
	}

	if req.Notes != nil {
		notes := nullIfEmpty(req.Notes)
		if notes != nil && len(*notes) > MaxNotesLen {
			return nil, fmt.Errorf("%w: notes exceed max length of %d", ErrValidation, MaxNotesLen)
		}
		payment.Notes = notes
	}

	if actor.UserID > 0 {
		uid := actor.UserID
		payment.UpdatedBy = &uid
	}
	payment.UpdatedAt = time.Now().UTC()

	if err := s.repo.UpdatePaymentTx(ctx, actor, payment, autoReceipt, nil); err != nil {
		return nil, err
	}
	return payment, nil
}

func (s *service) ReversePayment(ctx context.Context, actor ActorContext, id, reason string) (*PaymentRecord, error) {
	if actor.Role != RoleAdmin {
		return nil, fmt.Errorf("%w: only administrators may reverse recorded payments", ErrForbidden)
	}
	id = strings.TrimSpace(id)
	reason = strings.TrimSpace(reason)
	if id == "" {
		return nil, fmt.Errorf("%w: payment ID is required", ErrValidation)
	}
	if len(reason) < 5 || len(reason) > MaxNotesLen {
		return nil, fmt.Errorf("%w: reversal reason must be between 5 and %d characters", ErrValidation, MaxNotesLen)
	}
	return s.repo.ReversePaymentTx(ctx, actor, id, reason)
}

func (s *service) GetDashboard(ctx context.Context, actor ActorContext, filter DashboardFilterParams) (*DashboardResponse, error) {
	if filter.Year <= 0 {
		filter.Year = colomboYear()
	} else if err := validateFeeYear(filter.Year); err != nil {
		return nil, err
	}
	filter.Page, filter.Limit = normalizePagination(filter.Page, filter.Limit, MaxPageLimit)
	return s.repo.GetDashboard(ctx, actor, filter)
}

func (s *service) GetAnnualRecords(ctx context.Context, actor ActorContext, filter DashboardFilterParams) (*AnnualRecordsResponse, error) {
	if filter.Year <= 0 {
		filter.Year = colomboYear()
	} else if err := validateFeeYear(filter.Year); err != nil {
		return nil, err
	}
	filter.Page, filter.Limit = normalizePagination(filter.Page, filter.Limit, MaxExportRowLimit)
	return s.repo.GetAnnualRecords(ctx, actor, filter)
}

func (s *service) ListCategories(ctx context.Context, actor ActorContext) ([]BusinessCategory, error) {
	return s.repo.GetCategories(ctx, actor)
}

func (s *service) GetNextRegistrationNumber(ctx context.Context, actor ActorContext, year int) (string, error) {
	if year <= 0 {
		year = colomboYear()
	} else if err := validateFeeYear(year); err != nil {
		return "", err
	}
	return s.repo.PeekNextRegistrationNumber(ctx, actor, year)
}

func (s *service) GetNextReceiptNumber(ctx context.Context, actor ActorContext, year int) (string, error) {
	if year <= 0 {
		year = colomboYear()
	} else if err := validateFeeYear(year); err != nil {
		return "", err
	}
	return s.repo.PeekNextReceiptNumber(ctx, actor, year)
}
