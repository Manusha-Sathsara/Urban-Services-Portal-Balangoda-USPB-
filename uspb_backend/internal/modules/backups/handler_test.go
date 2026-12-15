package backups

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/BalangodaUC/uspb_backend/internal/middleware"
	"github.com/BalangodaUC/uspb_backend/internal/modules/auth"
	"github.com/BalangodaUC/uspb_backend/pkg/utils"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

func setupBackupTestApp(t *testing.T, svc *Service, userID int, role string) *fiber.App {
	t.Helper()
	app := fiber.New()
	api := app.Group("/api/v1")

	api.Use(MaintenanceMiddleware(svc))

	api.Get("/health", func(c *fiber.Ctx) error {
		return utils.SuccessResponse(c, fiber.StatusOK, "ok", nil)
	})
	api.Get("/ready", func(c *fiber.Ctx) error {
		if svc != nil && svc.IsMaintenanceActive() {
			return utils.ErrorResponse(c, fiber.StatusServiceUnavailable, "System is briefly restoring a backup. Please try again in a minute.")
		}
		return utils.SuccessResponse(c, fiber.StatusOK, "ready", nil)
	})
	api.Get("/schools", func(c *fiber.Ctx) error {
		return utils.SuccessResponse(c, fiber.StatusOK, "schools", []string{})
	})

	jwtMW := func(c *fiber.Ctx) error {
		if c.Get("X-Test-Unauth") == "true" {
			return utils.ErrorResponse(c, fiber.StatusUnauthorized, "Authentication required")
		}
		c.Locals("user_id", userID)
		c.Locals("role", role)
		return c.Next()
	}
	csrfMW := func(c *fiber.Ctx) error { return c.Next() }
	adminMW := middleware.RequireRoles(auth.RoleAdmin)

	h := NewHandler(svc)
	h.RegisterRoutes(api, jwtMW, csrfMW, adminMW, nil)
	return app
}

func TestBackupRoutes_RequireAdminRole(t *testing.T) {
	pg := newFakePGRunner()
	svc, _, _, adminID, _ := newTestBackupService(t, pg, nil, nil)

	routes := []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/api/v1/admin/backups"},
		{http.MethodPost, "/api/v1/admin/backups"},
		{http.MethodGet, "/api/v1/admin/backups/settings"},
		{http.MethodPut, "/api/v1/admin/backups/settings"},
		{http.MethodPost, "/api/v1/admin/backups/cleanup"},
		{http.MethodPost, "/api/v1/admin/backups/sync-offsite"},
		{http.MethodPost, "/api/v1/admin/backups/upload"},
		{http.MethodPost, "/api/v1/admin/backups/test-alert"},
		{http.MethodPost, "/api/v1/admin/backups/" + uuid.NewString() + "/verify"},
		{http.MethodPost, "/api/v1/admin/backups/" + uuid.NewString() + "/download"},
		{http.MethodPost, "/api/v1/admin/backups/" + uuid.NewString() + "/restore"},
		{http.MethodDelete, "/api/v1/admin/backups/" + uuid.NewString()},
		{http.MethodGet, "/api/v1/admin/system/health"},
	}

	t.Run("non-admin gets 403", func(t *testing.T) {
		app := setupBackupTestApp(t, svc, adminID, auth.RoleTeacher)
		for _, rt := range routes {
			req := httptest.NewRequest(rt.method, rt.path, nil)
			resp, err := app.Test(req, 10000)
			if err != nil {
				t.Fatalf("%s %s error: %v", rt.method, rt.path, err)
			}
			_ = resp.Body.Close()
			if resp.StatusCode != http.StatusForbidden {
				t.Errorf("%s %s as TEACHER: got %d, want 403", rt.method, rt.path, resp.StatusCode)
			}
		}
	})

	t.Run("unauthenticated gets 401", func(t *testing.T) {
		app := setupBackupTestApp(t, svc, adminID, auth.RoleAdmin)
		req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/backups", nil)
		req.Header.Set("X-Test-Unauth", "true")
		resp, err := app.Test(req, 10000)
		if err != nil {
			t.Fatalf("unauth request error: %v", err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("unauth GET /api/v1/admin/backups: got %d, want 401", resp.StatusCode)
		}
	})

	t.Run("admin allowed on read endpoints", func(t *testing.T) {
		app := setupBackupTestApp(t, svc, adminID, auth.RoleAdmin)
		for _, path := range []string{
			"/api/v1/admin/backups",
			"/api/v1/admin/backups/settings",
			"/api/v1/admin/system/health",
		} {
			req := httptest.NewRequest(http.MethodGet, path, nil)
			resp, err := app.Test(req, 10000)
			if err != nil {
				t.Fatalf("GET %s error: %v", path, err)
			}
			_ = resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				t.Errorf("GET %s as ADMIN: got %d, want 200", path, resp.StatusCode)
			}
		}
	})
}

func TestBackupHandler_DownloadUsesPostWithPassword(t *testing.T) {
	pg := newFakePGRunner()
	svc, _, cfg, adminID, password := newTestBackupService(t, pg, nil, nil)
	rec, err := svc.CreateBackup(context.Background(), TriggerManual, &adminID, "127.0.0.1")
	if err != nil {
		t.Fatalf("CreateBackup failed: %v", err)
	}
	app := setupBackupTestApp(t, svc, adminID, auth.RoleAdmin)
	downloadURL := "/api/v1/admin/backups/" + rec.ID.String() + "/download"

	t.Run("GET download is rejected", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, downloadURL, nil)
		resp, err := app.Test(req, 10000)
		if err != nil {
			t.Fatalf("GET download error: %v", err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusMethodNotAllowed && resp.StatusCode != http.StatusNotFound {
			t.Fatalf("GET %s: got %d, want 405 or 404", downloadURL, resp.StatusCode)
		}
	})

	t.Run("POST wrong password gets 403", func(t *testing.T) {
		body, _ := json.Marshal(DownloadRequest{Password: "WrongPass!", Format: "encrypted"})
		req := httptest.NewRequest(http.MethodPost, downloadURL, bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		resp, err := app.Test(req, 10000)
		if err != nil {
			t.Fatalf("POST download wrong password error: %v", err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusForbidden {
			t.Fatalf("POST wrong password: got %d, want 403", resp.StatusCode)
		}
	})

	t.Run("POST valid password streams encrypted archive with hardened headers", func(t *testing.T) {
		body, _ := json.Marshal(DownloadRequest{Password: password, Format: "encrypted"})
		req := httptest.NewRequest(http.MethodPost, downloadURL, bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		resp, err := app.Test(req, 10000)
		if err != nil {
			t.Fatalf("POST encrypted download error: %v", err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			raw, _ := io.ReadAll(resp.Body)
			t.Fatalf("POST encrypted download: got %d (%s), want 200", resp.StatusCode, string(raw))
		}
		cd := resp.Header.Get("Content-Disposition")
		if !strings.HasPrefix(cd, "attachment;") || !strings.Contains(cd, rec.Filename) {
			t.Errorf("unexpected Content-Disposition: %q", cd)
		}
		if got := resp.Header.Get("X-Content-Type-Options"); got != "nosniff" {
			t.Errorf("X-Content-Type-Options: got %q, want nosniff", got)
		}
		if got := resp.Header.Get("Cache-Control"); got != "no-store" {
			t.Errorf("Cache-Control: got %q, want no-store", got)
		}
		gotBytes, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatalf("read response body: %v", err)
		}
		wantBytes, err := os.ReadFile(filepath.Join(cfg.BackupLocalDir, rec.Filename))
		if err != nil {
			t.Fatalf("read local archive: %v", err)
		}
		if !bytes.Equal(gotBytes, wantBytes) {
			t.Fatalf("downloaded encrypted bytes mismatch: got %d bytes, want %d bytes", len(gotBytes), len(wantBytes))
		}
	})

	t.Run("POST valid password streams decrypted dump and removes temp file", func(t *testing.T) {
		body, _ := json.Marshal(DownloadRequest{Password: password, Format: "decrypted"})
		req := httptest.NewRequest(http.MethodPost, downloadURL, bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		resp, err := app.Test(req, 10000)
		if err != nil {
			t.Fatalf("POST decrypted download error: %v", err)
		}
		gotBytes, readErr := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if readErr != nil {
			t.Fatalf("read decrypted body: %v", readErr)
		}
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("POST decrypted download: got %d (%s), want 200", resp.StatusCode, string(gotBytes))
		}
		if !bytes.Equal(gotBytes, pg.dumpPayload) {
			t.Fatalf("decrypted payload mismatch: got %q, want %q", string(gotBytes), string(pg.dumpPayload))
		}
		cd := resp.Header.Get("Content-Disposition")
		if !strings.HasPrefix(cd, "attachment;") || !strings.Contains(cd, ".dump") {
			t.Errorf("unexpected decrypted Content-Disposition: %q", cd)
		}
		if got := resp.Header.Get("X-Content-Type-Options"); got != "nosniff" {
			t.Errorf("X-Content-Type-Options: got %q, want nosniff", got)
		}
		if got := resp.Header.Get("Cache-Control"); got != "no-store" {
			t.Errorf("Cache-Control: got %q, want no-store", got)
		}

		entries, err := os.ReadDir(filepath.Join(cfg.BackupLocalDir, ".tmp"))
		if err != nil {
			t.Fatalf("readdir .tmp: %v", err)
		}
		for _, e := range entries {
			if strings.HasPrefix(e.Name(), "download-dec-") {
				t.Errorf("expected decrypted temp file %s to be cleaned up after streaming", e.Name())
			}
		}
	})
}

func TestMaintenanceMiddleware_BlocksNormalRoutesAndAllowsHealth(t *testing.T) {
	pg := newFakePGRunner()
	svc, _, _, adminID, _ := newTestBackupService(t, pg, nil, nil)

	app := fiber.New()
	api := app.Group("/api/v1")
	api.Use(MaintenanceMiddleware(svc))
	api.Get("/health", func(c *fiber.Ctx) error {
		return utils.SuccessResponse(c, fiber.StatusOK, "healthy", nil)
	})
	api.Get("/ready", func(c *fiber.Ctx) error {
		if svc.IsMaintenanceActive() {
			return utils.ErrorResponse(c, fiber.StatusServiceUnavailable, "System is briefly restoring a backup. Please try again in a minute.")
		}
		return utils.SuccessResponse(c, fiber.StatusOK, "ready", nil)
	})
	api.Get("/schools", func(c *fiber.Ctx) error {
		return utils.SuccessResponse(c, fiber.StatusOK, "schools", []string{})
	})
	api.Post("/admin/backups/:id/restore", func(c *fiber.Ctx) error {
		return utils.SuccessResponse(c, fiber.StatusOK, "restore-allowed", fiber.Map{"actor": adminID})
	})
	api.Post("/admin/backups/:id/restore/extra", func(c *fiber.Ctx) error {
		return utils.SuccessResponse(c, fiber.StatusOK, "should-be-blocked", nil)
	})

	svc.setMaintenance(true)
	defer svc.setMaintenance(false)

	cases := []struct {
		method     string
		path       string
		wantStatus int
	}{
		{http.MethodGet, "/api/v1/schools", http.StatusServiceUnavailable},
		{http.MethodGet, "/api/v1/health", http.StatusOK},
		{http.MethodGet, "/api/v1/ready", http.StatusServiceUnavailable},
		{http.MethodPost, "/api/v1/admin/backups/" + uuid.NewString() + "/restore", http.StatusOK},
		{http.MethodPost, "/api/v1/admin/backups/" + uuid.NewString() + "/restore/extra", http.StatusServiceUnavailable},
	}

	for _, tc := range cases {
		req := httptest.NewRequest(tc.method, tc.path, nil)
		resp, err := app.Test(req, 10000)
		if err != nil {
			t.Fatalf("%s %s error: %v", tc.method, tc.path, err)
		}
		body, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if resp.StatusCode != tc.wantStatus {
			t.Errorf("%s %s during maintenance: got %d (%s), want %d", tc.method, tc.path, resp.StatusCode, string(body), tc.wantStatus)
		}
		if tc.path == "/api/v1/schools" && !strings.Contains(string(body), "restoring a backup") {
			t.Errorf("expected plain-English maintenance message, got %s", string(body))
		}
	}

	svc.setMaintenance(false)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/schools", nil)
	resp, err := app.Test(req, 10000)
	if err != nil {
		t.Fatalf("GET /api/v1/schools after maintenance error: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("GET /api/v1/schools after maintenance: got %d, want 200", resp.StatusCode)
	}
}

func TestBackupHandler_StatusMapping(t *testing.T) {
	cases := []struct {
		name       string
		err        error
		wantStatus int
	}{
		{"ErrBusy", ErrBusy, http.StatusConflict},
		{"ErrNotFound", ErrNotFound, http.StatusNotFound},
		{"ErrSafetyFloor", ErrSafetyFloor, http.StatusConflict},
		{"ErrInvalidPassword", ErrInvalidPassword, http.StatusForbidden},
		{"ErrBadConfirmation", ErrBadConfirmation, http.StatusBadRequest},
		{"ErrSchemaTooNew", ErrSchemaTooNew, http.StatusConflict},
		{"ErrSchemaUpgradeRequired", ErrSchemaUpgradeRequired, http.StatusConflict},
		{"ErrNotConfigured", ErrNotConfigured, http.StatusServiceUnavailable},
		{"wrapped ErrBusy", fmt.Errorf("wrap: %w", ErrBusy), http.StatusConflict},
		{"upload too large", errors.New("uploaded backup exceeds maximum allowed size of 10 MB"), http.StatusRequestEntityTooLarge},
		{"validation", errors.New("daily_keep must be between 1 and 90"), http.StatusBadRequest},
		{"unexpected internal", errors.New("db password leaked internal detail"), http.StatusInternalServerError},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			app := fiber.New()
			app.Get("/err", func(c *fiber.Ctx) error {
				return handleBackupError(c, tc.err)
			})
			req := httptest.NewRequest(http.MethodGet, "/err", nil)
			resp, err := app.Test(req, 10000)
			if err != nil {
				t.Fatalf("request error: %v", err)
			}
			body, _ := io.ReadAll(resp.Body)
			_ = resp.Body.Close()
			if resp.StatusCode != tc.wantStatus {
				t.Errorf("%s: got %d (%s), want %d", tc.name, resp.StatusCode, string(body), tc.wantStatus)
			}
			if tc.wantStatus == http.StatusInternalServerError && strings.Contains(string(body), "password") {
				t.Errorf("500 response leaked internal error details: %s", string(body))
			}
		})
	}

	t.Run("end-to-end handler ErrBusy ErrNotFound ErrSafetyFloor", func(t *testing.T) {
		pg := newFakePGRunner()
		svc, _, _, adminID, password := newTestBackupService(t, pg, nil, nil)
		rec, err := svc.CreateBackup(context.Background(), TriggerManual, &adminID, "127.0.0.1")
		if err != nil {
			t.Fatalf("CreateBackup failed: %v", err)
		}
		app := setupBackupTestApp(t, svc, adminID, auth.RoleAdmin)

		// ErrNotFound on verify
		reqNF := httptest.NewRequest(http.MethodPost, "/api/v1/admin/backups/"+uuid.NewString()+"/verify", nil)
		respNF, err := app.Test(reqNF, 10000)
		if err != nil {
			t.Fatalf("verify unknown id request error: %v", err)
		}
		_ = respNF.Body.Close()
		if respNF.StatusCode != http.StatusNotFound {
			t.Errorf("verify unknown id: got %d, want 404", respNF.StatusCode)
		}

		// ErrSafetyFloor on deleting the only local verified backup
		delBody, _ := json.Marshal(DeleteRequest{Password: password})
		reqSF := httptest.NewRequest(http.MethodDelete, "/api/v1/admin/backups/"+rec.ID.String(), bytes.NewReader(delBody))
		reqSF.Header.Set("Content-Type", "application/json")
		respSF, err := app.Test(reqSF, 10000)
		if err != nil {
			t.Fatalf("delete last local backup request error: %v", err)
		}
		_ = respSF.Body.Close()
		if respSF.StatusCode != http.StatusConflict {
			t.Errorf("delete last local backup: got %d, want 409", respSF.StatusCode)
		}

		// ErrBusy when lock is held
		svc.opMu.Lock()
		reqBusy := httptest.NewRequest(http.MethodPost, "/api/v1/admin/backups", nil)
		respBusy, err := app.Test(reqBusy, 10000)
		svc.opMu.Unlock()
		if err != nil {
			t.Fatalf("create backup while busy request error: %v", err)
		}
		_ = respBusy.Body.Close()
		if respBusy.StatusCode != http.StatusConflict {
			t.Errorf("create backup while busy: got %d, want 409", respBusy.StatusCode)
		}
	})
}

func TestBackupHandler_EndpointsAndSecretRedaction(t *testing.T) {
	pg := newFakePGRunner()
	svc, _, cfg, adminID, password := newTestBackupService(t, pg, nil, nil)
	app := setupBackupTestApp(t, svc, adminID, auth.RoleAdmin)

	// 1. Create backup via POST
	reqCreate := httptest.NewRequest(http.MethodPost, "/api/v1/admin/backups", nil)
	respCreate, err := app.Test(reqCreate, 10000)
	if err != nil {
		t.Fatalf("POST /backups error: %v", err)
	}
	createBody, _ := io.ReadAll(respCreate.Body)
	_ = respCreate.Body.Close()
	if respCreate.StatusCode != http.StatusCreated {
		t.Fatalf("POST /backups: got %d (%s), want 201", respCreate.StatusCode, string(createBody))
	}
	var createEnvelope struct {
		Data BackupRecord `json:"data"`
	}
	if err := json.Unmarshal(createBody, &createEnvelope); err != nil {
		t.Fatalf("unmarshal created backup: %v", err)
	}
	backupID := createEnvelope.Data.ID

	// 2. List backups includes storage summary
	respList, err := app.Test(httptest.NewRequest(http.MethodGet, "/api/v1/admin/backups", nil), 10000)
	if err != nil {
		t.Fatalf("GET /backups error: %v", err)
	}
	listBody, _ := io.ReadAll(respList.Body)
	_ = respList.Body.Close()
	if respList.StatusCode != http.StatusOK || !strings.Contains(string(listBody), `"storage"`) || !strings.Contains(string(listBody), createEnvelope.Data.Filename) {
		t.Fatalf("GET /backups unexpected: status=%d body=%s", respList.StatusCode, string(listBody))
	}

	// 3. Settings never leak encryption key hex
	respSettings, err := app.Test(httptest.NewRequest(http.MethodGet, "/api/v1/admin/backups/settings", nil), 10000)
	if err != nil {
		t.Fatalf("GET /settings error: %v", err)
	}
	settingsBody, _ := io.ReadAll(respSettings.Body)
	_ = respSettings.Body.Close()
	if respSettings.StatusCode != http.StatusOK {
		t.Fatalf("GET /settings status=%d body=%s", respSettings.StatusCode, string(settingsBody))
	}
	keyHex := hex.EncodeToString(cfg.BackupEncryptionKey)
	if strings.Contains(string(settingsBody), keyHex) {
		t.Fatal("GET /settings leaked raw BACKUP_ENCRYPTION_KEY hex")
	}

	// 4. Update settings
	dailyKeep := 21
	updBody, _ := json.Marshal(UpdateSettingsRequest{DailyKeep: &dailyKeep})
	reqUpd := httptest.NewRequest(http.MethodPut, "/api/v1/admin/backups/settings", bytes.NewReader(updBody))
	reqUpd.Header.Set("Content-Type", "application/json")
	respUpd, err := app.Test(reqUpd, 10000)
	if err != nil {
		t.Fatalf("PUT /settings error: %v", err)
	}
	_ = respUpd.Body.Close()
	if respUpd.StatusCode != http.StatusOK {
		t.Fatalf("PUT /settings: got %d, want 200", respUpd.StatusCode)
	}

	// 5. Verify backup
	respVerify, err := app.Test(httptest.NewRequest(http.MethodPost, "/api/v1/admin/backups/"+backupID.String()+"/verify", nil), 10000)
	if err != nil {
		t.Fatalf("POST /verify error: %v", err)
	}
	_ = respVerify.Body.Close()
	if respVerify.StatusCode != http.StatusOK {
		t.Fatalf("POST /verify: got %d, want 200", respVerify.StatusCode)
	}

	// 6. Test alert without notifier configured -> 503
	respAlert, err := app.Test(httptest.NewRequest(http.MethodPost, "/api/v1/admin/backups/test-alert", nil), 10000)
	if err != nil {
		t.Fatalf("POST /test-alert error: %v", err)
	}
	_ = respAlert.Body.Close()
	if respAlert.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("POST /test-alert unconfigured: got %d, want 503", respAlert.StatusCode)
	}

	// 7. Upload rejects non-.uspb.enc extension and accepts valid .uspb.enc archive
	buildUploadReq := func(filename string, content []byte) *http.Request {
		var buf bytes.Buffer
		w := multipart.NewWriter(&buf)
		part, err := w.CreateFormFile("file", filename)
		if err != nil {
			t.Fatalf("CreateFormFile: %v", err)
		}
		_, _ = part.Write(content)
		_ = w.Close()
		req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/backups/upload", &buf)
		req.Header.Set("Content-Type", w.FormDataContentType())
		return req
	}
	respBadExt, err := app.Test(buildUploadReq("backup.sql", []byte("SELECT 1;")), 10000)
	if err != nil {
		t.Fatalf("upload .sql error: %v", err)
	}
	_ = respBadExt.Body.Close()
	if respBadExt.StatusCode != http.StatusBadRequest {
		t.Fatalf("upload .sql extension: got %d, want 400", respBadExt.StatusCode)
	}

	validEncBytes, err := os.ReadFile(filepath.Join(cfg.BackupLocalDir, createEnvelope.Data.Filename))
	if err != nil {
		t.Fatalf("read valid enc file: %v", err)
	}
	respUpload, err := app.Test(buildUploadReq("uploaded.uspb.enc", validEncBytes), 10000)
	if err != nil {
		t.Fatalf("upload .uspb.enc error: %v", err)
	}
	uploadBody, _ := io.ReadAll(respUpload.Body)
	_ = respUpload.Body.Close()
	if respUpload.StatusCode != http.StatusCreated {
		t.Fatalf("upload valid .uspb.enc: got %d (%s), want 201", respUpload.StatusCode, string(uploadBody))
	}

	// 8. Cleanup & sync-offsite
	respCleanup, err := app.Test(httptest.NewRequest(http.MethodPost, "/api/v1/admin/backups/cleanup", nil), 10000)
	if err != nil {
		t.Fatalf("POST /cleanup error: %v", err)
	}
	_ = respCleanup.Body.Close()
	if respCleanup.StatusCode != http.StatusOK {
		t.Fatalf("POST /cleanup: got %d, want 200", respCleanup.StatusCode)
	}
	respSync, err := app.Test(httptest.NewRequest(http.MethodPost, "/api/v1/admin/backups/sync-offsite", nil), 10000)
	if err != nil {
		t.Fatalf("POST /sync-offsite error: %v", err)
	}
	_ = respSync.Body.Close()
	if respSync.StatusCode != http.StatusOK {
		t.Fatalf("POST /sync-offsite: got %d, want 200", respSync.StatusCode)
	}

	// 9. Restore missing confirmation -> 400, valid restore -> 200
	badRestoreBody, _ := json.Marshal(RestoreRequest{Password: password, Confirmation: "NOPE", AcknowledgeDowntime: true})
	reqBadRestore := httptest.NewRequest(http.MethodPost, "/api/v1/admin/backups/"+backupID.String()+"/restore", bytes.NewReader(badRestoreBody))
	reqBadRestore.Header.Set("Content-Type", "application/json")
	respBadRestore, err := app.Test(reqBadRestore, 10000)
	if err != nil {
		t.Fatalf("restore bad confirmation error: %v", err)
	}
	_ = respBadRestore.Body.Close()
	if respBadRestore.StatusCode != http.StatusBadRequest {
		t.Fatalf("restore bad confirmation: got %d, want 400", respBadRestore.StatusCode)
	}

	goodRestoreBody, _ := json.Marshal(RestoreRequest{Password: password, Confirmation: "RESTORE", AcknowledgeDowntime: true})
	reqGoodRestore := httptest.NewRequest(http.MethodPost, "/api/v1/admin/backups/"+backupID.String()+"/restore", bytes.NewReader(goodRestoreBody))
	reqGoodRestore.Header.Set("Content-Type", "application/json")
	respGoodRestore, err := app.Test(reqGoodRestore, 10000)
	if err != nil {
		t.Fatalf("restore valid error: %v", err)
	}
	goodRestoreRespBody, _ := io.ReadAll(respGoodRestore.Body)
	_ = respGoodRestore.Body.Close()
	if respGoodRestore.StatusCode != http.StatusOK {
		t.Fatalf("restore valid: got %d (%s), want 200", respGoodRestore.StatusCode, string(goodRestoreRespBody))
	}
}
