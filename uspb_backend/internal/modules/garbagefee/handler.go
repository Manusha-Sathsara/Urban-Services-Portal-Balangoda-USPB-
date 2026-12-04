package garbagefee

import (
	"strconv"
	"time"

	"github.com/BalangodaUC/uspb_backend/pkg/utils"
	"github.com/gofiber/fiber/v2"
)

// Handler handles HTTP requests for the Garbage Fee Management module
type Handler struct {
	service Service
}

// NewHandler creates a new garbage fee HTTP handler
func NewHandler(service Service) *Handler {
	return &Handler{service: service}
}

// RegisterRoutes registers all RESTful endpoints for Garbage Fee Management
func (h *Handler) RegisterRoutes(router fiber.Router) {
	group := router.Group("/garbage-fees")

	// Overview & Analytics
	group.Get("/dashboard", h.GetDashboard)
	group.Get("/annual", h.GetAnnualRecords)
	group.Get("/categories", h.ListCategories)
	group.Get("/next-reg-no", h.GetNextRegistrationNumber)
	group.Get("/next-receipt-no", h.GetNextReceiptNumber)

	// Business Management
	group.Get("/businesses", h.ListBusinesses)
	group.Get("/businesses/:id", h.GetBusinessByID)
	group.Post("/businesses", h.CreateBusiness)
	group.Put("/businesses/:id", h.UpdateBusiness)
	group.Patch("/businesses/:id/status", h.ToggleBusinessStatus)
	group.Delete("/businesses/:id", h.DeleteBusiness)

	// Payment Management
	group.Get("/payments", h.ListPayments)
	group.Get("/payments/:id", h.GetPaymentByID)
	group.Post("/payments", h.CreatePayment)
	group.Put("/payments/:id", h.UpdatePayment)
	group.Delete("/payments/:id", h.DeletePayment)

	// Compatibility alias for original stub root GET
	group.Get("/", h.GetDashboard)
}

// GetDashboard returns aggregated KPIs and records for a given fee year
func (h *Handler) GetDashboard(c *fiber.Ctx) error {
	yearStr := c.Query("year")
	year := 2026
	if y, err := strconv.Atoi(yearStr); err == nil && y > 2000 {
		year = y
	}

	search := c.Query("search")
	status := c.Query("status")
	businessType := c.Query("type")

	resp, err := h.service.GetDashboard(year, search, status, businessType)
	if err != nil {
		return utils.ErrorResponse(c, fiber.StatusInternalServerError, err.Error())
	}

	return utils.SuccessResponse(c, fiber.StatusOK, "Garbage fee dashboard data retrieved", resp)
}

// GetAnnualRecords returns records for annual assessment and PDF reporting
func (h *Handler) GetAnnualRecords(c *fiber.Ctx) error {
	yearStr := c.Query("year")
	year := 2026
	if y, err := strconv.Atoi(yearStr); err == nil && y > 2000 {
		year = y
	}

	search := c.Query("search")
	status := c.Query("status")
	businessType := c.Query("type")
	page, _ := strconv.Atoi(c.Query("page", "1"))
	limit, _ := strconv.Atoi(c.Query("limit", "1000"))

	resp, err := h.service.GetAnnualRecords(year, search, status, businessType, page, limit)
	if err != nil {
		return utils.ErrorResponse(c, fiber.StatusInternalServerError, err.Error())
	}

	return utils.SuccessResponse(c, fiber.StatusOK, "Annual payment records retrieved", resp)
}

// ListCategories returns the 35 Balangoda UC gazetted business categories
func (h *Handler) ListCategories(c *fiber.Ctx) error {
	categories := h.service.ListCategories()
	return utils.SuccessResponse(c, fiber.StatusOK, "Gazetted business categories retrieved", categories)
}

// GetNextRegistrationNumber returns the next sequential business registration number
func (h *Handler) GetNextRegistrationNumber(c *fiber.Ctx) error {
	yearStr := c.Query("year")
	year := time.Now().Year()
	if y, err := strconv.Atoi(yearStr); err == nil && y > 2000 {
		year = y
	}

	regNo, err := h.service.GetNextRegistrationNumber(year)
	if err != nil {
		return utils.ErrorResponse(c, fiber.StatusInternalServerError, err.Error())
	}

	return utils.SuccessResponse(c, fiber.StatusOK, "Next registration number generated", fiber.Map{
		"registrationNumber": regNo,
		"year":               year,
	})
}

// GetNextReceiptNumber returns the next sequential receipt number
func (h *Handler) GetNextReceiptNumber(c *fiber.Ctx) error {
	yearStr := c.Query("year")
	year := time.Now().Year()
	if y, err := strconv.Atoi(yearStr); err == nil && y > 2000 {
		year = y
	}

	receiptNo, err := h.service.GetNextReceiptNumber(year)
	if err != nil {
		return utils.ErrorResponse(c, fiber.StatusInternalServerError, err.Error())
	}

	return utils.SuccessResponse(c, fiber.StatusOK, "Next receipt number generated", fiber.Map{
		"receiptNumber": receiptNo,
		"year":          year,
	})
}

// ListBusinesses lists registered businesses with filtering and search
func (h *Handler) ListBusinesses(c *fiber.Ctx) error {
	page, _ := strconv.Atoi(c.Query("page", "1"))
	limit, _ := strconv.Atoi(c.Query("limit", "100"))

	filter := BusinessFilterParams{
		Search: c.Query("search"),
		Status: c.Query("status"),
		Type:   c.Query("type"),
		Page:   page,
		Limit:  limit,
	}

	businesses, total, err := h.service.ListBusinesses(filter)
	if err != nil {
		return utils.ErrorResponse(c, fiber.StatusInternalServerError, err.Error())
	}

	return utils.SuccessResponse(c, fiber.StatusOK, "Registered businesses retrieved", fiber.Map{
		"businesses": businesses,
		"total":      total,
		"page":       page,
		"limit":      limit,
	})
}

// GetBusinessByID returns a single business profile by ID or registration number
func (h *Handler) GetBusinessByID(c *fiber.Ctx) error {
	id := c.Params("id")
	business, err := h.service.GetBusiness(id)
	if err != nil {
		return utils.ErrorResponse(c, fiber.StatusNotFound, "Business not found")
	}

	return utils.SuccessResponse(c, fiber.StatusOK, "Business retrieved successfully", business)
}

// CreateBusiness registers a new municipal business
func (h *Handler) CreateBusiness(c *fiber.Ctx) error {
	var req CreateBusinessRequest
	if err := c.BodyParser(&req); err != nil {
		return utils.ErrorResponse(c, fiber.StatusBadRequest, "Invalid request payload")
	}

	business, err := h.service.RegisterBusiness(req)
	if err != nil {
		return utils.ErrorResponse(c, fiber.StatusBadRequest, err.Error())
	}

	return utils.SuccessResponse(c, fiber.StatusCreated, "Business registered successfully", business)
}

// UpdateBusiness updates an existing business
func (h *Handler) UpdateBusiness(c *fiber.Ctx) error {
	id := c.Params("id")
	var req UpdateBusinessRequest
	if err := c.BodyParser(&req); err != nil {
		return utils.ErrorResponse(c, fiber.StatusBadRequest, "Invalid request payload")
	}

	business, err := h.service.UpdateBusiness(id, req)
	if err != nil {
		return utils.ErrorResponse(c, fiber.StatusBadRequest, err.Error())
	}

	return utils.SuccessResponse(c, fiber.StatusOK, "Business updated successfully", business)
}

// ToggleBusinessStatus toggles between active and inactive
func (h *Handler) ToggleBusinessStatus(c *fiber.Ctx) error {
	id := c.Params("id")
	business, err := h.service.ToggleBusinessStatus(id)
	if err != nil {
		return utils.ErrorResponse(c, fiber.StatusNotFound, err.Error())
	}

	return utils.SuccessResponse(c, fiber.StatusOK, "Business status toggled successfully", business)
}

// DeleteBusiness removes a business
func (h *Handler) DeleteBusiness(c *fiber.Ctx) error {
	id := c.Params("id")
	if err := h.service.DeleteBusiness(id); err != nil {
		return utils.ErrorResponse(c, fiber.StatusNotFound, err.Error())
	}

	return utils.SuccessResponse(c, fiber.StatusOK, "Business deleted successfully", nil)
}

// ListPayments returns fee payment records with year, status, and search filters
func (h *Handler) ListPayments(c *fiber.Ctx) error {
	year, _ := strconv.Atoi(c.Query("year", "0"))
	page, _ := strconv.Atoi(c.Query("page", "1"))
	limit, _ := strconv.Atoi(c.Query("limit", "100"))

	filter := PaymentFilterParams{
		Search:     c.Query("search"),
		FeeYear:    year,
		Status:     c.Query("status"),
		Type:       c.Query("type"),
		BusinessID: c.Query("businessId"),
		Page:       page,
		Limit:      limit,
	}

	payments, total, err := h.service.ListPayments(filter)
	if err != nil {
		return utils.ErrorResponse(c, fiber.StatusInternalServerError, err.Error())
	}

	return utils.SuccessResponse(c, fiber.StatusOK, "Payment records retrieved", fiber.Map{
		"payments": payments,
		"total":    total,
		"page":     page,
		"limit":    limit,
	})
}

// GetPaymentByID returns a specific payment record
func (h *Handler) GetPaymentByID(c *fiber.Ctx) error {
	id := c.Params("id")
	payment, err := h.service.GetPayment(id)
	if err != nil {
		return utils.ErrorResponse(c, fiber.StatusNotFound, "Payment record not found")
	}

	return utils.SuccessResponse(c, fiber.StatusOK, "Payment record retrieved", payment)
}

// CreatePayment records a new fee payment
func (h *Handler) CreatePayment(c *fiber.Ctx) error {
	var req CreatePaymentRequest
	if err := c.BodyParser(&req); err != nil {
		return utils.ErrorResponse(c, fiber.StatusBadRequest, "Invalid request payload")
	}

	payment, err := h.service.RecordPayment(req)
	if err != nil {
		return utils.ErrorResponse(c, fiber.StatusBadRequest, err.Error())
	}

	return utils.SuccessResponse(c, fiber.StatusCreated, "Payment recorded successfully", payment)
}

// UpdatePayment modifies an existing payment
func (h *Handler) UpdatePayment(c *fiber.Ctx) error {
	id := c.Params("id")
	var req UpdatePaymentRequest
	if err := c.BodyParser(&req); err != nil {
		return utils.ErrorResponse(c, fiber.StatusBadRequest, "Invalid request payload")
	}

	payment, err := h.service.UpdatePayment(id, req)
	if err != nil {
		return utils.ErrorResponse(c, fiber.StatusBadRequest, err.Error())
	}

	return utils.SuccessResponse(c, fiber.StatusOK, "Payment record updated successfully", payment)
}

// DeletePayment removes a payment record
func (h *Handler) DeletePayment(c *fiber.Ctx) error {
	id := c.Params("id")
	if err := h.service.DeletePayment(id); err != nil {
		return utils.ErrorResponse(c, fiber.StatusNotFound, err.Error())
	}

	return utils.SuccessResponse(c, fiber.StatusOK, "Payment record deleted successfully", nil)
}
