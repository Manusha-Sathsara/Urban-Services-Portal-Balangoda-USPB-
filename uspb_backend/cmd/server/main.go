package main

import (
	"context"
	"flag"
	"log"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/BalangodaUC/uspb_backend/internal/config"
	"github.com/BalangodaUC/uspb_backend/internal/jobs"
	"github.com/BalangodaUC/uspb_backend/internal/middleware"
	"github.com/BalangodaUC/uspb_backend/internal/modules/auth"
	"github.com/BalangodaUC/uspb_backend/internal/modules/backups"
	"github.com/BalangodaUC/uspb_backend/internal/modules/envcert"
	"github.com/BalangodaUC/uspb_backend/internal/modules/garbagefee"
	"github.com/BalangodaUC/uspb_backend/internal/modules/schoolrewards"
	"github.com/BalangodaUC/uspb_backend/pkg/database"
	"github.com/BalangodaUC/uspb_backend/pkg/utils"
	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/cors"
	"github.com/gofiber/fiber/v2/middleware/limiter"
	"github.com/gofiber/fiber/v2/middleware/logger"
	"github.com/gofiber/fiber/v2/middleware/recover"
	"github.com/jmoiron/sqlx"
	"github.com/joho/godotenv"
)

const defaultAPIBodyLimit = 4 * 1024 * 1024

func buildBackupService(cfg *config.Config, db *sqlx.DB) *backups.Service {
	var offsite backups.OffsiteStore
	if cfg.IsOffsiteConfigured() {
		s3Client, err := backups.NewS3Client(
			cfg.OffsiteS3Endpoint,
			cfg.OffsiteS3Region,
			cfg.OffsiteS3Bucket,
			cfg.OffsiteS3AccessKeyID,
			cfg.OffsiteS3SecretAccessKey,
			cfg.OffsiteS3Prefix,
		)
		if err != nil {
			log.Printf("[WARN] Off-site S3 client disabled due to configuration error: %v", err)
		} else {
			offsite = s3Client
		}
	}
	notifier := backups.NewNotifier(cfg)
	repo := backups.NewPostgresRepository(db)
	pgRunner := backups.NewPGRunner(cfg)
	svc := backups.NewService(cfg, repo, pgRunner, offsite, notifier)
	svc.SetDB(db)
	return svc
}

func main() {
	runBackupFlag := flag.Bool("run-backup", false, "Run a single PRE_DEPLOY backup and exit (0=success, 1=failure)")
	flag.Parse()

	if err := godotenv.Load(); err != nil {
		log.Println("[INFO] No .env file loaded, relying on system environment variables")
	}

	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("Configuration error: %v", err)
	}
	if len(cfg.BackupEncryptionKey) == 0 && cfg.Env != "production" {
		log.Println("[WARN] BACKUP_ENCRYPTION_KEY is not set; backup encryption is disabled in development (required in production)")
	}
	if cfg.BackupRestoreDBUser != "" && cfg.BackupRestoreDBUser != cfg.DBUser {
		log.Printf("[WARN] BACKUP_RESTORE_DB_USER (%s) differs from DB_USER (%s); verify uspb_app and uspb_backup table grants after any restore", cfg.BackupRestoreDBUser, cfg.DBUser)
	}

	if *runBackupFlag {
		db, err := database.ConnectPostgres()
		if err != nil {
			log.Printf("[ERROR] Pre-deploy backup failed: could not connect to PostgreSQL: %v", err)
			os.Exit(1)
		}
		if err := db.Ping(); err != nil {
			_ = db.Close()
			log.Printf("[ERROR] Pre-deploy backup failed: PostgreSQL ping failed: %v", err)
			os.Exit(1)
		}
		backupSvc := buildBackupService(cfg, db)
		sigCtx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
		runCtx, cancel := context.WithTimeout(sigCtx, 30*time.Minute)
		rec, backupErr := backupSvc.CreateBackup(runCtx, backups.TriggerPreDeploy, nil, "127.0.0.1")
		cancel()
		stop()
		if closeErr := db.Close(); closeErr != nil {
			log.Printf("[WARN] Error closing database connection after pre-deploy backup: %v", closeErr)
		}
		if backupErr != nil {
			log.Printf("[ERROR] Pre-deploy backup failed: %v", backupErr)
			os.Exit(1)
		}
		log.Printf("[INFO] Pre-deploy backup succeeded: id=%s filename=%s enc_bytes=%d tables=%d includes_files=%t offsite_status=%s",
			rec.ID, rec.Filename, rec.EncSizeBytes, rec.SchemaTableCount, rec.IncludesFiles, rec.OffsiteStatus)
		os.Exit(0)
	}

	maxUploadMB := cfg.BackupMaxUploadMB
	if maxUploadMB <= 0 {
		maxUploadMB = 500
	}
	bodyLimit := (maxUploadMB + 5) * 1024 * 1024
	if bodyLimit < defaultAPIBodyLimit {
		bodyLimit = defaultAPIBodyLimit
	}

	app := fiber.New(fiber.Config{
		AppName:   "Urban Services Portal Balangoda (USPB) Backend",
		BodyLimit: bodyLimit,
	})

	app.Use(recover.New())
	app.Use(logger.New())
	app.Use(cors.New(cors.Config{
		AllowOrigins:     strings.Join(cfg.AllowedOrigins, ","),
		AllowCredentials: true,
		AllowHeaders:     "Origin, Content-Type, Accept, Authorization, X-CSRF-Token, X-Requested-With, Cache-Control, Pragma, Idempotency-Key",
		AllowMethods:     "GET, POST, PUT, PATCH, DELETE, OPTIONS",
	}))

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	var jobRunner *jobs.JobRunner
	var backupSvc *backups.Service
	db, err := database.ConnectPostgres()
	if err != nil {
		if cfg.Env == "production" {
			log.Fatalf("[FATAL] PostgreSQL connection failed in production: %v", err)
		}
		log.Printf("[WARN] PostgreSQL connection warning: %v.", err)
	} else {
		if cfg.Env == "production" {
			if pingErr := db.Ping(); pingErr != nil {
				_ = db.Close()
				log.Fatalf("[FATAL] PostgreSQL ping failed in production: %v", pingErr)
			}
		}
		defer db.Close()

		jobRunner = jobs.NewJobRunner(db)
		jobRunner.StartCronJobs()

		backupSvc = buildBackupService(cfg, db)
		if err := backupSvc.StartScheduler(ctx); err != nil {
			log.Printf("[WARN] Backup scheduler startup warning: %v", err)
		}
	}

	api := app.Group("/api/v1")

	// Keep normal API endpoints constrained to 4 MB while allowing larger multipart uploads on the backup upload route.
	api.Use(func(c *fiber.Ctx) error {
		if c.Method() == fiber.MethodPost && c.Path() == "/api/v1/admin/backups/upload" {
			return c.Next()
		}
		if c.Request().Header.ContentLength() > defaultAPIBodyLimit || len(c.BodyRaw()) > defaultAPIBodyLimit {
			return utils.ErrorResponse(c, fiber.StatusRequestEntityTooLarge, "Request body exceeds maximum allowed size")
		}
		return c.Next()
	})

	api.Use(backups.MaintenanceMiddleware(backupSvc))

	api.Get("/health", func(c *fiber.Ctx) error {
		dbStatus := "connected"
		if db == nil {
			dbStatus = "disconnected"
		}
		return utils.SuccessResponse(c, fiber.StatusOK, "USPB API is healthy and running", fiber.Map{
			"version":  "1.0.0",
			"status":   "operational",
			"database": dbStatus,
		})
	})

	api.Get("/ready", func(c *fiber.Ctx) error {
		if backupSvc != nil && backupSvc.IsMaintenanceActive() {
			return utils.ErrorResponse(c, fiber.StatusServiceUnavailable, "System is briefly restoring a backup. Please try again in a minute.")
		}
		if db == nil {
			return utils.ErrorResponse(c, fiber.StatusServiceUnavailable, "Database is not connected")
		}
		if err := db.Ping(); err != nil {
			return utils.ErrorResponse(c, fiber.StatusServiceUnavailable, "Database ping failed")
		}
		return utils.SuccessResponse(c, fiber.StatusOK, "Service ready", fiber.Map{"database": "connected"})
	})

	if db != nil {
		authRepo := auth.NewRepository(db)
		authService := auth.NewService(authRepo, cfg)
		authHandler := auth.NewHandler(authService, cfg)

		jwtMW := middleware.JWTMiddleware(cfg.JWTSecret, authService)
		csrfMW := middleware.CSRFMiddleware()
		adminMW := middleware.RequireRoles(auth.RoleAdmin)
		loginLimiter := limiter.New(limiter.Config{
			Max:        cfg.LoginRateLimitMax,
			Expiration: cfg.LoginRateLimitWin,
			LimitReached: func(c *fiber.Ctx) error {
				return utils.ErrorResponse(c, fiber.StatusTooManyRequests, "Too many login attempts. Please wait and try again.")
			},
		})

		authHandler.RegisterRoutes(api, jwtMW, csrfMW, adminMW, loginLimiter)

		backupLimiter := limiter.New(limiter.Config{
			Max:        10,
			Expiration: time.Minute,
			LimitReached: func(c *fiber.Ctx) error {
				return utils.ErrorResponse(c, fiber.StatusTooManyRequests, "Too many backup requests. Please wait a minute and try again.")
			},
		})
		backupHandler := backups.NewHandler(backupSvc)
		backupHandler.RegisterRoutes(api, jwtMW, csrfMW, adminMW, backupLimiter)

		// Garbage Fee Management
		api.Use("/garbage-fees", jwtMW, csrfMW, middleware.RequireRoles(auth.RoleFeeOfficer, auth.RoleAdmin))
		gfRepo, err := garbagefee.NewRepositoryWithEnv(db, cfg.Env)
		if err != nil {
			log.Fatalf("GarbageFee repository initialization failed: %v", err)
		}
		gfService := garbagefee.NewService(gfRepo)
		gfHandler := garbagefee.NewHandler(gfService)
		gfHandler.RegisterRoutes(api, adminMW)

		// Environmental Certificates
		api.Use("/environmental-certs", jwtMW, csrfMW, middleware.RequireRoles(auth.RoleEnvOfficer, auth.RoleAdmin))
		envKeyGenerator := func(c *fiber.Ctx) string {
			if uid, ok := c.Locals("user_id").(int); ok && uid > 0 {
				return "uid:" + strconv.Itoa(uid)
			}
			return c.IP()
		}
		envStrictLimiter := limiter.New(limiter.Config{
			Max:          10,
			Expiration:   time.Minute,
			KeyGenerator: envKeyGenerator,
			LimitReached: func(c *fiber.Ctx) error {
				return utils.ErrorResponse(c, fiber.StatusTooManyRequests, "Too many certificate actions. Please wait a minute and try again.")
			},
		})
		envWriteLimiter := limiter.New(limiter.Config{
			Max:          60,
			Expiration:   time.Minute,
			KeyGenerator: envKeyGenerator,
			LimitReached: func(c *fiber.Ctx) error {
				return utils.ErrorResponse(c, fiber.StatusTooManyRequests, "Too many certificate updates. Please wait a minute and try again.")
			},
		})
		envRepo, err := envcert.NewRepositoryWithEnv(db, cfg.Env)
		if err != nil {
			log.Fatalf("Environmental Certificate repository initialization failed: %v", err)
		}
		envService := envcert.NewService(envRepo)
		envHandler := envcert.NewHandler(envService)
		envHandler.RegisterRoutes(api, envStrictLimiter, envWriteLimiter)

		// School Waste Rewards (Manusha + Praneepa)
		srRoleMW := middleware.RequireRoles(auth.RoleTeacher, auth.RoleGarbageSupervisor, auth.RoleAdmin)
		for _, prefix := range []string{"/schools", "/categories", "/badges", "/school-rewards"} {
			api.Use(prefix, jwtMW, csrfMW, srRoleMW)
		}

		schoolRepo := schoolrewards.NewSchoolRepository(db)
		schoolService := schoolrewards.NewSchoolService(schoolRepo)
		schoolHandler := schoolrewards.NewSchoolHandler(schoolService)
		schoolHandler.RegisterRoutes(api)

		categoryRepo := schoolrewards.NewCategoryRepository(db)
		categoryService := schoolrewards.NewCategoryService(categoryRepo)
		categoryHandler := schoolrewards.NewCategoryHandler(categoryService)
		categoryHandler.RegisterRoutes(api)

		badgeRepo := schoolrewards.NewBadgeRepository(db)
		pointsProvider := schoolrewards.NewSQLPointsLedgerProvider(db)
		badgeService := schoolrewards.NewBadgeService(badgeRepo, pointsProvider)
		badgeHandler := schoolrewards.NewBadgeHandler(badgeService)
		badgeHandler.RegisterRoutes(api)

		ledgerRepo := schoolrewards.NewLedgerRepository(db)
		ledgerService := schoolrewards.NewLedgerService(ledgerRepo)
		ledgerHandler := schoolrewards.NewLedgerHandler(ledgerService)
		ledgerHandler.RegisterRoutes(api)
	}

	listenErr := make(chan error, 1)
	go func() {
		log.Printf("Starting USPB Backend server on port :%s", cfg.Port)
		listenErr <- app.Listen(":" + cfg.Port)
	}()

	select {
	case err := <-listenErr:
		if err != nil {
			log.Fatalf("Server startup failed: %v", err)
		}
	case <-ctx.Done():
		stop()
		log.Println("[INFO] Shutdown signal received, stopping background jobs and draining HTTP requests...")
		if backupSvc != nil {
			backupSvc.StopScheduler()
		}
		if jobRunner != nil {
			jobRunner.Stop()
		}
		if err := app.ShutdownWithTimeout(20 * time.Second); err != nil {
			log.Printf("[WARN] Graceful HTTP shutdown error: %v", err)
		}
		log.Println("[INFO] USPB Backend shutdown complete")
	}
}
