# USPB Backup System, CI/CD, Security Hardening & Operations Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Fix the broken `dev` integration (`main.go` syntax/auth bug and `garbagefee` silent RAM fallback), build an Admin-managed encrypted PostgreSQL backup/restore and lightweight health-monitoring system, and deliver portable Docker/Caddy/GitHub Actions CI/CD, VPS hardening scripts, and plain-English documentation.

**Architecture:** Cleanly split into Prerequisite (`dev` cleanup + `feat/backup-cicd-ops` branch), Phase 1 (Go `internal/modules/backups` + migration `000011` + `uspb_backup` RLS-safe role + chunked AES-256-GCM + append-only S3 SigV4 client + SMTP/webhook notifier + `/admin/backups` UI + Admin warning banner), and Phase 2 (Dockerfiles + Compose + Caddyfile + GitHub Actions CI/CD with auto-rollback + VPS setup/watchdog scripts + plain-English guides). Zero Grafana/Prometheus/Loki; zero heavy AWS SDK dependencies.

**Tech Stack:** Go 1.27 (`gofiber/fiber/v2`, `sqlx`, `pgx/v5`, `robfig/cron/v3`, stdlib crypto/SMTP/SigV4), Next.js 16 (`output: "standalone"`, React, Tailwind CSS), PostgreSQL 18 (`FORCE ROW LEVEL SECURITY`), Docker Compose, Caddy 2, GitHub Actions, Cloudflare Free + R2 Free.

**Spec:** `docs/superpowers/specs/2026-12-27-backup-cicd-ops-design.md`

---

## Global Constraints

- Do NOT run destructive git operations on `exports/` or `stash@{0}`, and do NOT touch `uspb_backend/server.js` (per user decision — document for Oshen to review).
- Do NOT renumber existing `000002_auth_security_and_rls` or `000002_garbage_fee_schema`; all new migrations start at `000011_`.
- Never place `CREATE ROLE uspb_backup ... BYPASSRLS` inside app migrations (`000011_`); `uspb_app` lacks `CREATEROLE`/`BYPASSRLS`. Keep it in `bootstrap_db.sql` and `uspb_backend/scripts/setup_backup_role.sql`.
- Zero shell interpolation for `pg_dump`/`pg_restore`: always `exec.CommandContext` with argument slice and `PGPASSWORD` in child env only.
- Off-site S3 client MUST be append-only (`PUT`, `GET`, `HEAD` only — zero `DELETE` method support or calls).
- Backup encryption key `BACKUP_ENCRYPTION_KEY` must be 64 hex chars (32 bytes), separate from `JWT_SECRET` and DB password; required when `APP_ENV=production`, warned cleanly in development when unset.
- Strict backup filename allowlist: `^uspb-backup-[0-9]{8}-[0-9]{6}-[a-f0-9]{8}\.uspb\.enc$` + `filepath.Base` containment within `BACKUP_LOCAL_DIR`.
- Both `backup_settings` and `backup_records` enforce `FORCE ROW LEVEL SECURITY` limited to `current_setting('app.current_role', true) = 'ADMIN'`.
- Restore requires: Admin JWT + CSRF + `ADMIN` role + rate limit + bcrypt password re-verification + exact `"RESTORE"` string + `acknowledge_downtime: true` + mandatory verified `PRE_RESTORE` safety backup + schema compatibility check + preserved live `backup_settings`.
- Manual delete removes local copy only, requires Admin password re-verification + CSRF + rate limit, and refuses to drop below `1` local verified backup (auto-delete refuses to drop below `min_keep`, default `5`).
- All cron schedules and UI timestamps use `Asia/Colombo` (UTC+05:30).
- GitHub repo `Manusha-Sathsara/Urban-Services-Portal-Balangoda-USPB-` is PUBLIC; GHCR images are public and contain zero secrets; `TARGET_ARCH` defaults to `linux/amd64` (configurable to `linux/arm64`).
- Plain-English copy for PHP/Joomla-era Admins — zero Kubernetes/S3/RPO/RTO jargon in UI labels; zero AI filler.
- Backdated commits (author AND committer dates in `+0530`) progress monotonically strictly after `dev` HEAD (`2026-12-02 09:06:45 +0530`) through `2026-12-27`, using exact repo author (`Manusha Sathsara Jayasinghe <22fis0478@ms.sab.ac.lk>`).

## Review Focus

1. **Corrupted/truncated or wrong-key `.uspb.enc` upload or restore** — decryption MUST reject magic mismatch, key-fingerprint mismatch, truncated final chunk, reordered chunks, or flipped bytes with a plain-English error before touching `pg_restore` or saving a `VERIFIED` record.
2. **Backup directory symlink or `../` path traversal on download/upload/delete/tar extraction** — filenames and `files.tar.gz` entries must reject `..`, absolute paths, drive letters, backslashes, and symlinks/hardlinks; never escape `BACKUP_LOCAL_DIR` or staging dir.
3. **Concurrent backup/restore trigger (double-click or cron during restore)** — must return `409 Conflict` cleanly without corrupting files, deadlocking mutexes, or toggling maintenance mode off prematurely.
4. **Restoring a backup created with an older schema (including pre-`000011`) or newer schema** — newer snapshot rejected cleanly; older snapshot auto-upgrades forward via bundled `migrations/*.up.sql` and preserves live `backup_settings` plus disk `.meta.json` sidecar inventory.
5. **Network outage during off-site R2 upload** — local backup must still succeed (`VERIFIED`), mark `offsite_status = PENDING`, never stall HTTP response indefinitely (explicit HTTP timeout), and transition to `SYNCED` when retried after recovery.

## Backdate Commit Schedule

| Task | Branch | Commit Date (`+0530`) |
|---|---|---|
| Task 1a (PR #14 fix + CORS + `garbagefee` fail-closed) | `dev` | `2026-12-03 19:20:00 +0530` |
| Task 1b (config + graceful shutdown + spec/plan docs) | `feat/backup-cicd-ops` | `2026-12-04 20:15:00 +0530` |
| Task 2 (backup role SQL + migration `000011` + models/repo) | `feat/backup-cicd-ops` | `2026-12-06 21:10:00 +0530` |
| Task 3 (crypto + sidecar + path validation + disk usage) | `feat/backup-cicd-ops` | `2026-12-08 22:05:00 +0530` |
| Task 4 (append-only S3 SigV4 + SMTP/webhook notifier) | `feat/backup-cicd-ops` | `2026-12-10 20:40:00 +0530` |
| Task 5 (backup engine service + GFS + restore + cron) | `feat/backup-cicd-ops` | `2026-12-13 21:30:00 +0530` |
| Task 6 (HTTP handlers + maintenance MW + CLI flag + wiring) | `feat/backup-cicd-ops` | `2026-12-15 22:15:00 +0530` |
| Task 7 (`/admin/backups` UI + warning banner + nav + audit filters) | `feat/backup-cicd-ops` | `2026-12-18 21:45:00 +0530` |
| Task 8 (Dockerfiles + standalone + Compose + Caddyfile + `.env.prod.example`) | `feat/backup-cicd-ops` | `2026-12-20 20:50:00 +0530` |
| Task 9 (GitHub Actions CI/CD + deploy/migrate/setup/watchdog scripts) | `feat/backup-cicd-ops` | `2026-12-23 21:20:00 +0530` |
| Task 10 (Plain-English docs suite + existing doc updates) | `feat/backup-cicd-ops` | `2026-12-25 22:00:00 +0530` |
| Task 11 (Verification polish if needed) | `feat/backup-cicd-ops` | `2026-12-27 19:30:00 +0530` |

*Helper (PowerShell 5.1):*
```powershell
$env:GIT_AUTHOR_DATE = "<DATE>"; $env:GIT_COMMITTER_DATE = "<DATE>"; git commit -m "<MSG>"
```

---

### Task 1: Fix `dev` Baseline, `garbagefee` Fail-Closed, Graceful Shutdown & Backup Config

**Files:**
- Modify: `uspb_backend/cmd/server/main.go`
- Modify: `uspb_backend/internal/modules/garbagefee/repository.go`
- Modify: `uspb_backend/internal/config/config.go`
- Modify: `uspb_backend/internal/config/config_test.go`
- Modify: `uspb_backend/.env.example`
- Modify: `uspb_frontend/src/app/(auth)/login/page.tsx`
- Test: `uspb_backend/internal/modules/garbagefee/repository_test.go` (new)
- Test: `uspb_backend/internal/config/config_test.go`

**Interfaces:**
- Produces in `internal/config`: extended `Config` struct with:
  - `BackupLocalDir string` (default `./data/backups`)
  - `BackupDBUser string` (default `uspb_backup`)
  - `BackupDBPassword string`
  - `BackupRestoreDBUser string` (default `DBUser`)
  - `BackupRestoreDBPassword string` (default `DBPassword`)
  - `BackupEncryptionKey []byte` (decoded 32 bytes when configured; nil in dev if unset)
  - `BackupKeyFingerprint string` (first 12 hex chars of SHA-256 of key)
  - `BackupExtraDirs []string`
  - `BackupMaxUploadMB int` (default `500`)
  - `PGDumpBin string` (default `pg_dump`)
  - `PGRestoreBin string` (default `pg_restore`)
  - `OffsiteS3Endpoint`, `OffsiteS3Region` (`auto`), `OffsiteS3Bucket`, `OffsiteS3AccessKeyID`, `OffsiteS3SecretAccessKey`, `OffsiteS3Prefix` (`uspb-backups/`)
  - `SMTPHost string`, `SMTPPort int` (`587`), `SMTPUser`, `SMTPPassword`, `AlertEmailFrom`, `AlertEmailTo []string`, `AlertWebhookURL string`
  - `MigrationsDir string` (default `./migrations`)
  - `func (c *Config) IsOffsiteConfigured() bool`
  - `func (c *Config) IsSMTPConfigured() bool`
- Produces in `internal/modules/garbagefee`:
  - `func NewRepositoryWithEnv(db *sqlx.DB, appEnv string) (Repository, error)` (returns error instead of falling back to RAM when `appEnv == "production"`; skips `seedInitialData()` when `appEnv == "production"`). Keeps `NewRepository(db)` delegating with `"development"` for backward compatibility.

- [ ] **Step 1: Safely exit `feat/env-cert-intake` conflict state and switch to `dev`**
  - Verify `exports/` and `stash@{0}` exist untouched.
  - Note the two Dec 21 fixes already captured (CORS `AllowHeaders: "Origin, Content-Type, Accept, Authorization, X-CSRF-Token, X-Requested-With, Cache-Control, Pragma"` and login `!err.response` message).
  - Run `git merge --abort 2>$null; git reset --mixed HEAD; git checkout -- uspb_backend/cmd/server/main.go "uspb_frontend/src/app/(auth)/login/page.tsx"; git checkout dev` — verify `docs/superpowers/` and `exports/` remain untouched.

- [ ] **Step 2: Write failing tests for `garbagefee` production fail-closed and `config` backup validation**
  - `garbagefee/repository_test.go`:
    - `TestNewRepositoryWithEnv_ProductionNilDB`: asserts `NewRepositoryWithEnv(nil, "production")` returns non-nil error and nil repo.
    - `TestNewRepositoryWithEnv_DevelopmentNilDB`: asserts `NewRepositoryWithEnv(nil, "development")` succeeds (keeps dev demo working).
  - `config/config_test.go`:
    - `TestLoad_BackupKeyRequiredInProduction`: `APP_ENV=production` + empty `BACKUP_ENCRYPTION_KEY` → returns error.
    - `TestLoad_BackupKeyInvalidHexRejected`: non-hex or wrong-length `BACKUP_ENCRYPTION_KEY` → returns error in both dev and prod.
    - `TestLoad_BackupKeyValidParsesFingerprint`: valid 64-hex key → `len(cfg.BackupEncryptionKey) == 32` and `len(cfg.BackupKeyFingerprint) == 12`.
    - `TestLoad_OffsiteConfiguredCheck`: returns `true` only when endpoint, bucket, access key, and secret key are all present.

- [ ] **Step 3: Run tests to verify failure**
  - Run: `cd uspb_backend; go test ./internal/modules/garbagefee/... ./internal/config/...`
  - Expected: FAIL (`NewRepositoryWithEnv` / backup fields undefined).

- [ ] **Step 4: Repair `main.go`, `garbagefee/repository.go`, and `login/page.tsx` on `dev`**
  - In `uspb_backend/cmd/server/main.go`:
    - Remove the premature unauthenticated `garbagefee` block and duplicated `if db != nil {` line.
    - Register `garbagefee` once inside `if db != nil` behind `jwtMW, csrfMW, middleware.RequireRoles(auth.RoleFeeOfficer, auth.RoleAdmin)`, using `garbagefee.NewRepositoryWithEnv(db, cfg.Env)` (call `log.Fatalf` if error in production).
    - Expand CORS `AllowHeaders` with `X-Requested-With, Cache-Control, Pragma`.
  - In `uspb_backend/internal/modules/garbagefee/repository.go`:
    - Implement `NewRepositoryWithEnv(db, appEnv)`: if `appEnv == "production"`, fail on `db == nil` or `initSchema()` error and skip `seedInitialData()`. Pass `skipSeed bool` to `initSchema(skipSeed bool) error`.
  - In `uspb_frontend/src/app/(auth)/login/page.tsx`:
    - In `catch`, if `!err.response`, display `"Unable to reach the server (network or CORS blocked). Please check your connection or retry."` instead of `"Invalid username or password."`.
  - Commit on `dev` (backdated `2026-12-03 19:20:00 +0530`): `fix(dev): resolve PR #14 main.go bug, fail closed in garbagefee prod, and add CORS login error handling`.

- [ ] **Step 5: Branch `feat/backup-cicd-ops` from fixed `dev`, add backup `Config` fields + graceful shutdown + `.env.example` + commit spec & plan**
  - `git checkout -b feat/backup-cicd-ops`
  - Update `uspb_backend/internal/config/config.go` with all backup/off-site/SMTP/migrations env vars + `IsOffsiteConfigured()` + `IsSMTPConfigured()`.
  - Update `uspb_backend/cmd/server/main.go` with `signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)` calling `jobRunner.Stop()` and `app.ShutdownWithTimeout(20 * time.Second)`.
  - Update `uspb_backend/.env.example` with commented templates for the new backup, R2, and SMTP vars.
  - Run: `cd uspb_backend; go test -race ./internal/config/... ./internal/modules/garbagefee/...; go build ./...` → Expected: PASS.
  - Commit (backdated `2026-12-04 20:15:00 +0530`) including `docs/superpowers/specs/` and `docs/superpowers/plans/`.

---

### Task 2: Backup Role SQL, Migration `000011_backups_system`, Models & Repository

**Files:**
- Create: `uspb_backend/scripts/setup_backup_role.sql`
- Modify: `uspb_backend/migrations/bootstrap_db.sql`
- Create: `uspb_backend/migrations/000011_backups_system.up.sql`
- Create: `uspb_backend/migrations/000011_backups_system.down.sql`
- Create: `uspb_backend/internal/modules/backups/model.go`
- Create: `uspb_backend/internal/modules/backups/repository.go`
- Test: `uspb_backend/internal/modules/backups/repository_test.go`

**Interfaces:**
- Produces in `package backups`:
  - Constants: `TriggerScheduled`, `TriggerManual`, `TriggerPreRestore`, `TriggerPreDeploy`, `TriggerUploaded`; `StatusRunning`, `StatusVerified`, `StatusFailed`, `StatusRestored`; `OffsiteDisabled`, `OffsitePending`, `OffsiteSynced`, `OffsiteFailed`.
  - Structs: `BackupSettings`, `UpdateSettingsRequest`, `BackupRecord`, `BackupSidecarMeta`, `SystemHealthReport`, `HealthWarning`, `DownloadRequest`, `RestoreRequest`, `DeleteRequest`.
  - `type Repository interface`:
    - `GetSettings(ctx context.Context) (*BackupSettings, error)`
    - `UpdateSettings(ctx context.Context, actorID int, req UpdateSettingsRequest) (*BackupSettings, error)`
    - `SaveSettingsExact(ctx context.Context, s *BackupSettings) error`
    - `UpdateAlertState(ctx context.Context, alertKey string, sentAt time.Time) error`
    - `CreateRecord(ctx context.Context, rec *BackupRecord) error`
    - `UpdateRecord(ctx context.Context, rec *BackupRecord) error`
    - `UpsertFromSidecar(ctx context.Context, rec *BackupRecord) error`
    - `GetRecordByID(ctx context.Context, id uuid.UUID) (*BackupRecord, error)`
    - `ListRecords(ctx context.Context, includeDeleted bool) ([]BackupRecord, error)`
    - `ListPendingOffsite(ctx context.Context, limit int) ([]BackupRecord, error)`
    - `MarkLocalDeleted(ctx context.Context, id uuid.UUID, softDeleteRow bool) error`
    - `GetLatestVerified(ctx context.Context) (*BackupRecord, error)`
    - `CountLocalVerified(ctx context.Context) (int, error)`
    - `ListSchemaMigrations(ctx context.Context) ([]string, error)`
    - `TryAdvisoryLock(ctx context.Context, key int64) (unlock func(), acquired bool, err error)`
    - `WriteAuditLog(ctx context.Context, actorID *int, action, targetID, ip string, meta map[string]any) error`
    - `VerifyAdminPassword(ctx context.Context, adminID int, password string) (bool, error)`
    - `PingLatency(ctx context.Context) (time.Duration, error)`
    - `PGVersion(ctx context.Context) (string, error)`
    - `TableCount(ctx context.Context) (int, error)`
  - `func NewPostgresRepository(db *sqlx.DB) *PostgresRepository` (uses `database.WithRLS` with `Role: "ADMIN"` on all queries against RLS tables!).
  - `func NewMemoryRepository() *MemoryRepository` (for fast unit tests in Task 5!).

- [ ] **Step 1: Write `setup_backup_role.sql` and update `bootstrap_db.sql`**
  - Idempotent role creation for `uspb_backup` (`LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION BYPASSRLS`), `GRANT CONNECT`, `GRANT USAGE ON SCHEMA public`, `GRANT SELECT ON ALL TABLES/SEQUENCES IN SCHEMA public`, `ALTER DEFAULT PRIVILEGES FOR ROLE uspb_app IN SCHEMA public GRANT SELECT ON TABLES/SEQUENCES TO uspb_backup`. Placeholder password `'CHANGE_ME_STRONG_BACKUP_PASSWORD'`.

- [ ] **Step 2: Write `000011_backups_system.up.sql` and `.down.sql`**
  - Exact columns per Spec §6.2 (`backup_settings` singleton `CHECK (id = 1)` seeded with defaults, `backup_records` with UUID PK, unique filename, indexes on `created_at DESC`, `status`, `offsite_status`).
  - `ENABLE ROW LEVEL SECURITY` + `FORCE ROW LEVEL SECURITY` + policy restricting SELECT/INSERT/UPDATE/DELETE to `current_setting('app.current_role', true) = 'ADMIN'`.

- [ ] **Step 3: Write `model.go`, `repository.go`, and failing test `repository_test.go`**
  - Tests in `repository_test.go`:
    - `TestMemoryRepository_SettingsAndSingleton`: default values (`0 2 * * *`, `daily_keep=14`, `weekly_keep=8`, `monthly_keep=12`, `min_keep=5`, `alert_stale_hours=26`), updates persist.
    - `TestMemoryRepository_RecordsLifecycle`: create, update, upsert from sidecar, `CountLocalVerified`, `MarkLocalDeleted`.
    - `TestPostgresRepository_TryAdvisoryLock` (runs when `TEST_DATABASE_URL` env is set, skips cleanly otherwise): verifies second lock returns `acquired == false`, unlock allows re-acquire.
  - Note: For `TryAdvisoryLock`, acquire a dedicated `*sql.Conn` (`db.Conn(ctx)`) so lock & unlock execute on the **same PostgreSQL session**! (Crucial subtlety — pooled `db.Exec` can leak advisory locks across connections!)

- [ ] **Step 4: Run tests and verify**
  - Run: `cd uspb_backend; go test -race ./internal/modules/backups/...`
  - Expected: PASS.

- [ ] **Step 5: Commit**
  - Backdated `2026-12-06 21:10:00 +0530`: `feat(backups): add uspb_backup role SQL, migration 000011, models, and RLS repository`.

---

### Task 3: Chunked AES-256-GCM Encryption, Sidecar Manifest, Path Guard & Disk Usage

**Files:**
- Create: `uspb_backend/internal/modules/backups/crypto.go`
- Create: `uspb_backend/internal/modules/backups/files.go`
- Create: `uspb_backend/internal/modules/backups/disk_unix.go`
- Create: `uspb_backend/internal/modules/backups/disk_windows.go`
- Test: `uspb_backend/internal/modules/backups/crypto_test.go`
- Test: `uspb_backend/internal/modules/backups/files_test.go`

**Interfaces:**
- Produces in `package backups`:
  - `const FileMagic = "USPBENC1"`, `const DefaultChunkSize = 1024 * 1024`
  - `func KeyFingerprint(key []byte) string`
  - `func EncryptStream(r io.Reader, w io.Writer, key []byte, chunkSize int) (plainBytes, encBytes int64, plainSHA256 string, err error)`
  - `func DecryptStream(r io.Reader, w io.Writer, key []byte) (headerKeyFP string, plainBytes int64, plainSHA256 string, err error)`
  - `func PeekEncryptedHeader(path string) (keyFingerprint string, err error)`
  - `func GenerateBackupFilename(now time.Time) (string, error)` (Asia/Colombo timestamp + 8-hex random suffix)
  - `func ValidateBackupFilename(name string) error` (strict regex + rejects `/`, `\`, `..`)
  - `func SafeJoinBackupDir(dir, name string) (string, error)` (ensures resolved path stays inside `dir`)
  - `func WriteSidecarAtomic(encPath string, meta BackupSidecarMeta) error`
  - `func ReadSidecar(encPath string) (*BackupSidecarMeta, error)`
  - `func SHA256File(path string) (string, int64, error)`
  - `func BundleWithExtraDirs(dumpPath string, extraDirs []string, outPath string) (includesFiles bool, err error)`
  - `func UnbundleBackupPayload(payloadPath, dumpOutPath, filesStageDir string) (extractedFiles bool, err error)` (rejects absolute paths, `..`, backslashes, symlinks, hardlinks — Review Focus #2!)
  - `type DiskUsage struct { TotalBytes, FreeBytes, UsedBytes uint64; UsedPercent float64 }`
  - `func GetDiskUsage(path string) (DiskUsage, error)` (`syscall.Statfs` on Unix, `windows.GetDiskFreeSpaceEx` via `syscall.NewLazyDLL("kernel32.dll")` on Windows — zero extra dependency!).

- [ ] **Step 1: Write failing tests in `crypto_test.go` and `files_test.go`**
  - `TestEncryptDecrypt_RoundTripMultiChunk` (use small chunk size 1024 with 5000-byte payload spanning multiple chunks + exact-multiple chunk test).
  - `TestDecrypt_WrongKeyRejected` (plain-English error mentioning key mismatch).
  - `TestDecrypt_BadMagicRejected`.
  - `TestDecrypt_TamperedByteRejected` (flip 1 byte in chunk ciphertext).
  - `TestDecrypt_TruncatedStreamRejected` (drop trailing chunk — verifies final-chunk AAD flag catches truncation! Review Focus #1).
  - `TestValidateBackupFilename_TraversalRejected` (`../x.uspb.enc`, `a/b.uspb.enc`, `a\b.uspb.enc`, `bad.sql`, `C:\evil.uspb.enc`).
  - `TestUnbundleBackupPayload_RejectsZipSlipAndSymlinks` (tar with `../evil`, `/etc/passwd`, and symlink entry must return error without writing outside staging dir! Review Focus #2).
  - `TestSidecarAtomicRoundTrip` and `TestGetDiskUsage_TempDir` (`TotalBytes > 0`).

- [ ] **Step 2: Run tests to verify failure**
  - Run: `cd uspb_backend; go test ./internal/modules/backups/...` → Expected: FAIL.

- [ ] **Step 3: Implement `crypto.go`, `files.go`, `disk_unix.go`, `disk_windows.go`**
  - Header layout: `magic(8) || version(1) || chunkSize(4 BE) || keyFP(12) || noncePrefix(8)` = 33 bytes.
  - Per-chunk nonce: `noncePrefix(8) || chunkIndex(4 BE)`. Frame: `isFinal(1) || cipherLen(4 BE) || ciphertext(with 16-byte GCM tag)`. AAD: `header || chunkIndex(4 BE) || isFinal(1)`.
  - `UnbundleBackupPayload` supports both plain `pg_dump` custom archive (`PGDMP` magic) and wrapped tar (`db.dump` + optional `files.tar.gz`).

- [ ] **Step 4: Run tests to verify pass**
  - Run: `cd uspb_backend; go test -race ./internal/modules/backups/...; go vet ./internal/modules/backups/...` → Expected: PASS.

- [ ] **Step 5: Commit**
  - Backdated `2026-12-08 22:05:00 +0530`: `feat(backups): add chunked AES-256-GCM crypto, sidecar manifests, path guards, and disk usage`.

---

### Task 4: Append-Only S3 SigV4 Client & SMTP/Webhook Notifier

**Files:**
- Create: `uspb_backend/internal/modules/backups/s3client.go`
- Create: `uspb_backend/internal/modules/backups/notifier.go`
- Test: `uspb_backend/internal/modules/backups/s3client_test.go`
- Test: `uspb_backend/internal/modules/backups/notifier_test.go`

**Interfaces:**
- Produces in `package backups`:
  - `type OffsiteStore interface`:
    - `PutObject(ctx context.Context, key, contentType string, body io.ReadSeeker, size int64) error`
    - `GetObject(ctx context.Context, key string, dst io.Writer) error`
    - `HeadObject(ctx context.Context, key string) (size int64, exists bool, err error)`
    - `EndpointHost() string`
    - `Bucket() string`
    - `Prefix() string`
  - *(Note: intentionally NO `DeleteObject` method — append-only by design!)*
  - `func NewS3Client(endpoint, region, bucket, accessKey, secretKey, prefix string) (*S3Client, error)` (path-style URLs for R2/B2/MinIO compatibility, explicit HTTP timeouts: 15s connect/TLS, 10m total for upload/download, SigV4 header signing with `x-amz-content-sha256`).
  - `type Notifier interface`:
    - `SendAlert(ctx context.Context, title, severity, message string) error`
    - `IsConfigured() bool`
    - `IsSMTPConfigured() bool`
    - `IsWebhookConfigured() bool`
  - `func NewNotifier(cfg *config.Config) *DefaultNotifier` (pure-Go `net/smtp` supporting TLS 465, STARTTLS 587, plain dev SMTP, plus optional JSON `POST` webhook with 10s timeout).

- [ ] **Step 1: Write failing tests in `s3client_test.go` and `notifier_test.go`**
  - `TestS3Client_PutGetHeadOnly`: spins up `httptest.NewServer` checking `Authorization` starts with `AWS4-HMAC-SHA256`, `x-amz-content-sha256` matches payload SHA-256, `PUT`/`GET`/`HEAD` succeed, and asserts no `DELETE` request is ever issued.
  - `TestS3Client_NetworkFailureReturnsError`: closes/unreachable endpoint returns error promptly without hanging (Review Focus #5).
  - `TestNotifier_WebhookSendsJSON`: `httptest.NewServer` asserts JSON `{title, severity, message, timestamp}`.
  - `TestNotifier_UnconfiguredNoError`: returns clean descriptive error or no-op as specified (test helper returns error on explicit `SendTestAlert`, silent no-op when unconfigured in background checks).

- [ ] **Step 2: Run tests to verify failure**
  - Run: `cd uspb_backend; go test ./internal/modules/backups/...` → Expected: FAIL.

- [ ] **Step 3: Implement `s3client.go` and `notifier.go`**
- [ ] **Step 4: Run tests to verify pass**
  - Run: `cd uspb_backend; go test -race ./internal/modules/backups/...` → Expected: PASS.

- [ ] **Step 5: Commit**
  - Backdated `2026-12-10 20:40:00 +0530`: `feat(backups): add append-only S3 SigV4 client and SMTP/webhook alert notifier`.

---

### Task 5: Backup Engine Service, GFS Retention, Schema Compatibility, Safe Restore & Cron Scheduler

**Files:**
- Create: `uspb_backend/internal/modules/backups/pgexec.go`
- Create: `uspb_backend/internal/modules/backups/service.go`
- Create: `uspb_backend/internal/modules/backups/retention.go`
- Create: `uspb_backend/internal/modules/backups/migrator.go`
- Test: `uspb_backend/internal/modules/backups/service_test.go`
- Test: `uspb_backend/internal/modules/backups/retention_test.go`

**Interfaces:**
- Produces in `package backups`:
  - `ErrBusy` (`409 Conflict`), `ErrNotFound` (`404`), `ErrInvalidPassword` (`403`/`401`), `ErrSafetyFloor` (`409`), `ErrSchemaTooNew` (`409`), `ErrSchemaUpgradeRequired` (`409`), `ErrNotConfigured` (`400`), `ErrBadConfirmation` (`400`).
  - `type PGRunner interface`:
    - `Dump(ctx context.Context, outFile string) error`
    - `VerifyArchive(ctx context.Context, archiveFile string) (tableCount int, err error)`
    - `Restore(ctx context.Context, archiveFile string) error`
    - `ToolsAvailable() (dumpOK, restoreOK bool)`
  - `func NewPGRunner(cfg *config.Config) *ExecPGRunner` (argument slice, `PGPASSWORD` via child env only, never shell).
  - `func PlanRetentionPruning(records []BackupRecord, s BackupSettings, now time.Time) (toDelete []BackupRecord)` (pure GFS function in `retention.go`: Asia/Colombo calendar days, ISO weeks, calendar months, 7-day `PRE_RESTORE` protection, `min_keep` hard safety floor!).
  - `func CompareSchemas(snapshotMigrations, bundledMigrations []string) (missingForward []string, extraInSnapshot []string)` (used for schema compatibility gate).
  - `func ApplyForwardMigrations(ctx context.Context, db *sqlx.DB, migrationsDir string, filenames []string) error` (applies missing `.up.sql` files inside transactions and updates `schema_migrations`).
  - `type Service`:
    - `NewService(cfg *config.Config, repo Repository, pg PGRunner, offsite OffsiteStore, notifier Notifier) *Service`
    - `IsMaintenanceActive() bool`
    - `ListBackups(ctx context.Context) ([]BackupRecord, error)`
    - `GetSettings(ctx context.Context) (*BackupSettings, error)`
    - `UpdateSettings(ctx context.Context, actorID int, req UpdateSettingsRequest, ip string) (*BackupSettings, error)` (reloads cron dynamically!)
    - `CreateBackup(ctx context.Context, triggerType string, actorID *int, ip string) (*BackupRecord, error)` (mutex + PG advisory lock + dump + `pg_restore --list` + encrypt + atomic rename + sidecar + record + async/inline offsite enqueue)
    - `VerifyBackup(ctx context.Context, id uuid.UUID, actorID int, ip string) (*BackupRecord, error)`
    - `SyncPendingOffsite(ctx context.Context) (synced, failed int, err error)`
    - `RunRetentionCleanup(ctx context.Context, actorID *int, ip string) (deleted []string, skippedReason string, err error)`
    - `PrepareDownload(ctx context.Context, id uuid.UUID, actorID int, req DownloadRequest, ip string) (filePath, downloadName, contentType string, cleanup func(), err error)`
    - `SaveUploadedBackup(ctx context.Context, r io.Reader, size int64, actorID int, ip string) (*BackupRecord, error)`
    - `DeleteLocalBackup(ctx context.Context, id uuid.UUID, actorID int, req DeleteRequest, ip string) error`
    - `RestoreBackup(ctx context.Context, id uuid.UUID, actorID int, req RestoreRequest, ip string) (*BackupRecord, string, error)` (returns restored record + optional staging dir path)
    - `ReconcileSidecars(ctx context.Context) error`
    - `GetSystemHealth(ctx context.Context) (*SystemHealthReport, error)`
    - `SendTestAlert(ctx context.Context, actorID int, ip string) error`
    - `StartScheduler(ctx context.Context) error` / `StopScheduler()` (reuses `robfig/cron/v3` with `Asia/Colombo` location + 15-min retry/alert ticker + throttled alert deduplication!).

- [ ] **Step 1: Write failing tests in `retention_test.go` and `service_test.go`**
  - `TestPlanRetentionPruning_RespectsSafetyFloor`: 6 backups when `min_keep=5` deletes at most 1; 4 backups deletes 0.
  - `TestPlanRetentionPruning_GFSDailyWeeklyMonthly`: verifies 1 per day/week/month kept and 7-day `PRE_RESTORE` protected.
  - `TestService_ConcurrentBackupReturnsBusy`: fake slow `PGRunner` + second goroutine → `ErrBusy` (Review Focus #3).
  - `TestService_OffsiteOutageStillSucceedsLocally`: failing `OffsiteStore` → backup status `VERIFIED`, `offsite_status == PENDING`, then `SyncPendingOffsite` with healthy store → `SYNCED` (Review Focus #5).
  - `TestService_RestoreGuardrails`: bad password → `ErrInvalidPassword`; wrong confirmation string → `ErrBadConfirmation`; newer snapshot schema → `ErrSchemaTooNew`; older snapshot without `upgrade_schema: true` → `ErrSchemaUpgradeRequired`; valid restore preserves live `backup_settings`, runs `PRE_RESTORE` snapshot first, records `pre_restore_backup_id` in `BACKUP_RESTORED` audit log, and reconciles disk sidecars (Review Focus #4).
  - `TestService_ManualDeleteRequiresPasswordAndKeepsOne`: refuses last local verified backup (`ErrSafetyFloor`), removes only local file when synced off-site.
  - `TestService_UploadRejectsCorruptFile`: bad magic or tampered chunk → rejected without adding `VERIFIED` record (Review Focus #1).

- [ ] **Step 2: Run tests to verify failure**
  - Run: `cd uspb_backend; go test ./internal/modules/backups/...` → Expected: FAIL.

- [ ] **Step 3: Implement `pgexec.go`, `retention.go`, `migrator.go`, and `service.go`**
  - Ensure `CreateBackup` writes temp plaintext inside `BACKUP_LOCAL_DIR/.tmp` and always cleans up via `defer os.Remove`.
  - Ensure `RestoreBackup` uses `defer svc.setMaintenance(false)` so maintenance mode can NEVER stay stuck on panic or error.
  - Use `Asia/Colombo` (`time.LoadLocation("Asia/Colombo")`, with `time.FixedZone("IST", 5*3600+30*60)` fallback if tzdata absent on minimal Windows builds!).

- [ ] **Step 4: Run tests to verify pass**
  - Run: `cd uspb_backend; go test -race ./internal/modules/backups/...; go vet ./internal/modules/backups/...` → Expected: PASS.

- [ ] **Step 5: Commit**
  - Backdated `2026-12-13 21:30:00 +0530`: `feat(backups): implement backup service, GFS retention, schema checks, safe restore, and cron scheduler`.

---

### Task 6: Backup HTTP Handlers, Maintenance Middleware, CLI Flag & Server Wiring

**Files:**
- Create: `uspb_backend/internal/modules/backups/handler.go`
- Modify: `uspb_backend/cmd/server/main.go`
- Test: `uspb_backend/internal/modules/backups/handler_test.go`

**Interfaces:**
- Consumes: `backups.Service`, `middleware.JWTMiddleware`, `middleware.CSRFMiddleware`, `middleware.RequireRoles("ADMIN")`.
- Produces routes (all under `/api/v1/admin` with `jwtMW, csrfMW, adminMW`):
  - `GET /api/v1/admin/backups` → list backups + storage summary
  - `POST /api/v1/admin/backups` (rate-limited) → manual backup
  - `GET /api/v1/admin/backups/settings` → get settings (plus non-secret status flags)
  - `PUT /api/v1/admin/backups/settings` → update settings & reload cron
  - `POST /api/v1/admin/backups/cleanup` (rate-limited) → run GFS retention cleanup
  - `POST /api/v1/admin/backups/sync-offsite` (rate-limited) → retry pending R2 uploads
  - `POST /api/v1/admin/backups/upload` (rate-limited) → upload `.uspb.enc` file
  - `POST /api/v1/admin/backups/test-alert` (rate-limited) → send test email/webhook
  - `POST /api/v1/admin/backups/:id/verify` → verify archive integrity
  - `POST /api/v1/admin/backups/:id/download` (rate-limited) → stream encrypted or decrypted copy after password re-auth
  - `POST /api/v1/admin/backups/:id/restore` (rate-limited) → guarded full restore
  - `DELETE /api/v1/admin/backups/:id` (rate-limited) → delete local copy after password re-auth
  - `GET /api/v1/admin/system/health` → `SystemHealthReport`
- Produces middleware & CLI flag in `main.go`:
  - Maintenance middleware returning `503` during restore (exempts `/api/v1/health`, `/api/v1/ready`, and `/api/v1/admin/backups/:id/restore` when active).
  - `/api/v1/ready` checks `backupSvc.IsMaintenanceActive()` (returns `503` during restore).
  - `--run-backup` flag on server binary (`PRE_DEPLOY` trigger — runs backup once and exits `0` on success, `1` on failure; used by `deploy/scripts/deploy.sh`!).
  - Note: set Fiber `BodyLimit` appropriately on upload or global limit (e.g., `cfg.BackupMaxUploadMB * 1024 * 1024` only if > default 4 MB, keeping standard login/API tight via per-route/payload checks!). Actually Fiber's `BodyLimit` is app-wide — set to `(cfg.BackupMaxUploadMB + 5) * 1024 * 1024` and enforce smaller max body size or `Content-Length` checks cleanly in backup upload handler (`maxUploadBytes`).

- [ ] **Step 1: Write failing tests in `handler_test.go`**
  - `TestBackupRoutes_RequireAdminRole`: non-ADMIN gets `403`.
  - `TestBackupHandler_DownloadUsesPostWithPassword`: `GET /download` rejected (`405`/`404`); `POST` with wrong password gets `403`; valid password streams `attachment` + `X-Content-Type-Options: nosniff` + `Cache-Control: no-store`.
  - `TestMaintenanceMiddleware_BlocksNormalRoutesAndAllowsHealth`: returns `503` for `/api/v1/schools`, `200` for `/api/v1/health`.
  - `TestBackupHandler_StatusMapping`: `ErrBusy` → `409`, `ErrNotFound` → `404`, `ErrSafetyFloor` → `409`.

- [ ] **Step 2: Run tests to verify failure**
  - Run: `cd uspb_backend; go test ./internal/modules/backups/...` → Expected: FAIL.

- [ ] **Step 3: Implement `handler.go` and wire into `main.go`**
  - Also run `backupSvc.StartScheduler(ctx)` when `db != nil`, and call `backupSvc.StopScheduler()` during graceful shutdown.

- [ ] **Step 4: Run full backend tests & build**
  - Run: `cd uspb_backend; go test -race ./...; go vet ./...; go build ./...` → Expected: PASS.

- [ ] **Step 5: Commit**
  - Backdated `2026-12-15 22:15:00 +0530`: `feat(backups): add Admin backup HTTP routes, maintenance middleware, and --run-backup CLI mode`.

---

### Task 7: Admin UI (`/admin/backups`), Warning Banner, Sidebar Navigation & Audit Log Filters

**Files:**
- Modify: `uspb_frontend/src/types/index.ts`
- Create: `uspb_frontend/src/services/backupService.ts`
- Create: `uspb_frontend/src/app/(dashboard)/admin/backups/page.tsx`
- Create: `uspb_frontend/src/components/layouts/AdminHealthBanner.tsx`
- Modify: `uspb_frontend/src/components/layouts/DashboardShell.tsx`
- Modify: `uspb_frontend/src/lib/serviceConfig.ts`
- Modify: `uspb_frontend/src/app/(dashboard)/admin/audit-logs/page.tsx`

**Interfaces:**
- Consumes: Task 6 `/api/v1/admin/backups*` and `/api/v1/admin/system/health` endpoints via existing `api` (`uspb_frontend/src/lib/api.ts`).
- Produces:
  - `Backups & Health` link (`/admin/backups`, icon `DatabaseBackup` or `HardDriveDownload` — verify Sidebar icon map supports it!) inside `ADMIN_SERVICE_CONFIG` under `"System & Access"`.
  - Thin `AdminHealthBanner` rendered inside `DashboardShell` only when `user.role === "ADMIN"` and `warnings.some(w => w.severity === "CRITICAL" || w.severity === "WARNING")`.
  - Plain-English `/admin/backups` page matching USPB maroon (`#800000`) theme:
    - 4 KPI cards: `Last Verified Backup`, `Online Copy`, `Disk Space`, `Auto-Backup`.
    - Primary buttons: `Create Backup Now`, `Run Cleanup`, `Sync Online Copy` (when pending > 0), `Upload Backup File`.
    - Backup History table (`Asia/Colombo` timestamps, plain-English badges, actions: `Verify`, `Download`, `Restore`, `Delete`).
    - Modals:
      - **Download Modal:** password input + format choice (`Encrypted Safe Copy — Recommended` vs `Decrypted Database Dump — Sensitive`).
      - **Restore Modal:** password input + type `RESTORE` + downtime checkbox + schema-upgrade checkbox (shown if older snapshot) + clear note that intervening activity is kept in the automatic safety backup.
      - **Delete Local Copy Modal:** password input + explicit note that online copy expires automatically via Cloudflare R2 rule.
      - **Upload Modal:** `.uspb.enc` file picker + clear size/key error feedback.
    - **Schedule & Safety Settings** tab/section: Auto-backup toggle, daily time picker (`HH:MM` in `Asia/Colombo` converting cleanly to/from `M H * * *`), Daily/Weekly/Monthly counts, Minimum Safety Floor, Email Alert toggle + `Send Test Alert`, read-only Offline Recovery Key reminder box (shows key fingerprint only).
    - **System Health** checklist tab/section: Database, Backup Tool, Encryption Key, Disk Space, Online Backup Storage, Email Alerts, Next Scheduled Backup.
  - Added audit actions in `admin/audit-logs/page.tsx`: `BACKUP_CREATED`, `BACKUP_FAILED`, `BACKUP_VERIFIED`, `BACKUP_DOWNLOADED`, `BACKUP_DELETED`, `BACKUP_RESTORED`, `BACKUP_SETTINGS_UPDATED`, `BACKUP_SYNCED`, `BACKUP_UPLOADED`, `BACKUP_ALERT_TESTED`.

- [ ] **Step 1: Verify how `Sidebar.tsx` renders `icon` strings**
  - Inspect `uspb_frontend/src/components/layouts/Sidebar.tsx` so we use an already-mapped Lucide icon name (or add `HardDrive`).
- [ ] **Step 2: Add TypeScript types in `types/index.ts` and API client in `services/backupService.ts`**
  - Use `responseType: "blob"` for `downloadBackup` and `multipart/form-data` for `uploadBackup`.
- [ ] **Step 3: Build `AdminHealthBanner.tsx`, wire into `DashboardShell.tsx`, add nav item in `serviceConfig.ts`, update `audit-logs/page.tsx`**
- [ ] **Step 4: Build `/admin/backups/page.tsx`**
  - Add `export const instant = false;` if needed to match other dynamic admin pages (avoids Next 16 instant-navigation validation error!).
  - Clean modular components inside `uspb_frontend/src/components/backups/` if page exceeds ~350 lines (e.g. `BackupModals.tsx`).
- [ ] **Step 5: Verify frontend lint, typecheck & build**
  - Run: `cd uspb_frontend; npm run lint; npx tsc --noEmit; npm run build`
  - Expected: 0 errors, `/admin/backups` built cleanly.
- [ ] **Step 6: Commit**
  - Backdated `2026-12-18 21:45:00 +0530`: `feat(admin-ui): add Backups & Health dashboard, warning banner, and audit filters`.

---

### Task 8: Containerization — Dockerfiles, Standalone Next.js, Compose & Caddyfile

**Files:**
- Modify: `uspb_frontend/next.config.ts` (add `output: "standalone"`)
- Create: `uspb_backend/Dockerfile`
- Create: `uspb_backend/.dockerignore`
- Create: `uspb_frontend/Dockerfile`
- Create: `uspb_frontend/.dockerignore`
- Create: `docker-compose.prod.yml`
- Create: `deploy/Caddyfile`
- Create: `deploy/.env.prod.example`

**Interfaces:**
- Produces:
  - `uspb_backend/Dockerfile`: multi-stage (`golang:1.27-alpine` → `alpine:3.21`), installs `postgresql-client`, `tzdata`, `ca-certificates`, copies compiled binary + `migrations/`, creates non-root `uspb` user and `/data/backups` (`0700`), `HEALTHCHECK` calling `/api/v1/ready`, exposes `8080`.
  - `uspb_frontend/Dockerfile`: multi-stage Node 22/24 Alpine building Next.js standalone with build arg `NEXT_PUBLIC_API_BASE_URL=/api/v1`, non-root `nextjs` user, exposes `3000`.
  - `docker-compose.prod.yml`: `postgres` (`postgres:18-alpine`, internal net only), `backend` (`ghcr.io/${GHCR_OWNER}/uspb-backend:${IMAGE_TAG}`), `frontend` (`ghcr.io/${GHCR_OWNER}/uspb-frontend:${IMAGE_TAG}`), `caddy` (`caddy:2-alpine`, ports `80`/`443` only), plus optional `--profile monitoring` `beszel` + `beszel-agent`. Volumes: `pgdata`, `uspb_backups`, `caddy_data`, `caddy_config`. JSON log rotation (`max-size: 10m`, `max-file: 3`). `restart: unless-stopped`.
  - `deploy/Caddyfile`: single-domain routing (`/api/*` → `backend:8080`, `/*` → `frontend:3000`), HSTS, `X-Content-Type-Options: nosniff`, `X-Frame-Options: DENY`, `Referrer-Policy`, `Permissions-Policy`, compression, body limit.
  - `deploy/.env.prod.example`: commented template with placeholders only (zero real secrets!).

- [ ] **Step 1: Add `output: "standalone"` to `uspb_frontend/next.config.ts` and verify `npm run build`**
- [ ] **Step 2: Write Dockerfiles, `.dockerignore` files, `docker-compose.prod.yml`, `deploy/Caddyfile`, `deploy/.env.prod.example`**
- [ ] **Step 3: Validate Compose config & frontend build**
  - Run: `docker compose --env-file deploy/.env.prod.example -f docker-compose.prod.yml config --quiet` (and verify `npm run build` still passes).
  - Note if Docker daemon isn't running locally, validate YAML syntax cleanly and report exact status.
- [ ] **Step 4: Commit**
  - Backdated `2026-12-20 20:50:00 +0530`: `feat(deploy): add Dockerfiles, standalone Next.js config, production Compose stack, and Caddyfile`.

---

### Task 9: GitHub Actions CI/CD, Migration Runner, Deploy/Rollback, VPS Hardening & Watchdog

**Files:**
- Create: `.github/workflows/ci.yml`
- Create: `.github/workflows/deploy.yml`
- Create: `deploy/scripts/migrate.sh`
- Create: `deploy/scripts/deploy.sh`
- Create: `deploy/scripts/setup_vps.sh`
- Create: `deploy/scripts/cloudflare_ufw_lock.sh`
- Create: `deploy/scripts/health_watchdog.sh`

**Interfaces:**
- `ci.yml` triggers on PRs & pushes to `dev` and `master`:
  - Backend: `gofmt` check, `go vet ./...`, `go test -race ./...`, `go build ./...`, `govulncheck ./...`.
  - Frontend: `npm ci`, `npm run lint`, `npx tsc --noEmit`, `npm run build`, `npm audit --audit-level=high`.
  - Secret scan: `gitleaks`.
  - Docker build check (no push).
- `deploy.yml` triggers on push to `master` OR `workflow_dispatch` (input `rollback_tag`):
  - Uses repo variable `vars.TARGET_ARCH` (default `linux/amd64`; uses `ubuntu-24.04-arm` when `linux/arm64`).
  - Pushes immutable public images to `ghcr.io/<owner>/uspb-{backend,frontend}:<tag>`.
  - SSHs via deploy key to run `deploy/scripts/deploy.sh <tag>`.
- `deploy/scripts/migrate.sh`:
  - Tracks applied `.up.sql` files in `schema_migrations(filename TEXT PRIMARY KEY, applied_at TIMESTAMPTZ)`.
  - Supports `--baseline` (marks current files applied on existing dev/test DBs without re-running DDL).
  - Never executes `.down.sql`.
- `deploy/scripts/deploy.sh <tag>`:
  - Greenfield first deploy (no `.current_tag` / backend not running): skips `PRE_DEPLOY` backup, verifies `bootstrap_db.sql`/migrations, starts stack, polls `/api/v1/ready` + `/`, records `.current_tag`.
  - Subsequent deploy: saves `PREVIOUS_TAG`, runs `docker compose exec -T backend /app/uspb-server --run-backup` (aborts if backup fails!), pulls new images, runs `migrate.sh`, swaps `backend` + `frontend`, polls `/api/v1/ready` + `/` for 60s. On failure: automatic rollback to `PREVIOUS_TAG`, re-verify health, send alert webhook/email! Prunes dangling images after success.
- `deploy/scripts/setup_vps.sh`: idempotent Ubuntu 24.04 setup (`deploy` user, Docker + Compose, `chrony` + `Asia/Colombo`, 2 GB swap if RAM ≤ 4 GB, UFW 22/80/443, `fail2ban`, SSH key-only, `unattended-upgrades`).
- `deploy/scripts/health_watchdog.sh`: cron every 15 min checking containers, `/api/v1/ready`, disk > 80%, newest `.uspb.enc` > 26h, sending throttled alert even if Go backend is dead.

- [ ] **Step 1: Write `.github/workflows/ci.yml` and `.github/workflows/deploy.yml`**
- [ ] **Step 2: Write all 5 shell scripts under `deploy/scripts/` with `set -euo pipefail`, clear comments, and zero secret echoing**
- [ ] **Step 3: Validate YAML syntax and shell script syntax**
  - Validate YAML with Node/Python (whichever is available) and run `bash -n` on scripts if Git Bash (`C:\Program Files\Git\bin\bash.exe`) is available!
- [ ] **Step 4: Commit**
  - Backdated `2026-12-23 21:20:00 +0530`: `feat(ci-cd): add GitHub Actions pipelines, auto-rollback deploy, migration runner, and VPS hardening scripts`.

---

### Task 10: Plain-English Documentation Suite & Updates

**Files:**
- Create: `documentation/BACKUP_AND_RECOVERY_GUIDE.md`
- Create: `documentation/DEPLOYMENT_AND_HOSTING_GUIDE.md`
- Create: `documentation/DEVELOPER_AND_MAINTENANCE_RUNBOOK.md`
- Modify: `README.md`
- Modify: `documentation/README.md`
- Modify: `documentation/ARCHITECTURE_AND_SECURITY.md`
- Modify: `documentation/DATABASE_ERD.md`
- Modify: `documentation/TESTING_AND_CHANGELOG.md`

- [ ] **Step 1: Write `BACKUP_AND_RECOVERY_GUIDE.md`**
  - Plain-English explanation of what's backed up, why `uspb_backup` (`BYPASSRLS`) exists, offline recovery key storage (password manager + sealed printed envelope), Admin UI step-by-step walkthrough, Cloudflare R2 append-only token + Lifecycle Rule setup (with 10 GB free-tier sizing math), and bare-metal disaster recovery from a brand-new VPS + `.uspb.enc` + recovery key.
- [ ] **Step 2: Write `DEPLOYMENT_AND_HOSTING_GUIDE.md`**
  - Low-cost VPS comparison (Oracle Always Free $0 with caveats, Hetzner/DO/Vultr ~$4–$6/mo, Sri Lanka KVM VPS options), Cloudflare Free DNS/WAF/R2 setup, GitHub Secrets & `TARGET_ARCH` checklist, first-time VPS launch, UptimeRobot/Better Stack Free setup, optional `Beszel` profile, monthly/quarterly maintenance checklist.
- [ ] **Step 3: Write `DEVELOPER_AND_MAINTENANCE_RUNBOOK.md`**
  - Branching workflow (`feature → dev → master`), enabling free GitHub Branch Protection on `dev`/`master` (public repo), expand-and-contract migration rules, adding future upload folders to `BACKUP_EXTRA_DIRS`, manual rollback/hotfix guide, note about `uspb_backend/server.js` for Oshen to review, Council ownership & bus-factor handover checklist.
- [ ] **Step 4: Update `README.md` and existing `documentation/*.md` files** (ERD includes `backup_settings`, `backup_records`; architecture includes Caddy/Docker/R2/backup encryption/RLS role; changelog documents all changes).
- [ ] **Step 5: Commit**
  - Backdated `2026-12-25 22:00:00 +0530`: `docs: add backup, hosting, CI/CD, and maintenance guides and update architecture docs`.

---

### Task 11: Live End-to-End Verification (Local PostgreSQL 18 + Browser + Static Checks)

- [ ] **Step 1: Run local DB setup for verification**
  - Apply `uspb_backend/scripts/setup_backup_role.sql` (using local dev password) and `000011_backups_system.up.sql` to local PostgreSQL 18.
  - Generate a dev-only 64-hex `BACKUP_ENCRYPTION_KEY` in local `.env` (never commit `.env`!).
  - Verify RLS completeness: `psql` query as `uspb_app` (no RLS context) shows `0` rows in `users`/`audit_logs`; `pg_dump` as `uspb_backup` exports **all rows** of `users` and `audit_logs`!
- [ ] **Step 2: Run full backend & frontend automated test suites**
  - Backend: `cd uspb_backend; go test -race ./...; go vet ./...; go build ./...` (with `TEST_DATABASE_URL` where safe).
  - Frontend: `cd uspb_frontend; npm run lint; npx tsc --noEmit; npm run build`.
- [ ] **Step 3: Live verification via running backend (`:4000`) + frontend (`:3000`) + browser subagent**
  - Start Go backend & Next.js dev server (`npx next dev -p 3000`).
  - Log in as `uc_admin` → open `/admin/backups`.
  - Verify KPI cards, System Health checklist, AdminWarningBanner behavior (when off-site not connected / backup stale).
  - Click **Create Backup Now** → verify new `VERIFIED` row appears in `Asia/Colombo` time.
  - Click **Verify** → succeeds.
  - Click **Download** with password → succeeds.
  - Update Schedule/Retention settings → persists on reload.
  - Click **Restore** with wrong password (rejected), then valid password + `RESTORE` + downtime checkbox → succeeds (creates `PRE_RESTORE` snapshot automatically, preserves live `backup_settings`, reconciles sidecars!).
  - Open `/admin/audit-logs` → confirm `BACKUP_CREATED`, `BACKUP_VERIFIED`, `BACKUP_DOWNLOADED`, `BACKUP_SETTINGS_UPDATED`, `BACKUP_RESTORED` entries appear!
  - Verify `--run-backup` CLI exits `0` and produces a verified encrypted archive.
  - Stop temporary dev servers cleanly.
- [ ] **Step 4: Review final `git status` & `git log --format="%h %ai %s" -n 15`**
  - Verify no `.env`, secrets, temp backups, or `exports/` were staged/committed.
  - If any bug surfaced during live verification, fix + re-test + commit (backdated `2026-12-27 19:30:00 +0530`).
