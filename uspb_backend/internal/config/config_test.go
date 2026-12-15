package config

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"
)

func TestLoadRejectsShortJWTSecret(t *testing.T) {
	t.Setenv("JWT_SECRET", "too-short")
	t.Setenv("APP_ENV", "development")

	_, err := Load()
	if err == nil {
		t.Fatal("expected error for short JWT_SECRET, got nil")
	}
}

func TestLoadRejectsPlaceholderInProduction(t *testing.T) {
	t.Setenv("JWT_SECRET", strings.Repeat("a", 16)+"_change_in_production")
	t.Setenv("APP_ENV", "production")

	_, err := Load()
	if err == nil {
		t.Fatal("expected error for placeholder JWT_SECRET in production, got nil")
	}
}

func TestLoadValidConfigDefaults(t *testing.T) {
	t.Setenv("JWT_SECRET", strings.Repeat("x", 32))
	t.Setenv("APP_ENV", "development")
	t.Setenv("DB_USER", "")
	t.Setenv("DB_NAME", "")
	t.Setenv("BACKUP_ENCRYPTION_KEY", "")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.DBUser != "uspb_app" {
		t.Errorf("expected default DBUser uspb_app, got %s", cfg.DBUser)
	}
	if cfg.DBName != "uspb_auth_db" {
		t.Errorf("expected default DBName uspb_auth_db, got %s", cfg.DBName)
	}
	if cfg.CookieSecure {
		t.Error("expected CookieSecure false in development by default")
	}
}

func TestLoad_BackupKeyRequiredInProduction(t *testing.T) {
	t.Setenv("JWT_SECRET", strings.Repeat("k", 32))
	t.Setenv("APP_ENV", "production")
	t.Setenv("BACKUP_ENCRYPTION_KEY", "")

	_, err := Load()
	if err == nil {
		t.Fatal("expected error when BACKUP_ENCRYPTION_KEY is empty in production, got nil")
	}
}

func TestLoad_BackupKeyInvalidHexRejected(t *testing.T) {
	cases := []struct {
		name string
		env  string
		key  string
	}{
		{"dev non-hex", "development", strings.Repeat("z", 64)},
		{"dev wrong length", "development", strings.Repeat("ab", 16)},
		{"prod non-hex", "production", strings.Repeat("z", 64)},
		{"prod wrong length", "production", strings.Repeat("ab", 16)},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("JWT_SECRET", strings.Repeat("k", 32))
			t.Setenv("APP_ENV", tc.env)
			t.Setenv("BACKUP_ENCRYPTION_KEY", tc.key)

			if _, err := Load(); err == nil {
				t.Fatalf("expected error for invalid BACKUP_ENCRYPTION_KEY (%s), got nil", tc.name)
			}
		})
	}
}

func TestLoad_BackupKeyValidParsesFingerprint(t *testing.T) {
	rawKey := make([]byte, 32)
	for i := range rawKey {
		rawKey[i] = byte(i + 1)
	}
	hexKey := hex.EncodeToString(rawKey)
	sum := sha256.Sum256(rawKey)
	expectedFP := hex.EncodeToString(sum[:])[:12]

	t.Setenv("JWT_SECRET", strings.Repeat("k", 32))
	t.Setenv("APP_ENV", "production")
	t.Setenv("BACKUP_ENCRYPTION_KEY", hexKey)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(cfg.BackupEncryptionKey) != 32 {
		t.Fatalf("expected 32-byte key, got %d", len(cfg.BackupEncryptionKey))
	}
	if len(cfg.BackupKeyFingerprint) != 12 {
		t.Fatalf("expected 12-char fingerprint, got %d (%q)", len(cfg.BackupKeyFingerprint), cfg.BackupKeyFingerprint)
	}
	if cfg.BackupKeyFingerprint != expectedFP {
		t.Errorf("expected fingerprint %s, got %s", expectedFP, cfg.BackupKeyFingerprint)
	}
}

func TestLoad_OffsiteConfiguredCheck(t *testing.T) {
	baseEnv := func(t *testing.T) {
		t.Helper()
		t.Setenv("JWT_SECRET", strings.Repeat("k", 32))
		t.Setenv("APP_ENV", "development")
		t.Setenv("BACKUP_ENCRYPTION_KEY", "")
		t.Setenv("OFFSITE_S3_ENDPOINT", "")
		t.Setenv("OFFSITE_S3_BUCKET", "")
		t.Setenv("OFFSITE_S3_ACCESS_KEY_ID", "")
		t.Setenv("OFFSITE_S3_SECRET_ACCESS_KEY", "")
	}

	t.Run("all set", func(t *testing.T) {
		baseEnv(t)
		t.Setenv("OFFSITE_S3_ENDPOINT", "https://example.r2.cloudflarestorage.com")
		t.Setenv("OFFSITE_S3_BUCKET", "uspb-backups")
		t.Setenv("OFFSITE_S3_ACCESS_KEY_ID", "access")
		t.Setenv("OFFSITE_S3_SECRET_ACCESS_KEY", "secret")

		cfg, err := Load()
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !cfg.IsOffsiteConfigured() {
			t.Error("expected IsOffsiteConfigured() == true when all fields are set")
		}
	})

	missingVars := []string{
		"OFFSITE_S3_ENDPOINT",
		"OFFSITE_S3_BUCKET",
		"OFFSITE_S3_ACCESS_KEY_ID",
		"OFFSITE_S3_SECRET_ACCESS_KEY",
	}
	for _, missing := range missingVars {
		t.Run("missing "+missing, func(t *testing.T) {
			baseEnv(t)
			t.Setenv("OFFSITE_S3_ENDPOINT", "https://example.r2.cloudflarestorage.com")
			t.Setenv("OFFSITE_S3_BUCKET", "uspb-backups")
			t.Setenv("OFFSITE_S3_ACCESS_KEY_ID", "access")
			t.Setenv("OFFSITE_S3_SECRET_ACCESS_KEY", "secret")
			t.Setenv(missing, "")

			cfg, err := Load()
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if cfg.IsOffsiteConfigured() {
				t.Errorf("expected IsOffsiteConfigured() == false when %s is missing", missing)
			}
		})
	}
}

func TestLoad_BackupKeyRejectsSecretReuse(t *testing.T) {
	reusedHex := strings.Repeat("ab", 32)
	cases := []struct {
		name      string
		jwtSecret string
		dbPass    string
		backupDB  string
	}{
		{"matches JWT_SECRET", reusedHex, "other-db-pass", "other-backup-pass"},
		{"matches DB_PASSWORD", strings.Repeat("x", 32), reusedHex, "other-backup-pass"},
		{"matches BACKUP_DB_PASSWORD", strings.Repeat("x", 32), "other-db-pass", reusedHex},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("APP_ENV", "development")
			t.Setenv("JWT_SECRET", tc.jwtSecret)
			t.Setenv("DB_PASSWORD", tc.dbPass)
			t.Setenv("BACKUP_DB_PASSWORD", tc.backupDB)
			t.Setenv("BACKUP_ENCRYPTION_KEY", reusedHex)

			if _, err := Load(); err == nil {
				t.Fatalf("expected error when BACKUP_ENCRYPTION_KEY %s, got nil", tc.name)
			}
		})
	}
}

