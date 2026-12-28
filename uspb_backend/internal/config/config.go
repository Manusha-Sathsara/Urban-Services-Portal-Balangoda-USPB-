package config

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config holds validated runtime configuration for the USPB backend.
type Config struct {
	Port               string
	Env                string
	DBHost             string
	DBPort             string
	DBUser             string
	DBPassword         string
	DBName             string
	DBSSLMode          string
	JWTSecret          string
	AccessTokenTTL     time.Duration
	RefreshTokenTTL    time.Duration
	CookieSecure       bool
	CookieSameSite     string
	AllowedOrigins     []string
	LoginRateLimitMax  int
	LoginRateLimitWin  time.Duration
	LockoutThreshold   int
	LockoutDuration    time.Duration

	// Backup, restore, and migrations configuration
	BackupLocalDir          string
	BackupDBUser            string
	BackupDBPassword        string
	BackupRestoreDBUser     string
	BackupRestoreDBPassword string
	BackupEncryptionKey     []byte
	BackupKeyFingerprint    string
	BackupExtraDirs         []string
	BackupMaxUploadMB       int
	PGDumpBin               string
	PGRestoreBin            string
	MigrationsDir           string

	// Optional append-only off-site S3-compatible storage (e.g. Cloudflare R2)
	OffsiteS3Endpoint        string
	OffsiteS3Region          string
	OffsiteS3Bucket          string
	OffsiteS3AccessKeyID     string
	OffsiteS3SecretAccessKey string
	OffsiteS3Prefix          string

	// Optional alerting (SMTP and/or webhook)
	SMTPHost        string
	SMTPPort        int
	SMTPUser        string
	SMTPPassword    string
	AlertEmailFrom  string
	AlertEmailTo    []string
	AlertWebhookURL string
}

// IsOffsiteConfigured reports whether all required S3-compatible off-site settings are present.
func (c *Config) IsOffsiteConfigured() bool {
	return c.OffsiteS3Endpoint != "" &&
		c.OffsiteS3Bucket != "" &&
		c.OffsiteS3AccessKeyID != "" &&
		c.OffsiteS3SecretAccessKey != ""
}

// IsSMTPConfigured reports whether the minimum SMTP alert settings are present.
func (c *Config) IsSMTPConfigured() bool {
	return c.SMTPHost != "" &&
		c.SMTPPort > 0 &&
		c.AlertEmailFrom != "" &&
		len(c.AlertEmailTo) > 0
}

// Load reads configuration from environment variables and validates security-critical fields.
func Load() (*Config, error) {
	env := getEnv("APP_ENV", "development")
	jwtSecret := strings.TrimSpace(os.Getenv("JWT_SECRET"))

	if len(jwtSecret) < 32 {
		return nil, fmt.Errorf("JWT_SECRET must be set and at least 32 characters long")
	}
	if env == "production" && strings.Contains(jwtSecret, "change_in_production") {
		return nil, fmt.Errorf("JWT_SECRET must not use the example placeholder in production")
	}

	accessMins := getEnvInt("ACCESS_TOKEN_TTL_MINUTES", 15)
	refreshDays := getEnvInt("REFRESH_TOKEN_TTL_DAYS", 7)
	rateMax := getEnvInt("LOGIN_RATE_LIMIT_MAX", 10)
	rateWinSecs := getEnvInt("LOGIN_RATE_LIMIT_WINDOW_SECONDS", 60)
	lockThreshold := getEnvInt("LOGIN_LOCKOUT_THRESHOLD", 5)
	lockMins := getEnvInt("LOGIN_LOCKOUT_MINUTES", 15)

	cookieSecure := getEnvBool("COOKIE_SECURE", env == "production")
	sameSite := getEnv("COOKIE_SAMESITE", "Lax")

	originsRaw := getEnv("CORS_ALLOWED_ORIGINS", "http://localhost:3100")
	var origins []string
	for _, o := range strings.Split(originsRaw, ",") {
		if trimmed := strings.TrimSpace(o); trimmed != "" {
			origins = append(origins, trimmed)
		}
	}

	dbUser := getEnv("DB_USER", "uspb_app")
	dbPassword := os.Getenv("DB_PASSWORD")
	backupDBPassword := os.Getenv("BACKUP_DB_PASSWORD")

	restoreDBUser := getEnv("BACKUP_RESTORE_DB_USER", dbUser)
	restoreDBPassword := os.Getenv("BACKUP_RESTORE_DB_PASSWORD")
	if restoreDBPassword == "" {
		restoreDBPassword = dbPassword
	}

	var backupKey []byte
	var backupKeyFP string
	backupKeyHex := strings.TrimSpace(os.Getenv("BACKUP_ENCRYPTION_KEY"))
	if backupKeyHex == "" {
		if env == "production" {
			return nil, fmt.Errorf("BACKUP_ENCRYPTION_KEY must be set to 64 hex characters (32 bytes) in production")
		}
	} else {
		if backupKeyHex == jwtSecret ||
			(dbPassword != "" && backupKeyHex == dbPassword) ||
			(backupDBPassword != "" && backupKeyHex == backupDBPassword) {
			return nil, fmt.Errorf("BACKUP_ENCRYPTION_KEY must not reuse JWT_SECRET, DB_PASSWORD, or BACKUP_DB_PASSWORD")
		}
		decoded, err := hex.DecodeString(backupKeyHex)
		if err != nil || len(decoded) != 32 {
			return nil, fmt.Errorf("BACKUP_ENCRYPTION_KEY must be exactly 64 hex characters (32 bytes)")
		}
		backupKey = decoded
		sum := sha256.Sum256(decoded)
		backupKeyFP = hex.EncodeToString(sum[:])[:12]
	}

	return &Config{
		Port:              getEnv("PORT", "8080"),
		Env:               env,
		DBHost:            getEnv("DB_HOST", "localhost"),
		DBPort:            getEnv("DB_PORT", "5432"),
		DBUser:            dbUser,
		DBPassword:        dbPassword,
		DBName:            getEnv("DB_NAME", "uspb_auth_db"),
		DBSSLMode:         getEnv("DB_SSLMODE", "disable"),
		JWTSecret:         jwtSecret,
		AccessTokenTTL:    time.Duration(accessMins) * time.Minute,
		RefreshTokenTTL:   time.Duration(refreshDays) * 24 * time.Hour,
		CookieSecure:      cookieSecure,
		CookieSameSite:    sameSite,
		AllowedOrigins:    origins,
		LoginRateLimitMax: rateMax,
		LoginRateLimitWin: time.Duration(rateWinSecs) * time.Second,
		LockoutThreshold:  lockThreshold,
		LockoutDuration:   time.Duration(lockMins) * time.Minute,

		BackupLocalDir:          getEnv("BACKUP_LOCAL_DIR", "./data/backups"),
		BackupDBUser:            getEnv("BACKUP_DB_USER", "uspb_backup"),
		BackupDBPassword:        backupDBPassword,
		BackupRestoreDBUser:     restoreDBUser,
		BackupRestoreDBPassword: restoreDBPassword,
		BackupEncryptionKey:     backupKey,
		BackupKeyFingerprint:    backupKeyFP,
		BackupExtraDirs:         parseCSVEnv("BACKUP_EXTRA_DIRS"),
		BackupMaxUploadMB:       getEnvInt("BACKUP_MAX_UPLOAD_MB", 500),
		PGDumpBin:               getEnv("PG_DUMP_BIN", "pg_dump"),
		PGRestoreBin:            getEnv("PG_RESTORE_BIN", "pg_restore"),
		MigrationsDir:           getEnv("MIGRATIONS_DIR", "./migrations"),

		OffsiteS3Endpoint:        getEnv("OFFSITE_S3_ENDPOINT", ""),
		OffsiteS3Region:          getEnv("OFFSITE_S3_REGION", "auto"),
		OffsiteS3Bucket:          getEnv("OFFSITE_S3_BUCKET", ""),
		OffsiteS3AccessKeyID:     getEnv("OFFSITE_S3_ACCESS_KEY_ID", ""),
		OffsiteS3SecretAccessKey: strings.TrimSpace(os.Getenv("OFFSITE_S3_SECRET_ACCESS_KEY")),
		OffsiteS3Prefix:          getEnv("OFFSITE_S3_PREFIX", "uspb-backups/"),

		SMTPHost:        getEnv("SMTP_HOST", ""),
		SMTPPort:        getEnvInt("SMTP_PORT", 587),
		SMTPUser:        getEnv("SMTP_USER", ""),
		SMTPPassword:    os.Getenv("SMTP_PASSWORD"),
		AlertEmailFrom:  getEnv("ALERT_EMAIL_FROM", ""),
		AlertEmailTo:    parseCSVEnv("ALERT_EMAIL_TO"),
		AlertWebhookURL: getEnv("ALERT_WEBHOOK_URL", ""),
	}, nil
}

func parseCSVEnv(key string) []string {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return nil
	}
	var out []string
	for _, item := range strings.Split(raw, ",") {
		if trimmed := strings.TrimSpace(item); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func getEnv(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func getEnvInt(key string, fallback int) int {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		if parsed, err := strconv.Atoi(v); err == nil && parsed > 0 {
			return parsed
		}
	}
	return fallback
}

func getEnvBool(key string, fallback bool) bool {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		if parsed, err := strconv.ParseBool(v); err == nil {
			return parsed
		}
	}
	return fallback
}
