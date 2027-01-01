package envcert

import (
	"context"
	"fmt"
	"log"
	"strings"
)

// Service defines validated business operations for Environmental Certificates.
type Service interface {
	ListCerts(ctx context.Context, actor ActorContext, filter CertListFilter) (*CertListResult, error)
	GetStats(ctx context.Context, actor ActorContext) (*CertStats, error)
	ListApproved(ctx context.Context, actor ActorContext, page, limit int) (*CertListResult, error)
	ListExpiringSoon(ctx context.Context, actor ActorContext, days, page, limit int) (*CertListResult, error)
	GetCert(ctx context.Context, actor ActorContext, id int) (*EnvironmentalCert, error)
	ListRenewals(ctx context.Context, actor ActorContext, certID, page, limit int) (*RenewalHistoryResult, error)
	CreateCert(ctx context.Context, actor ActorContext, input CreateCertInput) (*EnvironmentalCert, bool, error)
	UpdateCertDetails(ctx context.Context, actor ActorContext, id int, input UpdateCertInput) (*EnvironmentalCert, error)
	UpdateCertStatus(ctx context.Context, actor ActorContext, id int, input UpdateStatusInput) (*EnvironmentalCert, error)
	RenewCert(ctx context.Context, actor ActorContext, id int, input RenewCertInput) (*EnvironmentalCert, bool, error)
	CheckAndExpireCerts(ctx context.Context, actor ActorContext) (*ExpiryCheckResult, error)
}

type service struct {
	repo Repository
}

// NewService creates a new Environmental Certificate service.
func NewService(repo Repository) Service {
	return &service{repo: repo}
}

func requireEnvRole(actor ActorContext) error {
	if actor.Role != RoleAdmin && actor.Role != RoleEnvOfficer {
		return fmt.Errorf("%w: insufficient role for environmental certificates", ErrForbidden)
	}
	return nil
}

func (s *service) ListCerts(ctx context.Context, actor ActorContext, filter CertListFilter) (*CertListResult, error) {
	if err := requireEnvRole(actor); err != nil {
		return nil, err
	}
	if len(filter.Statuses) > 0 {
		normalized := make([]string, 0, len(filter.Statuses))
		seen := map[string]struct{}{}
		for _, raw := range filter.Statuses {
			st, err := normalizeStatus(raw)
			if err != nil {
				return nil, err
			}
			if _, ok := seen[st]; !ok {
				seen[st] = struct{}{}
				normalized = append(normalized, st)
			}
		}
		filter.Statuses = normalized
	}
	search, err := sanitizeSinhalaSafeText(filter.Search, maxSearchRunes, false, "search")
	if err != nil {
		return nil, err
	}
	filter.Search = search
	filter.Page, filter.Limit = normalizePagination(filter.Page, filter.Limit)
	return s.repo.List(ctx, actor, filter)
}

func (s *service) GetStats(ctx context.Context, actor ActorContext) (*CertStats, error) {
	if err := requireEnvRole(actor); err != nil {
		return nil, err
	}
	return s.repo.GetStats(ctx, actor)
}

func (s *service) ListApproved(ctx context.Context, actor ActorContext, page, limit int) (*CertListResult, error) {
	if err := requireEnvRole(actor); err != nil {
		return nil, err
	}
	page, limit = normalizePagination(page, limit)
	return s.repo.ListApproved(ctx, actor, page, limit)
}

func (s *service) ListExpiringSoon(ctx context.Context, actor ActorContext, days, page, limit int) (*CertListResult, error) {
	if err := requireEnvRole(actor); err != nil {
		return nil, err
	}
	if days <= 0 {
		days = DefaultExpiryWarnDays
	}
	if days > MaxExpiryWarnDays {
		return nil, fmt.Errorf("%w: days parameter must be between 1 and %d", ErrValidation, MaxExpiryWarnDays)
	}
	page, limit = normalizePagination(page, limit)
	return s.repo.ListExpiringSoon(ctx, actor, days, page, limit)
}

func (s *service) GetCert(ctx context.Context, actor ActorContext, id int) (*EnvironmentalCert, error) {
	if err := requireEnvRole(actor); err != nil {
		return nil, err
	}
	if id <= 0 {
		return nil, fmt.Errorf("%w: certificate ID must be a positive integer", ErrValidation)
	}
	return s.repo.GetByID(ctx, actor, id)
}

func (s *service) ListRenewals(ctx context.Context, actor ActorContext, certID, page, limit int) (*RenewalHistoryResult, error) {
	if err := requireEnvRole(actor); err != nil {
		return nil, err
	}
	if certID <= 0 {
		return nil, fmt.Errorf("%w: certificate ID must be a positive integer", ErrValidation)
	}
	page, limit = normalizePagination(page, limit)
	return s.repo.ListRenewals(ctx, actor, certID, page, limit)
}

func (s *service) CreateCert(ctx context.Context, actor ActorContext, input CreateCertInput) (*EnvironmentalCert, bool, error) {
	if err := requireEnvRole(actor); err != nil {
		return nil, false, err
	}

	businessName, err := sanitizeRequiredText(input.BusinessName, maxBusinessNameRunes, false, "business name")
	if err != nil {
		return nil, false, err
	}
	businessNameSi, err := sanitizeOptionalText(input.BusinessNameSi, maxBusinessNameRunes, false, "Sinhala business name")
	if err != nil {
		return nil, false, err
	}
	ownerName, err := sanitizeRequiredText(input.OwnerName, maxOwnerNameRunes, false, "owner name")
	if err != nil {
		return nil, false, err
	}
	ownerNameSi, err := sanitizeOptionalText(input.OwnerNameSi, maxOwnerNameRunes, false, "Sinhala owner name")
	if err != nil {
		return nil, false, err
	}
	ownerNIC, err := validateNIC(input.OwnerNIC)
	if err != nil {
		return nil, false, err
	}
	contactPhone, err := validatePhone(input.ContactPhone)
	if err != nil {
		return nil, false, err
	}
	contactEmail, err := validateOptionalEmail(input.ContactEmail)
	if err != nil {
		return nil, false, err
	}
	address, err := sanitizeRequiredText(input.Address, maxAddressRunes, true, "premises address")
	if err != nil {
		return nil, false, err
	}
	addressSi, err := sanitizeOptionalText(input.AddressSi, maxAddressRunes, true, "Sinhala premises address")
	if err != nil {
		return nil, false, err
	}
	wardNo, err := sanitizeOptionalText(input.WardNo, maxWardRunes, false, "ward")
	if err != nil {
		return nil, false, err
	}
	category, err := sanitizeRequiredText(input.BusinessCategory, maxCategoryRunes, false, "business category")
	if err != nil {
		return nil, false, err
	}
	categorySi, err := sanitizeOptionalText(input.BusinessCategorySi, maxCategorySiRunes, false, "Sinhala business category")
	if err != nil {
		return nil, false, err
	}
	specialCondSi, err := sanitizeOptionalText(input.SpecialConditionsSi, maxConditionsSiRunes, true, "special conditions")
	if err != nil {
		return nil, false, err
	}
	validityYears, err := validateValidityYears(input.ValidityYears, DefaultValidityYears)
	if err != nil {
		return nil, false, err
	}
	idempotencyKey, err := sanitizeIdempotencyKey(input.IdempotencyKey)
	if err != nil {
		return nil, false, err
	}

	cleaned := CreateCertInput{
		BusinessName:        businessName,
		BusinessNameSi:      businessNameSi,
		OwnerName:           ownerName,
		OwnerNameSi:         ownerNameSi,
		OwnerNIC:            ownerNIC,
		ContactPhone:        contactPhone,
		ContactEmail:        contactEmail,
		Address:             address,
		AddressSi:           addressSi,
		WardNo:              wardNo,
		BusinessCategory:    category,
		BusinessCategorySi:  categorySi,
		SpecialConditionsSi: specialCondSi,
		ValidityYears:       &validityYears,
		IdempotencyKey:      idempotencyKey,
	}

	created, replayed, err := s.repo.Create(ctx, actor, cleaned)
	if err != nil {
		return nil, false, err
	}
	log.Printf("[envcert] created application id=%d reg=%s actor=%d replayed=%t", created.ID, sanitizeLogValue(created.RegistrationNo), actor.UserID, replayed)
	return created, replayed, nil
}

func (s *service) UpdateCertDetails(ctx context.Context, actor ActorContext, id int, input UpdateCertInput) (*EnvironmentalCert, error) {
	if err := requireEnvRole(actor); err != nil {
		return nil, err
	}
	if id <= 0 {
		return nil, fmt.Errorf("%w: certificate ID must be a positive integer", ErrValidation)
	}

	var cleaned UpdateCertInput
	if input.BusinessName != nil {
		v, err := sanitizeRequiredText(*input.BusinessName, maxBusinessNameRunes, false, "business name")
		if err != nil {
			return nil, err
		}
		cleaned.BusinessName = &v
	}
	if input.BusinessNameSi != nil {
		v, err := sanitizeSinhalaSafeText(*input.BusinessNameSi, maxBusinessNameRunes, false, "Sinhala business name")
		if err != nil {
			return nil, err
		}
		cleaned.BusinessNameSi = &v
	}
	if input.OwnerName != nil {
		v, err := sanitizeRequiredText(*input.OwnerName, maxOwnerNameRunes, false, "owner name")
		if err != nil {
			return nil, err
		}
		cleaned.OwnerName = &v
	}
	if input.OwnerNameSi != nil {
		v, err := sanitizeSinhalaSafeText(*input.OwnerNameSi, maxOwnerNameRunes, false, "Sinhala owner name")
		if err != nil {
			return nil, err
		}
		cleaned.OwnerNameSi = &v
	}
	if input.OwnerNIC != nil {
		v, err := validateNIC(*input.OwnerNIC)
		if err != nil {
			return nil, err
		}
		cleaned.OwnerNIC = &v
	}
	if input.ContactPhone != nil {
		v, err := validatePhone(*input.ContactPhone)
		if err != nil {
			return nil, err
		}
		cleaned.ContactPhone = &v
	}
	if input.ContactEmail != nil {
		trimmed := strings.TrimSpace(*input.ContactEmail)
		if trimmed == "" {
			empty := ""
			cleaned.ContactEmail = &empty
		} else {
			v, err := validateOptionalEmail(&trimmed)
			if err != nil {
				return nil, err
			}
			cleaned.ContactEmail = v
		}
	}
	if input.Address != nil {
		v, err := sanitizeRequiredText(*input.Address, maxAddressRunes, true, "premises address")
		if err != nil {
			return nil, err
		}
		cleaned.Address = &v
	}
	if input.AddressSi != nil {
		v, err := sanitizeSinhalaSafeText(*input.AddressSi, maxAddressRunes, true, "Sinhala premises address")
		if err != nil {
			return nil, err
		}
		cleaned.AddressSi = &v
	}
	if input.WardNo != nil {
		v, err := sanitizeSinhalaSafeText(*input.WardNo, maxWardRunes, false, "ward")
		if err != nil {
			return nil, err
		}
		cleaned.WardNo = &v
	}
	if input.BusinessCategory != nil {
		v, err := sanitizeRequiredText(*input.BusinessCategory, maxCategoryRunes, false, "business category")
		if err != nil {
			return nil, err
		}
		cleaned.BusinessCategory = &v
	}
	if input.BusinessCategorySi != nil {
		v, err := sanitizeSinhalaSafeText(*input.BusinessCategorySi, maxCategorySiRunes, false, "Sinhala business category")
		if err != nil {
			return nil, err
		}
		cleaned.BusinessCategorySi = &v
	}
	if input.SpecialConditionsSi != nil {
		v, err := sanitizeSinhalaSafeText(*input.SpecialConditionsSi, maxConditionsSiRunes, true, "special conditions")
		if err != nil {
			return nil, err
		}
		cleaned.SpecialConditionsSi = &v
	}

	return s.repo.UpdateDetails(ctx, actor, id, cleaned)
}

func (s *service) UpdateCertStatus(ctx context.Context, actor ActorContext, id int, input UpdateStatusInput) (*EnvironmentalCert, error) {
	if err := requireEnvRole(actor); err != nil {
		return nil, err
	}
	if id <= 0 {
		return nil, fmt.Errorf("%w: certificate ID must be a positive integer", ErrValidation)
	}
	targetStatus, err := normalizeStatus(input.Status)
	if err != nil {
		return nil, err
	}
	notes, err := sanitizeOptionalText(input.InspectionNotes, maxNotesRunes, true, "inspection notes")
	if err != nil {
		return nil, err
	}
	reason, err := sanitizeOptionalText(input.RejectionReason, maxNotesRunes, true, "rejection reason")
	if err != nil {
		return nil, err
	}
	if targetStatus == StatusRejected && reason == nil && notes == nil {
		return nil, fmt.Errorf("%w: provide a rejection reason or inspection note before rejecting", ErrValidation)
	}
	if targetStatus == StatusRejected && reason == nil && notes != nil {
		reason = notes
	}
	if targetStatus == StatusPending && notes == nil && reason == nil {
		return nil, fmt.Errorf("%w: provide a reason note when reopening a rejected application", ErrValidation)
	}
	var validYearsPtr *int
	if targetStatus == StatusApproved && input.ValidityYears != nil {
		y, err := validateValidityYears(input.ValidityYears, DefaultValidityYears)
		if err != nil {
			return nil, err
		}
		validYearsPtr = &y
	}

	cleaned := UpdateStatusInput{
		Status:          targetStatus,
		InspectionNotes: notes,
		RejectionReason: reason,
		ValidityYears:   validYearsPtr,
	}
	updated, err := s.repo.UpdateStatus(ctx, actor, id, cleaned)
	if err != nil {
		return nil, err
	}
	log.Printf("[envcert] status updated id=%d status=%s actor=%d", updated.ID, sanitizeLogValue(updated.Status), actor.UserID)
	return updated, nil
}

func (s *service) RenewCert(ctx context.Context, actor ActorContext, id int, input RenewCertInput) (*EnvironmentalCert, bool, error) {
	if err := requireEnvRole(actor); err != nil {
		return nil, false, err
	}
	if id <= 0 {
		return nil, false, fmt.Errorf("%w: certificate ID must be a positive integer", ErrValidation)
	}
	validityYears, err := validateValidityYears(input.ValidityYears, DefaultValidityYears)
	if err != nil {
		return nil, false, err
	}
	notes, err := sanitizeOptionalText(input.Notes, maxNotesRunes, true, "renewal notes")
	if err != nil {
		return nil, false, err
	}
	idempotencyKey, err := sanitizeIdempotencyKey(input.IdempotencyKey)
	if err != nil {
		return nil, false, err
	}

	cleaned := RenewCertInput{
		ValidityYears:  &validityYears,
		Notes:          notes,
		IdempotencyKey: idempotencyKey,
	}
	renewed, replayed, err := s.repo.Renew(ctx, actor, id, cleaned)
	if err != nil {
		return nil, false, err
	}
	log.Printf("[envcert] renewed certificate id=%d reg=%s actor=%d years=%d replayed=%t",
		renewed.ID, sanitizeLogValue(renewed.RegistrationNo), actor.UserID, validityYears, replayed)
	return renewed, replayed, nil
}

func (s *service) CheckAndExpireCerts(ctx context.Context, actor ActorContext) (*ExpiryCheckResult, error) {
	if err := requireEnvRole(actor); err != nil {
		return nil, err
	}
	return s.repo.FlagExpired(ctx, actor)
}
