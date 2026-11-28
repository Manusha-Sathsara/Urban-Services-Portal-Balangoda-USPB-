package garbagefee

import (
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

// Service interface encapsulates business logic for garbage fee management
type Service interface {
	ListBusinesses(filter BusinessFilterParams) ([]Business, int, error)
	GetBusiness(id string) (*Business, error)
	RegisterBusiness(req CreateBusinessRequest) (*Business, error)
	UpdateBusiness(id string, req UpdateBusinessRequest) (*Business, error)
	ToggleBusinessStatus(id string) (*Business, error)
	DeleteBusiness(id string) error

	ListPayments(filter PaymentFilterParams) ([]PaymentRecord, int, error)
	GetPayment(id string) (*PaymentRecord, error)
	RecordPayment(req CreatePaymentRequest) (*PaymentRecord, error)
	UpdatePayment(id string, req UpdatePaymentRequest) (*PaymentRecord, error)
	DeletePayment(id string) error

	GetDashboard(year int, search, status, businessType string) (*DashboardResponse, error)
	GetAnnualRecords(year int, search, status, businessType string, page, limit int) (*AnnualRecordsResponse, error)
	ListCategories() []BusinessCategory
	GetNextRegistrationNumber(year int) (string, error)
	GetNextReceiptNumber(year int) (string, error)
}

type service struct {
	repo Repository
}

// NewService creates a new garbage fee service instance
func NewService(repo Repository) Service {
	return &service{repo: repo}
}

func (s *service) ListBusinesses(filter BusinessFilterParams) ([]Business, int, error) {
	return s.repo.GetBusinesses(filter)
}

func (s *service) GetBusiness(id string) (*Business, error) {
	return s.repo.GetBusinessByID(id)
}

func (s *service) RegisterBusiness(req CreateBusinessRequest) (*Business, error) {
	req.BusinessName = strings.TrimSpace(req.BusinessName)
	if req.BusinessName == "" {
		return nil, errors.New("business name is required")
	}

	req.OwnerName = strings.TrimSpace(req.OwnerName)
	if req.OwnerName == "" {
		return nil, errors.New("owner name is required")
	}

	req.Address = strings.TrimSpace(req.Address)
	if req.Address == "" {
		return nil, errors.New("address is required")
	}

	req.ContactNumber = strings.TrimSpace(req.ContactNumber)
	if req.ContactNumber == "" {
		return nil, errors.New("contact telephone number is required")
	}

	targetYear := time.Now().Year()
	if req.FeeYear != nil && *req.FeeYear > 2000 {
		targetYear = *req.FeeYear
	}

	// Auto-generate registration number if not provided
	regNo := strings.TrimSpace(req.RegistrationNumber)
	if regNo == "" {
		generated, err := s.repo.GetNextRegistrationNumber(targetYear)
		if err != nil {
			return nil, fmt.Errorf("failed to generate registration number: %w", err)
		}
		regNo = generated
	}

	// Look up category if specified
	var catID *int
	bType := strings.TrimSpace(req.BusinessType)
	sinhalaName := strings.TrimSpace(req.CategorySinhalaName)
	var establishedPrice float64

	if req.CategoryID != nil && *req.CategoryID > 0 {
		cat := FindCategoryByID(*req.CategoryID)
		if cat != nil {
			catID = &cat.ID
			if bType == "" {
				bType = cat.EnglishName
			}
			if sinhalaName == "" {
				sinhalaName = cat.SinhalaName
			}
			if cat.Price != nil {
				establishedPrice = *cat.Price
			}
		}
	} else if bType != "" {
		cat := FindCategoryByName(bType)
		if cat != nil {
			catID = &cat.ID
			if sinhalaName == "" {
				sinhalaName = cat.SinhalaName
			}
			if cat.Price != nil {
				establishedPrice = *cat.Price
			}
		}
	}

	if req.Price != nil && *req.Price > 0 {
		establishedPrice = *req.Price
	}

	status := "active"
	if req.Status == "inactive" {
		status = "inactive"
	}

	ward := strings.TrimSpace(req.Ward)
	if ward == "" {
		ward = "Ward 01 - Balangoda Town"
	}

	businessID := fmt.Sprintf("biz-%d", time.Now().UnixNano()%1000000)

	business := &Business{
		ID:                  businessID,
		RegistrationNumber:  regNo,
		BusinessName:        req.BusinessName,
		OwnerName:           req.OwnerName,
		OwnerIDNumber:       strings.TrimSpace(req.OwnerIDNumber),
		BusinessType:        bType,
		CategorySinhalaName: sinhalaName,
		CategoryID:          catID,
		Price:               establishedPrice,
		Ward:                ward,
		Address:             req.Address,
		ContactNumber:       req.ContactNumber,
		Status:              status,
		CreatedAt:           time.Now(),
		UpdatedAt:           time.Now(),
	}

	if err := s.repo.CreateBusiness(business); err != nil {
		return nil, err
	}

	// Create initial unpaid fee assessment for the active fee year
	pID := fmt.Sprintf("PAY-%d-%03d", targetYear, time.Now().UnixNano()%1000)
	note := fmt.Sprintf("Initial assessment for newly registered business (%s).", regNo)
	_ = s.repo.CreatePayment(&PaymentRecord{
		ID:                 pID,
		BusinessID:         business.ID,
		BusinessName:       business.BusinessName,
		RegistrationNumber: business.RegistrationNumber,
		BusinessType:       business.BusinessType,
		FeeYear:            targetYear,
		Amount:             business.Price,
		Status:             "unpaid",
		Notes:              &note,
		CreatedAt:          time.Now(),
		UpdatedAt:          time.Now(),
	})

	return business, nil
}

func (s *service) UpdateBusiness(id string, req UpdateBusinessRequest) (*Business, error) {
	business, err := s.repo.GetBusinessByID(id)
	if err != nil {
		return nil, err
	}

	if req.BusinessName != nil && strings.TrimSpace(*req.BusinessName) != "" {
		business.BusinessName = strings.TrimSpace(*req.BusinessName)
	}
	if req.OwnerName != nil && strings.TrimSpace(*req.OwnerName) != "" {
		business.OwnerName = strings.TrimSpace(*req.OwnerName)
	}
	if req.OwnerIDNumber != nil {
		business.OwnerIDNumber = strings.TrimSpace(*req.OwnerIDNumber)
	}
	if req.Address != nil && strings.TrimSpace(*req.Address) != "" {
		business.Address = strings.TrimSpace(*req.Address)
	}
	if req.ContactNumber != nil && strings.TrimSpace(*req.ContactNumber) != "" {
		business.ContactNumber = strings.TrimSpace(*req.ContactNumber)
	}
	if req.Ward != nil && strings.TrimSpace(*req.Ward) != "" {
		business.Ward = strings.TrimSpace(*req.Ward)
	}
	if req.Status != nil && (*req.Status == "active" || *req.Status == "inactive") {
		business.Status = *req.Status
	}
	if req.Price != nil && *req.Price >= 0 {
		business.Price = *req.Price
	}
	if req.BusinessType != nil && strings.TrimSpace(*req.BusinessType) != "" {
		business.BusinessType = strings.TrimSpace(*req.BusinessType)
	}
	if req.CategorySinhalaName != nil {
		business.CategorySinhalaName = strings.TrimSpace(*req.CategorySinhalaName)
	}
	if req.CategoryID != nil {
		business.CategoryID = req.CategoryID
	}

	business.UpdatedAt = time.Now()
	if err := s.repo.UpdateBusiness(business); err != nil {
		return nil, err
	}

	return business, nil
}

func (s *service) ToggleBusinessStatus(id string) (*Business, error) {
	business, err := s.repo.GetBusinessByID(id)
	if err != nil {
		return nil, err
	}

	if business.Status == "active" {
		business.Status = "inactive"
	} else {
		business.Status = "active"
	}

	business.UpdatedAt = time.Now()
	if err := s.repo.UpdateBusiness(business); err != nil {
		return nil, err
	}

	return business, nil
}

func (s *service) DeleteBusiness(id string) error {
	return s.repo.DeleteBusiness(id)
}

func (s *service) ListPayments(filter PaymentFilterParams) ([]PaymentRecord, int, error) {
	return s.repo.GetPayments(filter)
}

func (s *service) GetPayment(id string) (*PaymentRecord, error) {
	return s.repo.GetPaymentByID(id)
}

func (s *service) RecordPayment(req CreatePaymentRequest) (*PaymentRecord, error) {
	if req.BusinessID == "" {
		return nil, errors.New("business ID is required")
	}
	if req.FeeYear < 2000 {
		return nil, errors.New("valid fee year is required (e.g. 2026)")
	}

	business, err := s.repo.GetBusinessByID(req.BusinessID)
	if err != nil {
		return nil, fmt.Errorf("business not found: %w", err)
	}

	amount := req.Amount
	if amount <= 0 {
		amount = business.Price
	}

	status := "unpaid"
	if req.Status == "paid" {
		status = "paid"
	}

	var paymentDate *string
	var receiptNumber *string

	if status == "paid" {
		if req.PaymentDate != nil && strings.TrimSpace(*req.PaymentDate) != "" {
			d := strings.TrimSpace(*req.PaymentDate)
			paymentDate = &d
		} else {
			today := time.Now().Format("2006-01-02")
			paymentDate = &today
		}

		if req.ReceiptNumber != nil && strings.TrimSpace(*req.ReceiptNumber) != "" {
			rec := strings.TrimSpace(*req.ReceiptNumber)
			receiptNumber = &rec
		} else {
			generatedRec, _ := s.repo.GetNextReceiptNumber(req.FeeYear)
			receiptNumber = &generatedRec
		}
	}

	// Check if payment record already exists for this business and year
	existing, err := s.repo.GetPaymentByBusinessAndYear(business.ID, req.FeeYear)
	if err == nil && existing != nil {
		// Update existing record
		existing.Amount = amount
		existing.Status = status
		existing.PaymentDate = paymentDate
		existing.ReceiptNumber = receiptNumber
		if req.Notes != nil {
			existing.Notes = req.Notes
		}
		existing.UpdatedAt = time.Now()
		if err := s.repo.UpdatePayment(existing); err != nil {
			return nil, err
		}
		return existing, nil
	}

	pID := fmt.Sprintf("PAY-%d-%03d", req.FeeYear, time.Now().UnixNano()%10000)
	record := &PaymentRecord{
		ID:                 pID,
		BusinessID:         business.ID,
		BusinessName:       business.BusinessName,
		RegistrationNumber: business.RegistrationNumber,
		BusinessType:       business.BusinessType,
		FeeYear:            req.FeeYear,
		Amount:             amount,
		Status:             status,
		PaymentDate:        paymentDate,
		ReceiptNumber:      receiptNumber,
		Notes:              req.Notes,
		CreatedAt:          time.Now(),
		UpdatedAt:          time.Now(),
	}

	if err := s.repo.CreatePayment(record); err != nil {
		return nil, err
	}

	return record, nil
}

func (s *service) UpdatePayment(id string, req UpdatePaymentRequest) (*PaymentRecord, error) {
	payment, err := s.repo.GetPaymentByID(id)
	if err != nil {
		return nil, err
	}

	if req.Amount != nil && *req.Amount > 0 {
		payment.Amount = *req.Amount
	}

	if req.Status != nil {
		if *req.Status == "paid" {
			payment.Status = "paid"
			if req.PaymentDate != nil && strings.TrimSpace(*req.PaymentDate) != "" {
				payment.PaymentDate = req.PaymentDate
			} else if payment.PaymentDate == nil {
				today := time.Now().Format("2006-01-02")
				payment.PaymentDate = &today
			}

			if req.ReceiptNumber != nil && strings.TrimSpace(*req.ReceiptNumber) != "" {
				payment.ReceiptNumber = req.ReceiptNumber
			} else if payment.ReceiptNumber == nil {
				rec, _ := s.repo.GetNextReceiptNumber(payment.FeeYear)
				payment.ReceiptNumber = &rec
			}
		} else if *req.Status == "unpaid" {
			payment.Status = "unpaid"
			payment.PaymentDate = nil
			payment.ReceiptNumber = nil
		}
	}

	if req.Notes != nil {
		payment.Notes = req.Notes
	}

	payment.UpdatedAt = time.Now()
	if err := s.repo.UpdatePayment(payment); err != nil {
		return nil, err
	}

	return payment, nil
}

func (s *service) DeletePayment(id string) error {
	return s.repo.DeletePayment(id)
}

func (s *service) GetDashboard(year int, search, status, businessType string) (*DashboardResponse, error) {
	if year <= 0 {
		year = 2026
	}

	availableYears, _ := s.repo.GetAvailableYears()

	// Get all businesses to enrich records with full details
	businesses, _, err := s.repo.GetBusinesses(BusinessFilterParams{Limit: 1000})
	if err != nil {
		return nil, err
	}
	bizMap := make(map[string]Business)
	bizRegMap := make(map[string]Business)
	for _, b := range businesses {
		bizMap[b.ID] = b
		bizRegMap[b.RegistrationNumber] = b
	}

	// Get payments for this year
	payments, _, err := s.repo.GetPayments(PaymentFilterParams{FeeYear: year, Limit: 1000})
	if err != nil {
		return nil, err
	}

	paymentBizIDs := make(map[string]bool)
	for _, p := range payments {
		paymentBizIDs[p.BusinessID] = true
	}

	// Ensure any business registered on or before this year that doesn't have a payment record
	// is represented as an unpaid obligation
	for _, b := range businesses {
		if !paymentBizIDs[b.ID] {
			regYear := b.CreatedAt.Year()
			if regYear <= year {
				payments = append(payments, PaymentRecord{
					ID:                 fmt.Sprintf("TEMP-PAY-%s-%d", b.ID, year),
					BusinessID:         b.ID,
					BusinessName:       b.BusinessName,
					RegistrationNumber: b.RegistrationNumber,
					BusinessType:       b.BusinessType,
					FeeYear:            year,
					Amount:             b.Price,
					Status:             "unpaid",
					CreatedAt:          b.CreatedAt,
					UpdatedAt:          b.UpdatedAt,
				})
			}
		}
	}

	// Compute overall stats for this year
	var totalExpected, totalCollected float64
	var paidCount, unpaidCount int
	typesSet := make(map[string]bool)

	for _, p := range payments {
		totalExpected += p.Amount
		if p.BusinessType != "" {
			typesSet[p.BusinessType] = true
		}
		if p.Status == "paid" {
			paidCount++
			totalCollected += p.Amount
		} else {
			unpaidCount++
		}
	}

	var rate float64
	if totalExpected > 0 {
		rate = math.Round((totalCollected/totalExpected)*1000) / 10
	}

	stats := DashboardStats{
		TotalBusinesses:  len(payments),
		PaidBusinesses:   paidCount,
		UnpaidBusinesses: unpaidCount,
		TotalCollected:   totalCollected,
		TotalExpected:    totalExpected,
		CollectionRate:   rate,
	}

	// Filter records for table view
	var filteredRecords []BusinessFeeRecord
	q := strings.TrimSpace(strings.ToLower(search))

	for _, p := range payments {
		b := bizMap[p.BusinessID]
		if b.ID == "" {
			b = bizRegMap[p.RegistrationNumber]
		}

		// Apply search filter
		if q != "" {
			match := strings.Contains(strings.ToLower(p.BusinessName), q) ||
				strings.Contains(strings.ToLower(p.RegistrationNumber), q) ||
				strings.Contains(strings.ToLower(b.OwnerName), q) ||
				strings.Contains(strings.ToLower(b.OwnerIDNumber), q) ||
				strings.Contains(strings.ToLower(b.Address), q) ||
				strings.Contains(strings.ToLower(b.ContactNumber), q)
			if !match {
				continue
			}
		}

		// Apply status filter
		if status != "" && status != "all" {
			if status == "paid" && p.Status != "paid" {
				continue
			}
			if status == "unpaid" && p.Status == "paid" {
				continue
			}
		}

		// Apply type filter
		if businessType != "" && businessType != "all" && p.BusinessType != businessType {
			continue
		}

		filteredRecords = append(filteredRecords, BusinessFeeRecord{
			ID:                  p.RegistrationNumber,
			BusinessName:        p.BusinessName,
			OwnerName:           b.OwnerName,
			OwnerIDNumber:       b.OwnerIDNumber,
			BusinessType:        p.BusinessType,
			CategorySinhalaName: b.CategorySinhalaName,
			CategoryID:          b.CategoryID,
			Address:             b.Address,
			ContactNumber:       b.ContactNumber,
			Ward:                b.Ward,
			FeeYear:             p.FeeYear,
			FeeAmount:           p.Amount,
			Status:              p.Status,
			PaymentDate:         p.PaymentDate,
		})
	}

	var businessTypes []string
	for t := range typesSet {
		businessTypes = append(businessTypes, t)
	}
	sort.Strings(businessTypes)

	return &DashboardResponse{
		Year:           year,
		AvailableYears: availableYears,
		Stats:          stats,
		Records:        filteredRecords,
		BusinessTypes:  businessTypes,
	}, nil
}

func (s *service) GetAnnualRecords(year int, search, status, businessType string, page, limit int) (*AnnualRecordsResponse, error) {
	if year <= 0 {
		year = 2026
	}

	availableYears, _ := s.repo.GetAvailableYears()
	businesses, _, err := s.repo.GetBusinesses(BusinessFilterParams{Limit: 1000})
	if err != nil {
		return nil, err
	}

	payments, _, err := s.repo.GetPayments(PaymentFilterParams{FeeYear: year, Limit: 1000})
	if err != nil {
		return nil, err
	}

	paymentMap := make(map[string]PaymentRecord)
	for _, p := range payments {
		paymentMap[p.BusinessID] = p
	}

	var allItems []AnnualRecordItem
	var totalExpected, totalCollected float64
	var paidCount, unpaidCount int

	for _, b := range businesses {
		regYear := b.CreatedAt.Year()
		p, hasPayment := paymentMap[b.ID]

		// Eligible if registered on or before this year, or has explicit payment record
		if regYear > year && !hasPayment {
			continue
		}

		var item AnnualRecordItem
		if hasPayment {
			item = AnnualRecordItem{
				BusinessID:          b.ID,
				RegistrationNumber:  b.RegistrationNumber,
				BusinessName:        b.BusinessName,
				OwnerName:           b.OwnerName,
				OwnerIDNumber:       b.OwnerIDNumber,
				Address:             b.Address,
				ContactNumber:       b.ContactNumber,
				BusinessType:        b.BusinessType,
				CategorySinhalaName: b.CategorySinhalaName,
				FeeYear:             year,
				Amount:              p.Amount,
				PaymentStatus:       p.Status,
				PaymentDate:         p.PaymentDate,
				BusinessStatus:      b.Status,
				ReceiptNumber:       p.ReceiptNumber,
				Notes:               p.Notes,
			}
		} else {
			item = AnnualRecordItem{
				BusinessID:          b.ID,
				RegistrationNumber:  b.RegistrationNumber,
				BusinessName:        b.BusinessName,
				OwnerName:           b.OwnerName,
				OwnerIDNumber:       b.OwnerIDNumber,
				Address:             b.Address,
				ContactNumber:       b.ContactNumber,
				BusinessType:        b.BusinessType,
				CategorySinhalaName: b.CategorySinhalaName,
				FeeYear:             year,
				Amount:              b.Price,
				PaymentStatus:       "unpaid",
				PaymentDate:         nil,
				BusinessStatus:      b.Status,
				ReceiptNumber:       nil,
				Notes:               nil,
			}
		}

		totalExpected += item.Amount
		if item.PaymentStatus == "paid" {
			paidCount++
			totalCollected += item.Amount
		} else {
			unpaidCount++
		}

		allItems = append(allItems, item)
	}

	var rate float64
	if totalExpected > 0 {
		rate = math.Round((totalCollected/totalExpected)*1000) / 10
	}

	stats := DashboardStats{
		TotalBusinesses:  len(allItems),
		PaidBusinesses:   paidCount,
		UnpaidBusinesses: unpaidCount,
		TotalCollected:   totalCollected,
		TotalExpected:    totalExpected,
		CollectionRate:   rate,
	}

	// Filter
	q := strings.TrimSpace(strings.ToLower(search))
	var filtered []AnnualRecordItem

	for _, item := range allItems {
		if q != "" {
			match := strings.Contains(strings.ToLower(item.BusinessName), q) ||
				strings.Contains(strings.ToLower(item.RegistrationNumber), q) ||
				strings.Contains(strings.ToLower(item.OwnerName), q) ||
				strings.Contains(strings.ToLower(item.Address), q)
			if !match {
				continue
			}
		}

		if status != "" && status != "all" && item.PaymentStatus != status {
			continue
		}

		if businessType != "" && businessType != "all" && item.BusinessType != businessType {
			continue
		}

		filtered = append(filtered, item)
	}

	total := len(filtered)

	if limit > 0 {
		start := (page - 1) * limit
		if start < 0 {
			start = 0
		}
		if start >= total {
			filtered = []AnnualRecordItem{}
		} else {
			end := start + limit
			if end > total {
				end = total
			}
			filtered = filtered[start:end]
		}
	}

	return &AnnualRecordsResponse{
		Year:           year,
		AvailableYears: availableYears,
		Stats:          stats,
		Records:        filtered,
		Total:          total,
	}, nil
}

func (s *service) ListCategories() []BusinessCategory {
	return GazettedBusinessCategories
}

func (s *service) GetNextRegistrationNumber(year int) (string, error) {
	if year <= 0 {
		year = time.Now().Year()
	}
	return s.repo.GetNextRegistrationNumber(year)
}

func (s *service) GetNextReceiptNumber(year int) (string, error) {
	if year <= 0 {
		year = time.Now().Year()
	}
	return s.repo.GetNextReceiptNumber(year)
}
