package envcert

import (
	"errors"
	"log"
	"strconv"
	"strings"

	"github.com/BalangodaUC/uspb_backend/pkg/utils"
	"github.com/gofiber/fiber/v2"
)

// Handler handles HTTP endpoints for Environmental Certificate Management.
type Handler struct {
	service Service
}

// NewHandler creates a new Environmental Certificate HTTP handler.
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

func mapEnvCertError(c *fiber.Ctx, err error) error {
	switch {
	case errors.Is(err, ErrValidation):
		return utils.ErrorResponse(c, fiber.StatusBadRequest, err.Error())
	case errors.Is(err, ErrForbidden):
		return utils.ErrorResponse(c, fiber.StatusForbidden, err.Error())
	case errors.Is(err, ErrNotFound):
		return utils.ErrorResponse(c, fiber.StatusNotFound, "Environmental certificate not found")
	case errors.Is(err, ErrConflict):
		return utils.ErrorResponse(c, fiber.StatusConflict, err.Error())
	default:
		log.Printf("[envcert] unexpected error: %s", sanitizeLogValue(err.Error()))
		return utils.ErrorResponse(c, fiber.StatusInternalServerError, "Environmental certificate operation failed")
	}
}

func parsePositiveID(c *fiber.Ctx, param string) (int, error) {
	v, err := strconv.Atoi(strings.TrimSpace(c.Params(param)))
	if err != nil || v <= 0 {
		return 0, ErrValidation
	}
	return v, nil
}

func parseOptionalPositiveQuery(c *fiber.Ctx, key string) int {
	v, err := strconv.Atoi(strings.TrimSpace(c.Query(key)))
	if err != nil || v <= 0 {
		return 0
	}
	return v
}

// RegisterRoutes registers all REST endpoints under /environmental-certs.
// Static paths are registered before /:id to avoid route shadowing.
func (h *Handler) RegisterRoutes(router fiber.Router, actionLimiter ...fiber.Handler) {
	group := router.Group("/environmental-certs")

	var strictLimiter fiber.Handler
	var writeLimiter fiber.Handler
	if len(actionLimiter) > 0 && actionLimiter[0] != nil {
		strictLimiter = actionLimiter[0]
	}
	if len(actionLimiter) > 1 && actionLimiter[1] != nil {
		writeLimiter = actionLimiter[1]
	}

	group.Get("/", h.List)
	group.Get("/stats", h.GetStats)
	group.Get("/approved", h.ListApproved)
	group.Get("/expiring-soon", h.ListExpiringSoon)

	if strictLimiter != nil {
		group.Post("/check-expiry", strictLimiter, h.CheckExpiry)
	} else {
		group.Post("/check-expiry", h.CheckExpiry)
	}

	if writeLimiter != nil {
		group.Post("/", writeLimiter, h.Create)
	} else {
		group.Post("/", h.Create)
	}
	group.Get("/:id/renewals", h.ListRenewals)
	if strictLimiter != nil {
		group.Post("/:id/renew", strictLimiter, h.Renew)
	} else {
		group.Post("/:id/renew", h.Renew)
	}
	if writeLimiter != nil {
		group.Patch("/:id/status", writeLimiter, h.UpdateStatus)
		group.Put("/:id", writeLimiter, h.UpdateDetails)
	} else {
		group.Patch("/:id/status", h.UpdateStatus)
		group.Put("/:id", h.UpdateDetails)
	}
	group.Get("/:id", h.GetByID)
	group.Delete("/:id", h.DisableDelete)
}

func (h *Handler) List(c *fiber.Ctx) error {
	var statuses []string
	if raw := strings.TrimSpace(c.Query("status")); raw != "" {
		for _, part := range strings.Split(raw, ",") {
			if t := strings.TrimSpace(part); t != "" {
				statuses = append(statuses, t)
			}
		}
	}
	filter := CertListFilter{
		Statuses: statuses,
		Search:   c.Query("search"),
		Page:     parseOptionalPositiveQuery(c, "page"),
		Limit:    parseOptionalPositiveQuery(c, "limit"),
	}
	res, err := h.service.ListCerts(c.UserContext(), actorFromCtx(c), filter)
	if err != nil {
		return mapEnvCertError(c, err)
	}
	return utils.SuccessResponse(c, fiber.StatusOK, "Environmental certificates retrieved", res)
}

func (h *Handler) GetStats(c *fiber.Ctx) error {
	stats, err := h.service.GetStats(c.UserContext(), actorFromCtx(c))
	if err != nil {
		return mapEnvCertError(c, err)
	}
	return utils.SuccessResponse(c, fiber.StatusOK, "Environmental certificate statistics retrieved", stats)
}

func (h *Handler) ListApproved(c *fiber.Ctx) error {
	page := parseOptionalPositiveQuery(c, "page")
	limit := parseOptionalPositiveQuery(c, "limit")
	res, err := h.service.ListApproved(c.UserContext(), actorFromCtx(c), page, limit)
	if err != nil {
		return mapEnvCertError(c, err)
	}
	return utils.SuccessResponse(c, fiber.StatusOK, "Approved environmental certificates retrieved", res)
}

func (h *Handler) ListExpiringSoon(c *fiber.Ctx) error {
	days := DefaultExpiryWarnDays
	if rawDays := strings.TrimSpace(c.Query("days")); rawDays != "" {
		parsed, err := strconv.Atoi(rawDays)
		if err != nil || parsed <= 0 || parsed > MaxExpiryWarnDays {
			return utils.ErrorResponse(c, fiber.StatusBadRequest, "days parameter must be an integer between 1 and 365")
		}
		days = parsed
	}
	page := parseOptionalPositiveQuery(c, "page")
	limit := parseOptionalPositiveQuery(c, "limit")
	res, err := h.service.ListExpiringSoon(c.UserContext(), actorFromCtx(c), days, page, limit)
	if err != nil {
		return mapEnvCertError(c, err)
	}
	return utils.SuccessResponse(c, fiber.StatusOK, "Expiring and expired certificates retrieved", res)
}

func (h *Handler) GetByID(c *fiber.Ctx) error {
	id, err := parsePositiveID(c, "id")
	if err != nil {
		return utils.ErrorResponse(c, fiber.StatusBadRequest, "Certificate ID must be a positive integer")
	}
	cert, err := h.service.GetCert(c.UserContext(), actorFromCtx(c), id)
	if err != nil {
		return mapEnvCertError(c, err)
	}
	return utils.SuccessResponse(c, fiber.StatusOK, "Certificate retrieved", cert)
}

func (h *Handler) ListRenewals(c *fiber.Ctx) error {
	id, err := parsePositiveID(c, "id")
	if err != nil {
		return utils.ErrorResponse(c, fiber.StatusBadRequest, "Certificate ID must be a positive integer")
	}
	page := parseOptionalPositiveQuery(c, "page")
	limit := parseOptionalPositiveQuery(c, "limit")
	res, err := h.service.ListRenewals(c.UserContext(), actorFromCtx(c), id, page, limit)
	if err != nil {
		return mapEnvCertError(c, err)
	}
	return utils.SuccessResponse(c, fiber.StatusOK, "Renewal history retrieved", res)
}

func (h *Handler) Create(c *fiber.Ctx) error {
	var input CreateCertInput
	if err := c.BodyParser(&input); err != nil {
		return utils.ErrorResponse(c, fiber.StatusBadRequest, "Invalid request payload")
	}
	input.IdempotencyKey = c.Get("Idempotency-Key")
	cert, replayed, err := h.service.CreateCert(c.UserContext(), actorFromCtx(c), input)
	if err != nil {
		return mapEnvCertError(c, err)
	}
	if replayed {
		return utils.SuccessResponse(c, fiber.StatusOK, "Existing environmental certificate application returned", cert)
	}
	return utils.SuccessResponse(c, fiber.StatusCreated, "Environmental certificate application submitted", cert)
}

func (h *Handler) UpdateDetails(c *fiber.Ctx) error {
	id, err := parsePositiveID(c, "id")
	if err != nil {
		return utils.ErrorResponse(c, fiber.StatusBadRequest, "Certificate ID must be a positive integer")
	}
	var input UpdateCertInput
	if err := c.BodyParser(&input); err != nil {
		return utils.ErrorResponse(c, fiber.StatusBadRequest, "Invalid request payload")
	}
	cert, err := h.service.UpdateCertDetails(c.UserContext(), actorFromCtx(c), id, input)
	if err != nil {
		return mapEnvCertError(c, err)
	}
	return utils.SuccessResponse(c, fiber.StatusOK, "Certificate details updated", cert)
}

func (h *Handler) UpdateStatus(c *fiber.Ctx) error {
	id, err := parsePositiveID(c, "id")
	if err != nil {
		return utils.ErrorResponse(c, fiber.StatusBadRequest, "Certificate ID must be a positive integer")
	}
	var input UpdateStatusInput
	if err := c.BodyParser(&input); err != nil {
		return utils.ErrorResponse(c, fiber.StatusBadRequest, "Invalid request payload")
	}
	cert, err := h.service.UpdateCertStatus(c.UserContext(), actorFromCtx(c), id, input)
	if err != nil {
		return mapEnvCertError(c, err)
	}
	return utils.SuccessResponse(c, fiber.StatusOK, "Certificate status updated", cert)
}

func (h *Handler) Renew(c *fiber.Ctx) error {
	id, err := parsePositiveID(c, "id")
	if err != nil {
		return utils.ErrorResponse(c, fiber.StatusBadRequest, "Certificate ID must be a positive integer")
	}
	var input RenewCertInput
	if len(c.Body()) > 0 {
		if err := c.BodyParser(&input); err != nil {
			return utils.ErrorResponse(c, fiber.StatusBadRequest, "Invalid request payload")
		}
	}
	input.IdempotencyKey = c.Get("Idempotency-Key")
	cert, replayed, err := h.service.RenewCert(c.UserContext(), actorFromCtx(c), id, input)
	if err != nil {
		return mapEnvCertError(c, err)
	}
	if replayed {
		return utils.SuccessResponse(c, fiber.StatusOK, "Existing certificate renewal returned", cert)
	}
	return utils.SuccessResponse(c, fiber.StatusOK, "Certificate renewed successfully", cert)
}

func (h *Handler) CheckExpiry(c *fiber.Ctx) error {
	res, err := h.service.CheckAndExpireCerts(c.UserContext(), actorFromCtx(c))
	if err != nil {
		return mapEnvCertError(c, err)
	}
	return utils.SuccessResponse(c, fiber.StatusOK, "Certificate expiry check completed", res)
}

func (h *Handler) DisableDelete(c *fiber.Ctx) error {
	return utils.ErrorResponse(c, fiber.StatusMethodNotAllowed, "Environmental certificate records cannot be deleted; use Reject or allow certificates to expire for audit integrity")
}
