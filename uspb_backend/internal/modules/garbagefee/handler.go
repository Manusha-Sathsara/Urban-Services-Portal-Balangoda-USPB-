package garbagefee

import (
	"errors"
	"log"
	"strconv"
	"strings"

	"github.com/BalangodaUC/uspb_backend/pkg/utils"
	"github.com/gofiber/fiber/v2"
)

// Handler handles HTTP requests for the Garbage Fee Management module.
type Handler struct {
	service Service
}

// NewHandler creates a new garbage fee HTTP handler.
func NewHandler(service Service) *Handler {
	return &Handler{service: service}
}

func actorFromCtx(c *fiber.Ctx) ActorContext {
	uid, _ := c.Locals("user_id").(int)
	role, _ := c.Locals("role").(string)
	schoolID, _ := c.Locals("school_id").(*int)
	return ActorContext{
		UserID:   uid,
		Role:     role,
		SchoolID: schoolID,
		IP:       c.IP(),
	}
}

func mapGarbageFeeError(c *fiber.Ctx, err error) error {
	switch {
	case errors.Is(err, ErrValidation):
		return utils.ErrorResponse(c, fiber.StatusBadRequest, err.Error())
	case errors.Is(err, ErrForbidden):
		return utils.ErrorResponse(c, fiber.StatusForbidden, err.Error())
	case errors.Is(err, ErrNotFound):
		return utils.ErrorResponse(c, fiber.StatusNotFound, "Requested garbage fee record was not found")
	case errors.Is(err, ErrConflict), errors.Is(err, ErrAlreadyReversed):
		return utils.ErrorResponse(c, fiber.StatusConflict, err.Error())
	default:
		log.Printf("[garbagefee] unexpected error: %v", err)
		return utils.ErrorResponse(c, fiber.StatusInternalServerError, "Garbage fee operation failed")
	}
}

// RegisterRoutes registers all RESTful endpoints for Garbage Fee Management.
// adminMW protects destructive/reversal operations restricted to System Administrators.
func (h *Handler) RegisterRoutes(router fiber.Router, adminMW ...fiber.Handler) {
	group := router.Group("/garbage-fees")

	// Overview & Analytics
	group.Get("/dashboard", h.GetDashboard)
	group.Get("/annual", h.GetAnnualRecords)
	group.Get("/categories", h.ListCategories)
	group.Get("/next-reg-no", h.GetNextRegistrationNumber)
	group.Get("/next-receipt-no", h.GetNextReceiptNumber)

	// Business Management (no hard deletes — use status toggle)
	group.Get("/businesses", h.ListBusinesses)
	group.Get("/businesses/:id", h.GetBusinessByID)
	group.Post("/businesses", h.CreateBusiness)
	group.Put("/businesses/:id", h.UpdateBusiness)
	group.Patch("/businesses/:id/status", h.ToggleBusinessStatus)
	group.Delete("/businesses/:id", h.DisableBusinessDelete)

	// Payment Management (append-only reversals restricted to ADMIN)
	group.Get("/payments", h.ListPayments)
	group.Get("/payments/:id", h.GetPaymentByID)
	group.Post("/payments", h.CreatePayment)
	group.Put("/payments/:id", h.UpdatePayment)
	if len(adminMW) > 0 && adminMW[0] != nil {
		group.Post("/payments/:id/reverse", adminMW[0], h.ReversePayment)
	} else {
		group.Post("/payments/:id/reverse", h.ReversePayment)
	}
	group.Delete("/payments/:id", h.DisablePaymentDelete)

	// Compatibility alias for original stub root GET
	group.Get("/", h.GetDashboard)
}

func parsePositiveQueryInt(c *fiber.Ctx, key string) int {
	v, err := strconv.Atoi(strings.TrimSpace(c.Query(key)))
	if err != nil || v <= 0 {
		return 0
	}
	return v
}

// GetDashboard returns aggregated KPIs and paginated records for a given fee year.
func (h *Handler) GetDashboard(c *fiber.Ctx) error {
	year := parsePositiveQueryInt(c, "year")
	if year == 0 {
		year = colomboYear()
	}
	page, limit := normalizePagination(parsePositiveQueryInt(c, "page"), parsePositiveQueryInt(c, "limit"), MaxPageLimit)

	resp, err := h.service.GetDashboard(c.UserContext(), actorFromCtx(c), DashboardFilterParams{
		Year:   year,
		Search: c.Query("search"),
		Status: c.Query("status"),
		Type:   c.Query("type"),
		Page:   page,
		Limit:  limit,
	})
	if err != nil {
		return mapGarbageFeeError(c, err)
	}
	return utils.SuccessResponse(c, fiber.StatusOK, "Garbage fee dashboard data retrieved", resp)
}

// GetAnnualRecords returns records for annual assessment and printable reporting.
func (h *Handler) GetAnnualRecords(c *fiber.Ctx) error {
	year := parsePositiveQueryInt(c, "year")
	if year == 0 {
		year = colomboYear()
	}
	limitParam := parsePositiveQueryInt(c, "limit")
	if limitParam == 0 {
		limitParam = MaxPageLimit
	}
	page, limit := normalizePagination(parsePositiveQueryInt(c, "page"), limitParam, MaxExportRowLimit)

	resp, err := h.service.GetAnnualRecords(c.UserContext(), actorFromCtx(c), DashboardFilterParams{
		Year:   year,
		Search: c.Query("search"),
		Status: c.Query("status"),
		Type:   c.Query("type"),
		Page:   page,
		Limit:  limit,
	})
	if err != nil {
		return mapGarbageFeeError(c, err)
	}
	return utils.SuccessResponse(c, fiber.StatusOK, "Annual payment records retrieved", resp)
}

// ListCategories returns the 35 Balangoda UC gazetted business categories.
func (h *Handler) ListCategories(c *fiber.Ctx) error {
	categories, err := h.service.ListCategories(c.UserContext(), actorFromCtx(c))
	if err != nil {
		return mapGarbageFeeError(c, err)
	}
	return utils.SuccessResponse(c, fiber.StatusOK, "Gazetted business categories retrieved", categories)
}

// GetNextRegistrationNumber previews the next sequential business registration number.
func (h *Handler) GetNextRegistrationNumber(c *fiber.Ctx) error {
	year := parsePositiveQueryInt(c, "year")
	if year == 0 {
		year = colomboYear()
	}
	regNo, err := h.service.GetNextRegistrationNumber(c.UserContext(), actorFromCtx(c), year)
	if err != nil {
		return mapGarbageFeeError(c, err)
	}
	return utils.SuccessResponse(c, fiber.StatusOK, "Next registration number generated", fiber.Map{
		"registrationNumber": regNo,
		"year":               year,
	})
}

// GetNextReceiptNumber previews the next sequential receipt number.
func (h *Handler) GetNextReceiptNumber(c *fiber.Ctx) error {
	year := parsePositiveQueryInt(c, "year")
	if year == 0 {
		year = colomboYear()
	}
	receiptNo, err := h.service.GetNextReceiptNumber(c.UserContext(), actorFromCtx(c), year)
	if err != nil {
		return mapGarbageFeeError(c, err)
	}
	return utils.SuccessResponse(c, fiber.StatusOK, "Next receipt number generated", fiber.Map{
		"receiptNumber": receiptNo,
		"year":          year,
	})
}

// ListBusinesses lists registered businesses with filtering and bounded pagination.
func (h *Handler) ListBusinesses(c *fiber.Ctx) error {
	page, limit := normalizePagination(parsePositiveQueryInt(c, "page"), parsePositiveQueryInt(c, "limit"), MaxPageLimit)
	filter := BusinessFilterParams{
		Search: c.Query("search"),
		Status: c.Query("status"),
		Type:   c.Query("type"),
		Page:   page,
		Limit:  limit,
	}
	businesses, total, err := h.service.ListBusinesses(c.UserContext(), actorFromCtx(c), filter)
	if err != nil {
		return mapGarbageFeeError(c, err)
	}
	return utils.SuccessResponse(c, fiber.StatusOK, "Registered businesses retrieved", fiber.Map{
		"businesses": businesses,
		"total":      total,
		"page":       page,
		"limit":      limit,
	})
}

// GetBusinessByID returns a single business profile by ID or registration number.
func (h *Handler) GetBusinessByID(c *fiber.Ctx) error {
	business, err := h.service.GetBusiness(c.UserContext(), actorFromCtx(c), c.Params("id"))
	if err != nil {
		return mapGarbageFeeError(c, err)
	}
	return utils.SuccessResponse(c, fiber.StatusOK, "Business retrieved successfully", business)
}

// CreateBusiness registers a new municipal business.
func (h *Handler) CreateBusiness(c *fiber.Ctx) error {
	var req CreateBusinessRequest
	if err := c.BodyParser(&req); err != nil {
		return utils.ErrorResponse(c, fiber.StatusBadRequest, "Invalid request payload")
	}
	business, err := h.service.RegisterBusiness(c.UserContext(), actorFromCtx(c), req)
	if err != nil {
		return mapGarbageFeeError(c, err)
	}
	return utils.SuccessResponse(c, fiber.StatusCreated, "Business registered successfully", business)
}

// UpdateBusiness updates an existing business.
func (h *Handler) UpdateBusiness(c *fiber.Ctx) error {
	var req UpdateBusinessRequest
	if err := c.BodyParser(&req); err != nil {
		return utils.ErrorResponse(c, fiber.StatusBadRequest, "Invalid request payload")
	}
	business, err := h.service.UpdateBusiness(c.UserContext(), actorFromCtx(c), c.Params("id"), req)
	if err != nil {
		return mapGarbageFeeError(c, err)
	}
	return utils.SuccessResponse(c, fiber.StatusOK, "Business updated successfully", business)
}

// ToggleBusinessStatus toggles between active and inactive.
func (h *Handler) ToggleBusinessStatus(c *fiber.Ctx) error {
	business, err := h.service.ToggleBusinessStatus(c.UserContext(), actorFromCtx(c), c.Params("id"))
	if err != nil {
		return mapGarbageFeeError(c, err)
	}
	return utils.SuccessResponse(c, fiber.StatusOK, "Business status toggled successfully", business)
}

// DisableBusinessDelete blocks permanent business deletion to protect multi-year receipts.
func (h *Handler) DisableBusinessDelete(c *fiber.Ctx) error {
	return utils.ErrorResponse(c, fiber.StatusMethodNotAllowed, "Permanent business deletion is disabled to preserve financial history. Deactivate the business instead.")
}

// ListPayments returns fee payment records with year, status, and bounded pagination.
func (h *Handler) ListPayments(c *fiber.Ctx) error {
	page, limit := normalizePagination(parsePositiveQueryInt(c, "page"), parsePositiveQueryInt(c, "limit"), MaxPageLimit)
	includeReversed := strings.EqualFold(c.Query("includeReversed"), "true")
	filter := PaymentFilterParams{
		Search:          c.Query("search"),
		FeeYear:         parsePositiveQueryInt(c, "year"),
		Status:          c.Query("status"),
		Type:            c.Query("type"),
		BusinessID:      c.Query("businessId"),
		IncludeReversed: includeReversed,
		Page:            page,
		Limit:           limit,
	}
	payments, total, err := h.service.ListPayments(c.UserContext(), actorFromCtx(c), filter)
	if err != nil {
		return mapGarbageFeeError(c, err)
	}
	return utils.SuccessResponse(c, fiber.StatusOK, "Payment records retrieved", fiber.Map{
		"payments": payments,
		"total":    total,
		"page":     page,
		"limit":    limit,
	})
}

// GetPaymentByID returns a specific payment record.
func (h *Handler) GetPaymentByID(c *fiber.Ctx) error {
	payment, err := h.service.GetPayment(c.UserContext(), actorFromCtx(c), c.Params("id"))
	if err != nil {
		return mapGarbageFeeError(c, err)
	}
	return utils.SuccessResponse(c, fiber.StatusOK, "Payment record retrieved", payment)
}

// CreatePayment records a new fee payment (with idempotency and duplicate-year conflict protection).
func (h *Handler) CreatePayment(c *fiber.Ctx) error {
	var req CreatePaymentRequest
	if err := c.BodyParser(&req); err != nil {
		return utils.ErrorResponse(c, fiber.StatusBadRequest, "Invalid request payload")
	}
	if req.IdempotencyKey == "" {
		req.IdempotencyKey = strings.TrimSpace(c.Get("Idempotency-Key"))
	}
	payment, err := h.service.RecordPayment(c.UserContext(), actorFromCtx(c), req)
	if err != nil {
		return mapGarbageFeeError(c, err)
	}
	return utils.SuccessResponse(c, fiber.StatusCreated, "Payment recorded successfully", payment)
}

// UpdatePayment updates an unpaid payment or adds notes to a settled receipt.
func (h *Handler) UpdatePayment(c *fiber.Ctx) error {
	var req UpdatePaymentRequest
	if err := c.BodyParser(&req); err != nil {
		return utils.ErrorResponse(c, fiber.StatusBadRequest, "Invalid request payload")
	}
	payment, err := h.service.UpdatePayment(c.UserContext(), actorFromCtx(c), c.Params("id"), req)
	if err != nil {
		return mapGarbageFeeError(c, err)
	}
	return utils.SuccessResponse(c, fiber.StatusOK, "Payment record updated successfully", payment)
}

// ReversePayment performs an append-only reversal (ADMIN only, reason required).
func (h *Handler) ReversePayment(c *fiber.Ctx) error {
	var req ReversePaymentRequest
	if err := c.BodyParser(&req); err != nil {
		return utils.ErrorResponse(c, fiber.StatusBadRequest, "Invalid request payload")
	}
	payment, err := h.service.ReversePayment(c.UserContext(), actorFromCtx(c), c.Params("id"), req.Reason)
	if err != nil {
		return mapGarbageFeeError(c, err)
	}
	return utils.SuccessResponse(c, fiber.StatusOK, "Payment reversed successfully", payment)
}

// DisablePaymentDelete blocks permanent deletion of fee payment records.
func (h *Handler) DisablePaymentDelete(c *fiber.Ctx) error {
	return utils.ErrorResponse(c, fiber.StatusMethodNotAllowed, "Permanent payment deletion is disabled. Ask a System Administrator to reverse the payment with a reason.")
}
