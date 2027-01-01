package backups

import (
	"errors"
	"log"
	"math"
	"mime"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"

	"github.com/BalangodaUC/uspb_backend/pkg/utils"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

const maintenanceMessage = "System is briefly restoring a backup. Please try again in a minute."

var restorePathRegex = regexp.MustCompile(`^/api/v1/admin/backups/[^/]+/restore$`)

// StorageSummary summarizes local and off-site backup footprint and volume usage.
type StorageSummary struct {
	TotalCount          int     `json:"total_count"`
	LocalVerifiedCount  int     `json:"local_verified_count"`
	LocalTotalBytes     int64   `json:"local_total_bytes"`
	OffsiteSyncedCount  int     `json:"offsite_synced_count"`
	OffsitePendingCount int     `json:"offsite_pending_count"`
	OffsiteFailedCount  int     `json:"offsite_failed_count"`
	DiskTotalBytes      uint64  `json:"disk_total_bytes"`
	DiskUsedBytes       uint64  `json:"disk_used_bytes"`
	DiskFreeBytes       uint64  `json:"disk_free_bytes"`
	DiskUsedPercent     float64 `json:"disk_used_percent"`
}

// BackupSettingsStatus exposes non-secret operational flags alongside backup_settings.
type BackupSettingsStatus struct {
	EncryptionConfigured   bool   `json:"encryption_configured"`
	KeyFingerprint         string `json:"key_fingerprint,omitempty"`
	OffsiteConfigured      bool   `json:"offsite_configured"`
	OffsiteEndpointHost    string `json:"offsite_endpoint_host,omitempty"`
	OffsiteBucket          string `json:"offsite_bucket,omitempty"`
	OffsitePrefix          string `json:"offsite_prefix,omitempty"`
	AlertEmailConfigured   bool   `json:"alert_email_configured"`
	AlertWebhookConfigured bool   `json:"alert_webhook_configured"`
	PGDumpAvailable        bool   `json:"pg_dump_available"`
	PGRestoreAvailable     bool   `json:"pg_restore_available"`
	MaxUploadMB            int    `json:"max_upload_mb"`
	MaintenanceActive      bool   `json:"maintenance_active"`
}

// Handler serves Admin HTTP endpoints for backup management and system health.
type Handler struct {
	service *Service
}

// NewHandler creates a backup HTTP Handler backed by service.
func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

// MaintenanceMiddleware returns 503 Service Unavailable for normal API traffic
// while a restore operation is actively running.
func MaintenanceMiddleware(svc *Service) fiber.Handler {
	return func(c *fiber.Ctx) error {
		if svc == nil || !svc.IsMaintenanceActive() {
			return c.Next()
		}
		p := c.Path()
		if p == "/api/v1/health" || p == "/api/v1/ready" || restorePathRegex.MatchString(p) {
			return c.Next()
		}
		return utils.ErrorResponse(c, fiber.StatusServiceUnavailable, maintenanceMessage)
	}
}

// RegisterRoutes mounts all backup and system health routes under /api/v1/admin.
func (h *Handler) RegisterRoutes(
	api fiber.Router,
	jwtMW fiber.Handler,
	csrfMW fiber.Handler,
	adminMW fiber.Handler,
	rateLimiter fiber.Handler,
) {
	withLimit := func(handler fiber.Handler) []fiber.Handler {
		if rateLimiter != nil {
			return []fiber.Handler{rateLimiter, handler}
		}
		return []fiber.Handler{handler}
	}

	backupsGroup := api.Group("/admin/backups", jwtMW, csrfMW, adminMW)
	backupsGroup.Get("/", h.ListBackups)
	backupsGroup.Post("/", withLimit(h.CreateBackup)...)

	// Static sub-routes registered before /:id to avoid parameter shadowing.
	backupsGroup.Get("/settings", h.GetSettings)
	backupsGroup.Put("/settings", h.UpdateSettings)
	backupsGroup.Post("/cleanup", withLimit(h.RunCleanup)...)
	backupsGroup.Post("/sync-offsite", withLimit(h.SyncOffsite)...)
	backupsGroup.Post("/upload", withLimit(h.UploadBackup)...)
	backupsGroup.Post("/test-alert", withLimit(h.TestAlert)...)

	backupsGroup.Post("/:id/verify", h.VerifyBackup)
	backupsGroup.Post("/:id/download", withLimit(h.DownloadBackup)...)
	backupsGroup.Post("/:id/restore", withLimit(h.RestoreBackup)...)
	backupsGroup.Delete("/:id", withLimit(h.DeleteBackup)...)

	systemGroup := api.Group("/admin/system", jwtMW, csrfMW, adminMW)
	systemGroup.Get("/health", h.GetSystemHealth)
}

func (h *Handler) ListBackups(c *fiber.Ctx) error {
	records, err := h.service.ListBackups(c.UserContext())
	if err != nil {
		return handleBackupError(c, err)
	}

	summary := StorageSummary{TotalCount: len(records)}
	for _, rec := range records {
		if rec.LocalPresent {
			summary.LocalTotalBytes += rec.EncSizeBytes
			if rec.Status == StatusVerified || rec.Status == StatusRestored {
				summary.LocalVerifiedCount++
			}
		}
		switch rec.OffsiteStatus {
		case OffsiteSynced:
			summary.OffsiteSyncedCount++
		case OffsitePending:
			summary.OffsitePendingCount++
		case OffsiteFailed:
			summary.OffsiteFailedCount++
		}
	}

	if dir := strings.TrimSpace(h.service.cfg.BackupLocalDir); dir != "" {
		usage, err := GetDiskUsage(dir)
		if errors.Is(err, os.ErrNotExist) {
			usage, err = GetDiskUsage(filepath.Dir(dir))
		}
		if err == nil {
			summary.DiskTotalBytes = usage.TotalBytes
			summary.DiskUsedBytes = usage.UsedBytes
			summary.DiskFreeBytes = usage.FreeBytes
			summary.DiskUsedPercent = usage.UsedPercent
		}
	}

	return utils.SuccessResponse(c, fiber.StatusOK, "Backups retrieved", fiber.Map{
		"backups": records,
		"storage": summary,
	})
}

func (h *Handler) CreateBackup(c *fiber.Ctx) error {
	actorID, ok := requireActorID(c)
	if !ok {
		return utils.ErrorResponse(c, fiber.StatusUnauthorized, "Authentication required")
	}

	rec, err := h.service.CreateBackup(c.UserContext(), TriggerManual, &actorID, c.IP())
	if err != nil {
		return handleBackupError(c, err)
	}
	return utils.SuccessResponse(c, fiber.StatusCreated, "Backup created and verified", rec)
}

func (h *Handler) GetSettings(c *fiber.Ctx) error {
	settings, err := h.service.GetSettings(c.UserContext())
	if err != nil {
		return handleBackupError(c, err)
	}

	maxMB := h.service.cfg.BackupMaxUploadMB
	if maxMB <= 0 {
		maxMB = defaultMaxUploadMB
	}
	status := BackupSettingsStatus{
		MaxUploadMB:       maxMB,
		MaintenanceActive: h.service.IsMaintenanceActive(),
	}
	if len(h.service.cfg.BackupEncryptionKey) == aes256KeySize {
		status.EncryptionConfigured = true
		status.KeyFingerprint = KeyFingerprint(h.service.cfg.BackupEncryptionKey)
	}
	if h.service.offsite != nil {
		status.OffsiteConfigured = true
		status.OffsiteEndpointHost = h.service.offsite.EndpointHost()
		status.OffsiteBucket = h.service.offsite.Bucket()
		status.OffsitePrefix = h.service.offsite.Prefix()
	}
	if h.service.pg != nil {
		status.PGDumpAvailable, status.PGRestoreAvailable = h.service.pg.ToolsAvailable()
	}
	if h.service.notifier != nil {
		status.AlertEmailConfigured = h.service.notifier.IsSMTPConfigured()
		status.AlertWebhookConfigured = h.service.notifier.IsWebhookConfigured()
	}

	return utils.SuccessResponse(c, fiber.StatusOK, "Backup settings retrieved", fiber.Map{
		"settings": settings,
		"status":   status,
	})
}

func (h *Handler) UpdateSettings(c *fiber.Ctx) error {
	actorID, ok := requireActorID(c)
	if !ok {
		return utils.ErrorResponse(c, fiber.StatusUnauthorized, "Authentication required")
	}

	var req UpdateSettingsRequest
	if err := c.BodyParser(&req); err != nil {
		return utils.ErrorResponse(c, fiber.StatusBadRequest, "Invalid request body")
	}

	updated, err := h.service.UpdateSettings(c.UserContext(), actorID, req, c.IP())
	if err != nil {
		return handleBackupError(c, err)
	}
	return utils.SuccessResponse(c, fiber.StatusOK, "Backup settings updated", updated)
}

func (h *Handler) RunCleanup(c *fiber.Ctx) error {
	actorID, ok := requireActorID(c)
	if !ok {
		return utils.ErrorResponse(c, fiber.StatusUnauthorized, "Authentication required")
	}

	deleted, skippedReason, err := h.service.RunRetentionCleanup(c.UserContext(), &actorID, c.IP())
	if err != nil {
		return handleBackupError(c, err)
	}
	return utils.SuccessResponse(c, fiber.StatusOK, "Retention cleanup completed", fiber.Map{
		"deleted":        deleted,
		"deleted_count":  len(deleted),
		"skipped_reason": skippedReason,
	})
}

func (h *Handler) SyncOffsite(c *fiber.Ctx) error {
	synced, failed, err := h.service.SyncPendingOffsite(c.UserContext())
	if err != nil {
		return handleBackupError(c, err)
	}
	return utils.SuccessResponse(c, fiber.StatusOK, "Off-site sync completed", fiber.Map{
		"synced": synced,
		"failed": failed,
	})
}

func (h *Handler) UploadBackup(c *fiber.Ctx) error {
	actorID, ok := requireActorID(c)
	if !ok {
		return utils.ErrorResponse(c, fiber.StatusUnauthorized, "Authentication required")
	}

	fh, err := c.FormFile("file")
	if err != nil {
		return utils.ErrorResponse(c, fiber.StatusBadRequest, "Backup file field 'file' is required")
	}
	if !strings.HasSuffix(strings.ToLower(fh.Filename), ".uspb.enc") {
		return utils.ErrorResponse(c, fiber.StatusBadRequest, "Uploaded backup file must have the .uspb.enc extension")
	}
	if fh.Size <= 0 {
		return utils.ErrorResponse(c, fiber.StatusBadRequest, "Uploaded backup file must not be empty")
	}

	maxMB := h.service.cfg.BackupMaxUploadMB
	if maxMB <= 0 {
		maxMB = defaultMaxUploadMB
	}
	maxBytes := int64(maxMB) * 1024 * 1024
	if fh.Size > maxBytes {
		return utils.ErrorResponse(c, fiber.StatusRequestEntityTooLarge, "Uploaded backup exceeds maximum allowed size")
	}

	f, err := fh.Open()
	if err != nil {
		return utils.ErrorResponse(c, fiber.StatusBadRequest, "Could not open uploaded backup file")
	}
	defer f.Close()

	rec, err := h.service.SaveUploadedBackup(c.UserContext(), f, fh.Size, actorID, c.IP())
	if err != nil {
		return handleBackupError(c, err)
	}
	return utils.SuccessResponse(c, fiber.StatusCreated, "Backup uploaded and verified", rec)
}

func (h *Handler) TestAlert(c *fiber.Ctx) error {
	actorID, ok := requireActorID(c)
	if !ok {
		return utils.ErrorResponse(c, fiber.StatusUnauthorized, "Authentication required")
	}

	if err := h.service.SendTestAlert(c.UserContext(), actorID, c.IP()); err != nil {
		return handleBackupError(c, err)
	}
	return utils.SuccessResponse(c, fiber.StatusOK, "Test alert sent", nil)
}

func (h *Handler) VerifyBackup(c *fiber.Ctx) error {
	actorID, ok := requireActorID(c)
	if !ok {
		return utils.ErrorResponse(c, fiber.StatusUnauthorized, "Authentication required")
	}

	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return utils.ErrorResponse(c, fiber.StatusBadRequest, "Invalid backup ID")
	}

	rec, err := h.service.VerifyBackup(c.UserContext(), id, actorID, c.IP())
	if err != nil {
		return handleBackupError(c, err)
	}
	return utils.SuccessResponse(c, fiber.StatusOK, "Backup verified", rec)
}

func (h *Handler) DownloadBackup(c *fiber.Ctx) error {
	actorID, ok := requireActorID(c)
	if !ok {
		return utils.ErrorResponse(c, fiber.StatusUnauthorized, "Authentication required")
	}

	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return utils.ErrorResponse(c, fiber.StatusBadRequest, "Invalid backup ID")
	}

	var req DownloadRequest
	if err := c.BodyParser(&req); err != nil {
		return utils.ErrorResponse(c, fiber.StatusBadRequest, "Invalid request body")
	}

	filePath, downloadName, contentType, cleanup, err := h.service.PrepareDownload(c.UserContext(), id, actorID, req, c.IP())
	if err != nil {
		return handleBackupError(c, err)
	}

	f, err := os.Open(filePath)
	if err != nil {
		cleanup()
		log.Printf("[ERROR] Failed to open backup file for download: %v", err)
		return utils.ErrorResponse(c, fiber.StatusInternalServerError, "Failed to stream backup file")
	}
	stat, err := f.Stat()
	if err != nil {
		_ = f.Close()
		cleanup()
		log.Printf("[ERROR] Failed to stat backup file for download: %v", err)
		return utils.ErrorResponse(c, fiber.StatusInternalServerError, "Failed to stream backup file")
	}

	safeName := filepath.Base(downloadName)
	disposition := mime.FormatMediaType("attachment", map[string]string{"filename": safeName})
	if disposition == "" {
		disposition = `attachment; filename="backup.uspb.enc"`
	}

	c.Set(fiber.HeaderContentType, contentType)
	c.Set(fiber.HeaderContentDisposition, disposition)
	c.Set("X-Content-Type-Options", "nosniff")
	c.Set(fiber.HeaderCacheControl, "no-store")

	rc := &cleanupReadCloser{f: f, cleanup: cleanup}
	if stat.Size() <= int64(math.MaxInt) {
		return c.Status(fiber.StatusOK).SendStream(rc, int(stat.Size()))
	}
	return c.Status(fiber.StatusOK).SendStream(rc)
}

func (h *Handler) RestoreBackup(c *fiber.Ctx) error {
	actorID, ok := requireActorID(c)
	if !ok {
		return utils.ErrorResponse(c, fiber.StatusUnauthorized, "Authentication required")
	}

	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return utils.ErrorResponse(c, fiber.StatusBadRequest, "Invalid backup ID")
	}

	var req RestoreRequest
	if err := c.BodyParser(&req); err != nil {
		return utils.ErrorResponse(c, fiber.StatusBadRequest, "Invalid request body")
	}

	rec, stagingDir, err := h.service.RestoreBackup(c.UserContext(), id, actorID, req, c.IP())
	if err != nil {
		return handleBackupError(c, err)
	}
	return utils.SuccessResponse(c, fiber.StatusOK, "Backup restored successfully", fiber.Map{
		"backup":            rec,
		"files_staging_dir": stagingDir,
	})
}

func (h *Handler) DeleteBackup(c *fiber.Ctx) error {
	actorID, ok := requireActorID(c)
	if !ok {
		return utils.ErrorResponse(c, fiber.StatusUnauthorized, "Authentication required")
	}

	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return utils.ErrorResponse(c, fiber.StatusBadRequest, "Invalid backup ID")
	}

	var req DeleteRequest
	if err := c.BodyParser(&req); err != nil {
		return utils.ErrorResponse(c, fiber.StatusBadRequest, "Invalid request body")
	}

	if err := h.service.DeleteLocalBackup(c.UserContext(), id, actorID, req, c.IP()); err != nil {
		return handleBackupError(c, err)
	}
	return utils.SuccessResponse(c, fiber.StatusOK, "Local backup copy deleted", nil)
}

func (h *Handler) GetSystemHealth(c *fiber.Ctx) error {
	report, err := h.service.GetSystemHealth(c.UserContext())
	if err != nil {
		return handleBackupError(c, err)
	}
	return utils.SuccessResponse(c, fiber.StatusOK, "System health report retrieved", report)
}

type cleanupReadCloser struct {
	f       *os.File
	cleanup func()
	once    sync.Once
}

func (r *cleanupReadCloser) Read(p []byte) (int, error) {
	return r.f.Read(p)
}

func (r *cleanupReadCloser) Close() error {
	var closeErr error
	r.once.Do(func() {
		if r.f != nil {
			closeErr = r.f.Close()
		}
		if r.cleanup != nil {
			r.cleanup()
		}
	})
	return closeErr
}

func requireActorID(c *fiber.Ctx) (int, bool) {
	id, ok := c.Locals("user_id").(int)
	if !ok || id <= 0 {
		return 0, false
	}
	return id, true
}

func handleBackupError(c *fiber.Ctx, err error) error {
	switch {
	case errors.Is(err, ErrBusy),
		errors.Is(err, ErrSafetyFloor),
		errors.Is(err, ErrSchemaTooNew),
		errors.Is(err, ErrSchemaUpgradeRequired):
		return utils.ErrorResponse(c, fiber.StatusConflict, err.Error())
	case errors.Is(err, ErrNotFound):
		return utils.ErrorResponse(c, fiber.StatusNotFound, "Backup not found")
	case errors.Is(err, ErrInvalidPassword):
		return utils.ErrorResponse(c, fiber.StatusForbidden, "Invalid admin password")
	case errors.Is(err, ErrBadConfirmation):
		return utils.ErrorResponse(c, fiber.StatusBadRequest, err.Error())
	case errors.Is(err, ErrNotConfigured):
		return utils.ErrorResponse(c, fiber.StatusServiceUnavailable, err.Error())
	}

	msg := err.Error()
	if strings.Contains(msg, "exceeds maximum allowed size") {
		return utils.ErrorResponse(c, fiber.StatusRequestEntityTooLarge, msg)
	}
	if isClientValidationError(msg) {
		return utils.ErrorResponse(c, fiber.StatusBadRequest, msg)
	}

	log.Printf("[ERROR] Backup operation failed: %v", err)
	return utils.ErrorResponse(c, fiber.StatusInternalServerError, "Backup operation failed")
}

func isClientValidationError(msg string) bool {
	markers := []string{
		"invalid cron expression",
		"must be between",
		"unsupported download format",
		"invalid uploaded backup",
		"failed decryption verification",
		"failed payload validation",
		"failed pg_restore verification",
		"backup archive is already removed",
		"backup archive is not present on local disk",
	}
	for _, m := range markers {
		if strings.Contains(msg, m) {
			return true
		}
	}
	return false
}
