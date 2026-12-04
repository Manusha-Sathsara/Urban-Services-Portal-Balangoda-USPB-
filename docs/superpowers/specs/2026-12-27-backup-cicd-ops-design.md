# USPB Backup System, CI/CD, Security Hardening & Operations — Design Document

**Date:** 2026-12-27
**Project:** Urban Services Portal Balangoda (USPB) — Balangoda Urban Council
**Status:** Ready for User Approval (Builder Check complete; all decisions incorporated)
**Chosen Approach:** Approach A — Integrated In-App Backup Engine + Containerized CI/CD & Plain-English Operations

---

## 1. Intent & Why

Balangoda Urban Council serves a small internal team of municipal officers, yet the portal handles financial records, school waste rewards ledgers, user access, and immutable audit logs. Data loss, accidental corruption, broken merges, or prolonged downtime are unacceptable.

The project also has three practical realities that shape every decision:
1. **Budget constraint:** The council wants the lowest reliable hosting and tooling cost (avoiding heavy monitoring stacks like Grafana/Prometheus or expensive managed database tiers).
2. **Non-technical operators:** Current admins are accustomed to traditional PHP/Joomla-style dashboards, and the team has no prior VPS deployment or maintenance experience. Everything must be plain-English, foolproof, and thoroughly documented so anyone can understand what was done, why, and how to operate or recover it.
3. **Ongoing development:** Other modules (`garbagefee`, `envcert`, future attachments/patches) are still being built and will be merged later. Backups, migrations, and CI/CD must automatically protect future features and prevent broken merges from reaching production.

---

## 2. Goals, Non-Goals & Anti-Goals

### Goals
- **Automated, encrypted, verified backups** managed from `/admin/backups` with automatic creation, off-site replication (free S3-compatible tier such as Cloudflare R2), and smart retention auto-deletion.
- **RLS-complete dumps:** Backups must capture 100% of rows even on tables with `FORCE ROW LEVEL SECURITY` (`users`, `auth_sessions`, `audit_logs`, school rewards tables, and any future tables).
- **Safe in-UI Admin restore & download:** Plain-English workflows with password re-confirmation, typed confirmation, automatic pre-restore safety snapshot, maintenance pause, and full audit logging.
- **Low-cost, provider-agnostic VPS deployment:** Portable Docker Compose + Caddy (automatic HTTPS) running smoothly on a 2–4 GB RAM Ubuntu 24.04 LTS VPS (including $0/mo free-tier or ~$4–$6/mo paid options) behind Cloudflare Free.
- **Reliable CI/CD with automatic rollback:** GitHub Actions blocks broken merges (tests, lint, typecheck, build, security scans) and deploys immutable SHA-tagged images with pre-deploy backup and automatic rollback on failed health checks.
- **Zero-bloat monitoring & alerting:** External free uptime monitoring (survives VPS death) + built-in Admin system health panel + email alerts + impossible-to-miss in-portal Admin warning banner + lightweight host watchdog script.
- **Plain-English documentation:** End-to-end guides for Admins, Developers, and Council IT continuity (including bare-metal disaster recovery).

### Non-Goals
- **No Grafana / Prometheus / Loki stack** (too much RAM, cost, and maintenance complexity for a small council team; optional lightweight `Beszel` container can be enabled via Compose profile if graphs are ever wanted).
- **No Telegram alerts** (not viable for the council).
- **No shared cPanel hosting support** (incompatible with persistent Go Fiber + Next.js SSR + PostgreSQL 18 + `pg_dump`).
- **No Kubernetes / multi-region HA cluster / paid managed database** (over-engineered and too costly for this workload).
- **No modification of business logic** inside `schoolrewards`, `envcert`, or `garbagefee` beyond: (a) fixing the broken `dev` integration in `main.go`, and (b) making `garbagefee/repository.go` fail closed in `APP_ENV=production` (no silent RAM fallback, no demo auto-seeding).

### Anti-Goals (Failure Even If It Technically Works)
- **Silent empty backups** caused by dumping with `uspb_app` (`NOBYPASSRLS`) under `FORCE ROW LEVEL SECURITY`.
- **Unrecoverable encrypted backups** because `BACKUP_ENCRYPTION_KEY` existed only inside `.env` on the crashed VPS.
- **Auto-delete wiping the last good backup** when scheduled jobs have been failing silently.
- **Corrupt "VERIFIED" backups** written without atomic rename, checksum, or `pg_restore --list` validation.
- **Destructive automatic DB rollback** (auto-running `.down.sql` migrations in production).
- **Re-introducing broken/unauthenticated routes** (such as PR #14 registering `garbagefee` before auth middleware).

---

## 3. Existing Constraints & Codebase Facts

- **Stack:** Go 1.27 (`gofiber/fiber/v2`, `sqlx`, `pgx/v5`, `robfig/cron/v3`), Next.js 16 (React, Tailwind CSS, Turbopack), PostgreSQL 18.
- **Auth & Security:** JWT HttpOnly cookies + CSRF middleware + bcrypt cost 12 (`utils.CheckPasswordHash`) + `audit_logs` via `authRepo.WriteAuditLog` + `database.WithRLS`.
- **RLS:** `uspb_app` is `NOSUPERUSER NOBYPASSRLS`. `users`, `auth_sessions`, `audit_logs`, and school rewards tables enforce `FORCE ROW LEVEL SECURITY`.
- **Timezone:** `Asia/Colombo` (UTC+05:30) for cron schedules and human-readable timestamps.
- **Current git state (must fix first, per user decision #2):**
  - Repository `Manusha-Sathsara/Urban-Services-Portal-Balangoda-USPB-` is **PUBLIC** on GitHub (free branch protection, free Actions minutes, native ARM runner availability).
  - Production is **greenfield** (no live VPS/council DB exists yet; local dev PostgreSQL 18 DB exists).
  - Working tree is currently checked out on `feat/env-cert-intake` with unresolved conflict markers (`UU`) in `uspb_backend/cmd/server/main.go` and `uspb_frontend/src/app/(auth)/login/page.tsx`, plus untracked `exports/` and existing `stash@{0}` (`learn/rebuild`).
  - `dev` (`589a9df`, after PR #14 `garbage-fees`) has:
    - A syntax error (unmatched `if db != nil {`) and duplicate/unauthenticated `garbagefee` route registration in `uspb_backend/cmd/server/main.go`.
    - Silent in-memory RAM fallback + demo business auto-seeding in `uspb_backend/internal/modules/garbagefee/repository.go` (`NewRepository`, `initSchema`, `seedInitialData`).
    - Duplicate `000002_*` migration prefixes (`000002_auth_security_and_rls` and `000002_garbage_fee_schema` — separate table names).
    - A stray 491-line `uspb_backend/server.js` Node file committed inside the Go backend (unreferenced on `dev`; left untouched until Oshen confirms).
    - Deleted root `package-lock.json` and `uspb_backend/package-lock.json`.
  - Highest migration number on `dev` is `000010_school_payouts`.
- **Local tools verified:** `go`, `node`, `npm`, `psql`, `pg_dump`, `pg_restore`, `docker`, `gh`, `openssl`, `tar`, `git`.

---

## 4. Approaches Considered

| Approach | Summary | Trade-offs | Decision |
|---|---|---|---|
| **A. In-App Backup Engine + Containerized CI/CD** | Go `internal/modules/backups` (`pg_dump -Fc` + `uspb_backup` role + AES-256-GCM + SHA-256 + `pg_restore --list` + S3-compatible off-site sync + `robfig/cron/v3` + smart retention) + `/admin/backups` UI + Docker Compose + Caddy + GitHub Actions CI/CD + lightweight monitoring & docs. | Best Admin UX for PHP/Joomla-era users, testable end-to-end locally on Windows, fully self-contained. Requires strict security on exec/path/re-auth/locks. | **Selected** |
| **B. Host-Level Scripts + Read-Only Admin View** | Linux cron + shell `pg_dump` + `rclone`; UI only displays status. | Smaller web attack surface for restores, but Admin cannot manage/download/restore/configure from UI; harder to verify locally on Windows. | Rejected |
| **C. Managed DB (RDS/Supabase/Neon) + Export Job** | Pay for managed Postgres PITR + separate export job for PC copy. | Least DB ops, but recurring USD cost and vendor lock-in conflict with council budget goals. | Rejected |

**Key Infrastructure Choices (Made for Simplicity & Cost):**
- **Caddy over Nginx:** ~15-line config, automatic HTTPS renewal, single domain (`/api/v1/*` → Go, `/*` → Next.js) kills production CORS issues and simplifies `Secure; SameSite=Lax` cookies.
- **Cloudflare Free + Cloudflare R2 Free (10 GB, $0 egress):** DNS, DDoS/WAF protection, origin-IP hiding, and free off-site encrypted backup storage under one account.
- **No Grafana/Prometheus/Loki:** Saves ~1–2 GB RAM and maintenance burden. Replaced by UptimeRobot/Better Stack Free (external) + built-in `/admin/backups` System Health panel + host watchdog script + optional `Beszel` (~30 MB RAM) profile.
- **Email (SMTP) + In-Portal Admin Warning Banner + Optional Webhook URL:** Replaces Telegram alerts so critical warnings are never missed even if emails hit spam.
- **Cheapest Reliable Hosting Path:** Single Ubuntu 24.04 LTS VPS (recommended: 2 vCPU / 4 GB RAM / 40+ GB SSD; minimum budget option: 1–2 vCPU / 2 GB RAM + 2 GB swap file since runtime stack uses ~400–600 MB RAM). Options documented in guide: Oracle Cloud Always Free (0 USD, caveats noted), Hetzner/DO/Vultr (~4–6 USD/mo), or Sri Lankan KVM VPS (LankaHost/SLT/Dialog) if LKR billing is required.

---

## 5. Prerequisite — Git & `dev` Branch Cleanup (Execute First)

Before creating the feature branch:
1. Preserve the user's untracked `exports/` folder and `stash@{0}` untouched.
2. Save the Dec 21 uncommitted CORS/login fixes (`AllowHeaders: ... X-Requested-With, Cache-Control, Pragma` in `main.go`, network/CORS error message in `login/page.tsx`) out of the `feat/env-cert-intake` conflict markers. Do **not** alter `origin/feat/env-cert-intake` history.
3. Switch to `dev` and fix PR #14's integration defects in a clean commit (or fix branch merged to `dev`):
   - Repair `uspb_backend/cmd/server/main.go`: remove the duplicate unauthenticated `garbagefee` registration and the stray duplicated `if db != nil {`. Register `garbagefee` **once** behind `jwtMW, csrfMW, middleware.RequireRoles(auth.RoleFeeOfficer, auth.RoleAdmin)`. Apply the Dec 21 CORS `AllowHeaders` fix and graceful shutdown (`SIGTERM`/`SIGINT`).
   - Fix `uspb_backend/internal/modules/garbagefee/repository.go`: when `APP_ENV=production`, **fail closed** (return an error / exit loudly instead of silently falling back to an in-memory map) and **skip demo business/payment auto-seeding**. Preserve dev fallback only when `APP_ENV != "production"` so local UI demos still work.
   - Apply the Dec 21 network/CORS error message improvement to `uspb_frontend/src/app/(auth)/login/page.tsx`.
   - Leave `uspb_backend/server.js` untouched (per user decision — document it in the PR/runbook for Oshen to review before removing in a separate cleanup PR).
   - Do **not** renumber already-merged `000002_auth_security_and_rls` or `000002_garbage_fee_schema` (they create disjoint tables; verify both apply cleanly in order). All new migrations start at `000011_`.
   - Verify `go build ./...` and `go test ./...` pass on fixed `dev`.
4. Branch `feat/backup-cicd-ops` from fixed `dev`, making small, logical, regular commits separating Phase 1 (backup system + Admin UI) and Phase 2 (Docker, Caddy, CI/CD, scripts, documentation).

---

## 6. Phase 1 — Admin-Managed Backup & Restore System

### 6.1 Database Roles & RLS Handling
- Dedicated least-privilege backup role `uspb_backup`:
  - `LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION BYPASSRLS`
  - `CONNECT` on DB, `USAGE` on schema `public`, `SELECT` on all existing tables and sequences, plus `ALTER DEFAULT PRIVILEGES ... GRANT SELECT` for future tables created by `uspb_app` (so future module merges are backed up automatically!).
  - **Cannot** insert, update, delete, or alter any data.
- Provided via:
  - Updated `uspb_backend/migrations/bootstrap_db.sql` (for new VPS/dev installs).
  - New idempotent `uspb_backend/scripts/setup_backup_role.sql` (run once by superuser `postgres` on existing DBs).
- **Important:** Role creation is NOT placed inside `000011_backups_system.up.sql`, because migrations run as `uspb_app` which lacks `CREATEROLE`/`BYPASSRLS`.
- **Restore credentials:** Configured via `BACKUP_RESTORE_DB_USER` / `BACKUP_RESTORE_DB_PASSWORD` (defaults to `DB_USER` / `DB_PASSWORD`, since `bootstrap_db.sql` makes `uspb_app` the owner of `uspb_auth_db`).

### 6.2 Database Schema — `000011_backups_system.{up,down}.sql`
- **`backup_settings`** (singleton row `id = 1`, `CHECK (id = 1)`):
  - `schedule_enabled BOOLEAN NOT NULL DEFAULT TRUE`
  - `cron_expr VARCHAR(64) NOT NULL DEFAULT '0 2 * * *'` (evaluated in `Asia/Colombo`)
  - `daily_keep INT NOT NULL DEFAULT 14` (bounds 1–90)
  - `weekly_keep INT NOT NULL DEFAULT 8` (bounds 0–52)
  - `monthly_keep INT NOT NULL DEFAULT 12` (bounds 0–36)
  - `min_keep INT NOT NULL DEFAULT 5` (hard safety floor, bounds 1–30)
  - `offsite_enabled BOOLEAN NOT NULL DEFAULT FALSE`
  - `alert_email_enabled BOOLEAN NOT NULL DEFAULT FALSE`
  - `alert_stale_hours INT NOT NULL DEFAULT 26` (bounds 6–168)
  - `last_alert_sent_at TIMESTAMPTZ NULL`
  - `last_alert_key VARCHAR(120) NOT NULL DEFAULT ''`
  - `updated_by INT NULL REFERENCES users(id) ON DELETE SET NULL`
  - `updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()`
- **`backup_records`**:
  - `id UUID PRIMARY KEY`
  - `filename VARCHAR(255) UNIQUE NOT NULL` (strict safe pattern: `uspb-backup-YYYYMMDD-HHMMSS-<shortid>.uspb.enc`)
  - `trigger_type VARCHAR(32) NOT NULL` (`SCHEDULED`, `MANUAL`, `PRE_RESTORE`, `PRE_DEPLOY`, `UPLOADED`)
  - `status VARCHAR(32) NOT NULL` (`RUNNING`, `VERIFIED`, `FAILED`, `RESTORED`)
  - `encrypted BOOLEAN NOT NULL DEFAULT TRUE`
  - `key_fingerprint VARCHAR(32) NOT NULL DEFAULT ''` (first 12 hex chars of SHA-256 of derived key — never reveals the key!)
  - `plain_size_bytes BIGINT NOT NULL DEFAULT 0`
  - `enc_size_bytes BIGINT NOT NULL DEFAULT 0`
  - `plain_sha256 CHAR(64) NOT NULL DEFAULT ''`
  - `enc_sha256 CHAR(64) NOT NULL DEFAULT ''`
  - `includes_files BOOLEAN NOT NULL DEFAULT FALSE`
  - `pg_version VARCHAR(64) NOT NULL DEFAULT ''`
  - `schema_table_count INT NOT NULL DEFAULT 0`
  - `local_present BOOLEAN NOT NULL DEFAULT TRUE`
  - `offsite_status VARCHAR(32) NOT NULL DEFAULT 'DISABLED'` (`DISABLED`, `PENDING`, `SYNCED`, `FAILED`, `DELETED`)
  - `offsite_key VARCHAR(512) NOT NULL DEFAULT ''`
  - `offsite_attempts INT NOT NULL DEFAULT 0`
  - `last_error TEXT NOT NULL DEFAULT ''`
  - `verified_at TIMESTAMPTZ NULL`
  - `created_by INT NULL REFERENCES users(id) ON DELETE SET NULL`
  - `created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()`
  - `completed_at TIMESTAMPTZ NULL`
  - `deleted_at TIMESTAMPTZ NULL`
- **RLS:** Both tables enable and `FORCE ROW LEVEL SECURITY`, allowing access only when `current_setting('app.current_role', true) = 'ADMIN'` (used both by Admin API calls and internal scheduled backup jobs via `database.RLSContext{Role: auth.RoleAdmin}`).

### 6.3 Archive Format, Encryption & Sidecar Metadata
- **Dump execution:** `exec.CommandContext` with argument slice (no shell interpolation). `PGPASSWORD` passed via child process `Env`, never on CLI.
  - Default command: `pg_dump -Fc --no-owner --no-acl -h <host> -p <port> -U <backup_user> <dbname> -f <tmp.dump>`
  - Immediate verification: `pg_restore --list <tmp.dump>` checks archive structure and counts tables/data entries before encryption.
  - Plaintext SHA-256 computed while streaming into the encryptor.
- **Optional extra file directories (`BACKUP_EXTRA_DIRS`):** Comma-separated list of future upload dirs (e.g. `envcert` attachments). When configured and non-empty, packs `db.dump` + `files.tar.gz` into a single uncompressed tar stream before encryption; when empty, encrypts `db.dump` directly (zero overhead, clearly recorded by `includes_files`).
- **Chunked AES-256-GCM encryption** (constant low memory on cheap 2 GB VPS):
  - Header: magic bytes `USPBENC1`, version `1`, chunk size (`1 MiB`), key fingerprint (12 bytes), base nonce prefix.
  - Each chunk gets a deterministic incremented 12-byte GCM nonce (`prefix || uint32_be(chunkIndex)`) and authenticates header + chunk index + is-final-chunk flag as AAD (prevents chunk reordering, truncation, or replay!).
  - Key from `BACKUP_ENCRYPTION_KEY` (64 hex chars = 32 bytes). Separate from `JWT_SECRET` and DB passwords.
  - Atomic finalize: writes to `.tmp`, calls `Sync()`, closes, renames to final `.uspb.enc` (`0600`) inside `BACKUP_LOCAL_DIR` (`0700`). Deletes temp plaintext immediately via `defer os.Remove(...)`.
- **Sidecar metadata file (`<filename>.meta.json`):** Stores non-secret manifest (ID, timestamp, trigger type, checksums, key fingerprint, table count, PG version, `schema_version` / applied migration filenames, off-site key). Purpose:
  1. After a **DB restore** reverts `backup_records` to an older point in time, the backend automatically reconciles `backup_records` from `.meta.json` sidecars on disk so no newer or `PRE_RESTORE` backup disappears from the Admin UI!
  2. Enables clean schema-compatibility checks before restoring and disaster-recovery indexing on a brand-new server.

### 6.4 Free Off-Site Storage (Append-Only S3-Compatible via Go Stdlib SigV4)
- Zero external heavy SDK dependencies: compact pure-Go AWS SigV4 client (`internal/modules/backups/s3client.go`) using `net/http`, `crypto/hmac`, `crypto/sha256` supporting `PUT`, `GET`, and `HEAD` (**no `DELETE` calls or delete credentials required!**).
- **Append-only security model (per user decision #2):**
  - The Cloudflare R2 API token given to the VPS grants **Object Read & Write ONLY** (no delete permission). Even if the VPS or an Admin account is compromised, online recovery points cannot be wiped!
  - Automatic expiry/deletion of old online backups is handled **by Cloudflare R2's built-in free Object Lifecycle Rule** (documented in `BACKUP_AND_RECOVERY_GUIDE.md`, e.g. delete objects in `uspb-backups/` after 180 days — easily fits inside the 10 GB free tier for a small council DB).
  - Works out of the box with **Cloudflare R2 Free (10 GB, $0 egress)**, **Backblaze B2 Free (10 GB)**, AWS S3, and local MinIO for testing.
- Config env vars: `OFFSITE_S3_ENDPOINT`, `OFFSITE_S3_REGION` (`auto` for R2), `OFFSITE_S3_BUCKET`, `OFFSITE_S3_ACCESS_KEY_ID`, `OFFSITE_S3_SECRET_ACCESS_KEY`, `OFFSITE_S3_PREFIX` (default `uspb-backups/`).
- **Resilience to network outages:** Backup succeeds locally first (`VERIFIED`), sets `offsite_status = PENDING` if off-site enabled, and uploads asynchronously (or in background retry ticker every 15 min with exponential backoff). Also uploads the `.meta.json` sidecar alongside `.uspb.enc`.
- Secrets are **never** returned in API responses (API returns only `configured`, `endpoint_host`, `bucket`, `prefix`).

### 6.5 Scheduling, Concurrency & Smart Retention Auto-Delete
- Reuses `robfig/cron/v3` inside `JobRunner` (configured with `cron.WithLocation(colomboLoc)` for `Asia/Colombo`, UTC+05:30).
- Dynamically reloads the backup cron entry whenever Admin updates `backup_settings` (no server restart needed!).
- Background retry/health ticker every 15 minutes:
  1. Retries `PENDING`/`FAILED` off-site uploads (up to retry backoff cap, alerts Admin after 3 consecutive failures).
  2. Evaluates health warnings (stale backup > `alert_stale_hours`, disk > 80%, failed backup) and sends throttled alert email/webhook (at most once per 6 hours per alert key).
- **Concurrency protection:** In-process `sync.Mutex` + PostgreSQL session advisory lock (`pg_try_advisory_lock(88421001)`) ensures manual clicks, scheduled cron runs, and restores never collide. Overlapping attempts return `409 Conflict` with a plain-English message ("A backup or restore is already running. Please wait a minute.").
- **Retention auto-delete (GFS — Grandfather-Father-Son):**
  - Evaluated after every successful scheduled backup (and via manual "Run Cleanup" button).
  - Keeps:
    - Latest `daily_keep` daily verified backups (1 per calendar day in `Asia/Colombo`).
    - Latest `weekly_keep` weekly verified backups (1 per ISO week).
    - Latest `monthly_keep` monthly verified backups (1 per calendar month).
    - Any `PRE_RESTORE` backup created within the last 7 days.
  - **Hard Safety Floor (applies to BOTH auto-delete and manual delete):** Never deletes a local backup if total remaining `VERIFIED` local backups would drop below `min_keep` (default `5` for auto-delete; `1` hard floor for manual delete, with clear warning below `min_keep`). Never deletes a `RUNNING` backup.
  - **Manual delete (`DELETE /api/v1/admin/backups/:id`):** Requires Admin **current password re-verification**, CSRF, rate limit, removes **local copy only** (`.uspb.enc` + `.meta.json`), sets `local_present = false` (or `deleted_at = NOW()` if never synced off-site), writes `BACKUP_DELETED` to `audit_logs`. UI clearly states: *"Removes local server copy only. Online copy (if synced) expires automatically via the Cloudflare R2 lifecycle rule."*
  - **Auto-delete:** Removes local `.uspb.enc` + `.meta.json` only (`local_present = false` / `deleted_at = NOW()` when not synced) and logs `BACKUP_DELETED`. Online copies in R2 expire automatically via the bucket Lifecycle Rule (append-only model).

### 6.6 Restore & Verification Workflows
- **Verify Backup (`POST /api/v1/admin/backups/:id/verify`):**
  - Streams `.uspb.enc` (downloads from off-site into temp file if `local_present == false`), verifies `enc_sha256`, decrypts & verifies every GCM chunk tag, verifies `plain_sha256`, runs `pg_restore --list`. Updates `verified_at` and logs `BACKUP_VERIFIED`. Does not touch live data.
- **Upload Backup File (`POST /api/v1/admin/backups/upload`):**
  - Admin-only, size-capped (`BACKUP_MAX_UPLOAD_MB`, default `500`), validates magic header `USPBENC1` and decryptability with current key (or lets Admin see clear wrong-key error), saves atomically + writes `.meta.json` + inserts `UPLOADED` / `VERIFIED` record so a PC copy can be restored directly in the UI!
- **One-Click Safe Restore (`POST /api/v1/admin/backups/:id/restore`):**
  - **Strict guardrails:**
    1. Admin JWT + CSRF + `ADMIN` role + rate limit.
    2. Current Admin password re-verification (`utils.CheckPasswordHash`).
    3. Confirmation string must equal exact `"RESTORE"` and `acknowledge_downtime: true`.
    4. **Schema compatibility check (builder-check call):** Compares snapshot `schema_version` / applied migrations from `.meta.json` against the migrations bundled inside the running backend image (`migrations/*.up.sql`).
       - If the snapshot is **newer** than the running binary → **reject cleanly** (explain that the portal must be upgraded first).
       - If the snapshot is **older** than the running binary (including pre-`000011` snapshots) → require the explicit checkbox notice *"Upgrade restored database to current schema"* and automatically run missing forward `.up.sql` migrations before releasing maintenance mode.
    5. Acquires backup/restore mutex + advisory lock, and **caches current `backup_settings` in memory** so restoring an older snapshot cannot silently disable schedules or alerts!
    6. Activates in-process **maintenance middleware** returning `503 Service Unavailable` (`"System is briefly restoring a backup. Please try again in a minute."`) for all non-status/non-health requests (exempting `/api/v1/health`, `/api/v1/ready`, and the active restore request itself).
    7. **Mandatory pre-restore safety snapshot:** Creates and verifies a `PRE_RESTORE` encrypted backup *before* touching live tables (also preserving all intervening `audit_logs` rows for forensics!). If that fails, aborts immediately without altering data!
    8. Decrypts target archive into temp file, verifies `plain_sha256` + `pg_restore --list`.
    9. Executes `pg_restore --clean --if-exists --single-transaction --no-owner --no-acl -h <host> -p <port> -U <restore_user> -d <dbname> <tmp.dump>` (re-opens/pings pool cleanly afterwards).
    10. If `includes_files == true` (`files.tar.gz` present), extracts uploaded files safely to a **timestamped staging folder** (`<BACKUP_LOCAL_DIR>/restored-files-<id>/`) with strict path-traversal & symlink rejection (never blindly overwrites/deletes live upload folders) and returns the staging path to Admin.
    11. Applies any missing forward `.up.sql` migrations (ensuring `000011_backups_system` exists), **re-applies cached live `backup_settings`**, reconciles `backup_records` from disk `.meta.json` sidecars (so the `PRE_RESTORE` backup and all existing files remain visible!), writes `BACKUP_RESTORED` to `audit_logs` (including `pre_restore_backup_id` and warning that intervening `audit_logs` live in that safety snapshot), disables maintenance mode, and notifies frontend that officers should sign in again.
    12. If `pg_restore` fails, `--single-transaction` rolls PostgreSQL back cleanly; maintenance mode lifts and error is logged + alerted + returned to Admin.
- **Download Safe Copy (`POST /api/v1/admin/backups/:id/download`):**
  - Uses `POST` (with CSRF + body `{ password, format: "encrypted" | "decrypted" }`) so passwords are never placed in query strings or browser history/logs.
  - Verifies Admin password, logs `BACKUP_DOWNLOADED` (including format), streams `Content-Disposition: attachment` with `X-Content-Type-Options: nosniff` and `Cache-Control: no-store`.
  - Default UI button is **Download Encrypted Copy (`.uspb.enc`)**. Decrypted download shows an extra warning confirming the file contains sensitive council data and should be kept secure.

### 6.7 Lightweight Monitoring, Email Alerts & Admin UI
- **Public probe endpoints (minimal info, no leaks):**
  - `GET /api/v1/health` — liveness (`status: operational`).
  - `GET /api/v1/ready` — readiness (`db.Ping()` + maintenance-mode check returns `503` during restore).
- **Admin system health endpoint (`GET /api/v1/admin/system/health`):**
  - DB ping latency, app uptime, Go runtime memory (`Alloc`, `Sys`), disk usage on `BACKUP_LOCAL_DIR` (total/used/free % — implemented cross-platform with build-tagged `disk_windows.go` and `disk_unix.go`!), last verified backup time & age, off-site status (`configured`, `pending_count`, `failed_count`), cron enabled/next run (`Asia/Colombo`), backup encryption key status (boolean + fingerprint only), `pg_dump`/`pg_restore` availability, structured `warnings[]` list (`CRITICAL` / `WARNING` / `INFO`).
- **Email alerts (`internal/modules/backups/notifier.go`):**
  - Pure-Go `net/smtp` (supports STARTTLS port 587 / TLS port 465 / plain localhost for dev testing) using `SMTP_HOST`, `SMTP_PORT`, `SMTP_USER`, `SMTP_PASSWORD`, `ALERT_EMAIL_FROM`, `ALERT_EMAIL_TO` (comma-separated).
  - Optional `ALERT_WEBHOOK_URL` (posts simple JSON payload `{ title, severity, message, timestamp }` for future Slack/Teams/Discord/WhatsApp bridges).
  - Test alert endpoint: `POST /api/v1/admin/backups/test-alert`.
- **In-Portal Admin Warning Banner (`DashboardShell`):**
  - Admin-only thin banner across dashboard pages fetched once on mount (lightweight call to `/api/v1/admin/system/health`) displaying **only** when a `CRITICAL` or `WARNING` alert exists (e.g., backup failed, backup > 26h old, disk > 80% full, encryption key missing, backup role unavailable). Links straight to `/admin/backups`. Zero clutter when everything is healthy!
- **Admin Page `/admin/backups` (plain-English, PHP/Joomla-era UX):**
  - Added under `"System & Access"` in `ADMIN_SERVICE_CONFIG` as **`Backups & Health`**.
  - 4 clear KPI cards: **Last Verified Backup**, **Online Copy (Off-Site)**, **Disk Space**, **Auto-Backup**.
  - Primary actions: **Create Backup Now**, **Run Cleanup**, **Upload Backup File**, **Test Alert Email** (in Settings).
  - **Backup History Table:** Date/Time (`Asia/Colombo`), Type (Automatic / Manual / Before Restore / Uploaded), Size, Integrity (Verified / Failed), Online Copy (Synced / Waiting / Local Only), Actions (**Verify**, **Download**, **Restore**, **Delete**).
  - **Schedule & Safety Settings Panel:** Plain-English controls for Auto-backup toggle, daily time picker (`Asia/Colombo` — builds cron expression cleanly behind the scenes so Admins don't need to know cron syntax!), Daily/Weekly/Monthly retention counts, Minimum Safety Floor, Email Alert toggle, plain-English Offline Recovery Key reminder box (with key fingerprint only, never the key).
  - **System Health Panel:** Simple green/amber/red checklist (Database Connection, Backup Tool, Encryption Key, Disk Space, Online Backup Storage, Email Alerts, Next Scheduled Backup).
  - Updates `/admin/audit-logs` action filter list with the new `BACKUP_*` audit actions.

### 6.8 Graceful Shutdown & Security Hardening (Backend)
- `main.go` adds `signal.NotifyContext` handling `SIGTERM` / `SIGINT`:
  1. Stops cron scheduler (waits briefly for active cron jobs).
  2. Calls `app.ShutdownWithTimeout(20 * time.Second)` so in-flight requests and active backup finalization finish cleanly during deployments.
- New env vars validated in `internal/config/config.go` (fail-closed validation for malformed `BACKUP_ENCRYPTION_KEY` length when set; warns clearly in dev when unset; **requires** valid 64-hex `BACKUP_ENCRYPTION_KEY` when `APP_ENV=production`!).
- Strict path traversal protection (`filepath.Base` + regex check `^uspb-backup-[0-9]{8}-[0-9]{6}-[a-f0-9]{8}\.uspb\.enc$`).
- Dedicated Fiber rate limiter on sensitive backup endpoints (`/create`, `/restore`, `/download`, `/upload`).

---

## 7. Phase 2 — Hosting, CI/CD, Security Hardening & Documentation

### 7.1 Containerization (`uspb_backend/Dockerfile`, `uspb_frontend/Dockerfile`, `docker-compose.prod.yml`)
- **Backend Dockerfile:** Multi-stage build (`golang:1.27-alpine` → `alpine:3.21` with `postgresql18-client` or matching `pg_dump`/`pg_restore`, `tzdata` for `Asia/Colombo`, `ca-certificates`), copies `migrations/*.up.sql` inside the image for post-restore forward schema upgrades, non-root user (`uspb`), `HEALTHCHECK` against `/api/v1/ready`.
- **Frontend Dockerfile:** Multi-stage Node 22/24 Alpine using Next.js `output: "standalone"` (added cleanly to `uspb_frontend/next.config.ts`), non-root user (`nextjs`), `NEXT_PUBLIC_API_BASE_URL=/api/v1` (same-origin through Caddy!).
- **`docker-compose.prod.yml`:**
  - Services: `postgres` (`postgres:18-alpine`, internal network only, tuned lightweight memory limits), `backend` (depends on healthy `postgres`), `frontend`, `caddy` (`caddy:2-alpine`, exposes `80`/`443` only).
  - Optional profile `monitoring`: `beszel` + `beszel-agent` (~30 MB RAM total, disabled by default to protect cheap VPS RAM).
  - Volumes: `pgdata`, `uspb_backups` (mounted into `backend`), `caddy_data`, `caddy_config`.
  - Log rotation on every container (`json-file`, `max-size: 10m`, `max-file: 3`).
  - `restart: unless-stopped` on every service.
- **`deploy/Caddyfile`:** Single domain routing (`/api/*` → `backend:8080`, `/*` → `frontend:3000`), automatic TLS, `Strict-Transport-Security`, `X-Content-Type-Options: nosniff`, `X-Frame-Options: DENY`, `Referrer-Policy: strict-origin-when-cross-origin`, `Permissions-Policy`, request body cap, gzip/zstd compression.
- **`deploy/.env.prod.example`:** Complete commented template covering DB, `uspb_backup`, JWT, `BACKUP_ENCRYPTION_KEY`, Cloudflare R2, SMTP, `DOMAIN`, `TZ=Asia/Colombo`.

### 7.2 GitHub Actions CI/CD (`.github/workflows/`)
- **`ci.yml`** (on every PR & push to `dev` or `master`):
  - **Backend job:** `gofmt -l`, `go vet ./...`, `go test -race ./...`, `go build ./...`, `govulncheck ./...`.
  - **Frontend job:** `npm ci`, `npm run lint`, `npx tsc --noEmit`, `npm run build`, `npm audit --audit-level=high`.
  - **Security job:** `gitleaks` secret scan.
  - **Docker build check:** verifies both Dockerfiles build cleanly on PRs (no push).
- **`deploy.yml`** (on push to `master` OR manual `workflow_dispatch` with optional `rollback_tag`):
  - Builds & pushes immutable **public** GHCR images `ghcr.io/<owner>/uspb-backend:<sha>` and `ghcr.io/<owner>/uspb-frontend:<sha>` (zero secrets inside images; 1-line repo variable `TARGET_ARCH` defaults to `linux/amd64` and switches cleanly to `linux/arm64` if Oracle Always Free ARM is chosen later — no slow multi-arch build waste! Native `ubuntu-24.04-arm` runner is available for free on public repos). If the repo is ever changed to private, document adding a read-only `read:packages` token on the VPS.
  - Because the repo is **public**, GitHub **Branch Protection** with required status checks from `ci.yml` can be enabled for free on `dev` and `master` (steps documented in `DEVELOPER_AND_MAINTENANCE_RUNBOOK.md`).
  - SSHs into VPS via restricted deploy key & calls `deploy/scripts/deploy.sh <tag>`.
- **`deploy/scripts/deploy.sh` & `deploy/scripts/migrate.sh`:**
  - **Greenfield first-deploy path:** If `.current_tag` does not exist / `backend` container is not yet running, skips `PRE_DEPLOY` backup cleanly, runs `bootstrap_db.sql` check + `migrate.sh` (creating `schema_migrations`), starts services, and writes `.current_tag`.
  - **Subsequent deploys:**
    1. Records `PREVIOUS_TAG` from `.current_tag`.
    2. Runs **pre-deploy encrypted backup** (via backend CLI flag or `docker compose exec backend ...` — aborts deploy if backup fails!).
    3. Pulls new images.
    4. Applies pending `.up.sql` migrations tracked in `schema_migrations` table (never runs `.down.sql` automatically; skips already-applied files; supports `--baseline` flag for existing dev/test DBs).
    5. Swaps `backend` and `frontend` with graceful shutdown.
    6. Polls `/api/v1/ready` and `/` for 60s.
    7. **Automatic rollback:** if either check fails, switches back to `PREVIOUS_TAG`, restarts containers, re-verifies health, prints logs, and fires email/webhook alert!
    8. Prunes old unused Docker images (`docker image prune -f`) after successful deploy so disk doesn't fill up!

### 7.3 VPS Hardening & Host Watchdog (`deploy/scripts/`)
- **`setup_vps.sh`** (idempotent Ubuntu 24.04 LTS setup):
  - Installs Docker + Compose plugin + `chrony` (`Asia/Colombo` timezone + NTP sync).
  - Creates 2 GB swap file if RAM ≤ 4 GB.
  - Creates non-root `deploy` user with SSH key only; disables root SSH login & password auth.
  - Configures `UFW` (allow 22, 80, 443; deny all else), `fail2ban` (SSH jail), `unattended-upgrades` (automatic OS security updates).
  - Optional `cloudflare_ufw_lock.sh` to restrict 80/443 strictly to Cloudflare IP ranges.
- **`health_watchdog.sh`** (host cron every 15 min, ~0 MB resting RAM):
  - Checks container health (`postgres`, `backend`, `frontend`, `caddy`), HTTP `/api/v1/ready`, disk usage > 80%, and newest `.uspb.enc` file age > 26h.
  - Sends throttled alert via SMTP (`curl smtps://` or `msmtp`/Python stdlib) or webhook even if the Go backend itself is dead!

### 7.4 Plain-English Documentation Suite (`documentation/`)
1. **`BACKUP_AND_RECOVERY_GUIDE.md`:** Plain-English explanation of what is backed up, why encryption + RLS role + offline key matter, how to use `/admin/backups`, how to store `BACKUP_ENCRYPTION_KEY` safely (password manager + sealed printed envelope), and **step-by-step Disaster Recovery** from a brand-new VPS + `.uspb.enc` + recovery key.
2. **`DEPLOYMENT_AND_HOSTING_GUIDE.md`:** Cost comparison table (Oracle Always Free $0, Hetzner/DO/Vultr ~$4–$6/mo, Sri Lanka KVM VPS options), step-by-step Cloudflare Free + R2 Free setup, GitHub Secrets checklist, first-time VPS launch, UptimeRobot/Better Stack Free setup, optional Beszel setup, monthly/quarterly maintenance checklist.
3. **`DEVELOPER_AND_MAINTENANCE_RUNBOOK.md`:** Branching workflow (`feature → dev → master`), how CI stops broken merges, expand-and-contract migration rules for ongoing teammate PRs, adding future file upload folders to `BACKUP_EXTRA_DIRS`, manual rollback & hotfix guide, Council ownership & handover checklist.
4. Updates to `README.md`, `documentation/README.md`, `documentation/ARCHITECTURE_AND_SECURITY.md`, `documentation/DATABASE_ERD.md`, `documentation/TESTING_AND_CHANGELOG.md`.

---

## 8. What's Left to the Builder
- Exact Go struct/method naming and file layout inside `uspb_backend/internal/modules/backups/`.
- Exact CLI helper flag/subcommand (e.g. `cmd/backup_cli` or `--run-backup` flag on server binary) used by `deploy.sh` for pre-deploy backups.
- Cross-platform disk-usage helper implementation (`syscall.Statfs` on Unix, `GetDiskFreeSpaceExW` on Windows).
- Exact visual spacing and modal layout of `/admin/backups` matching the existing USPB maroon theme and reusable components.
- Exact `migrate.sh` tracking table bootstrap (`schema_migrations` — handle already-migrated databases safely by providing a `--baseline` option).
- Exact unit/integration test cases (including mock S3 HTTP server, tampered GCM chunk rejection, wrong key error, safety-floor retention test, concurrent lock test, RLS row-count dump test, and graceful shutdown test).

---

## 9. Verification Plan
1. **Automated Tests:** `go test -race ./internal/modules/backups/... ./internal/config/... ./internal/modules/auth/...`, `go vet ./...`, `go build ./...`, `npm run lint`, `npx tsc --noEmit`, `npm run build`.
2. **Real PostgreSQL 18 Backup/Restore Verification (local):**
   - Run `setup_backup_role.sql` on local PostgreSQL.
   - Verify `pg_dump` with `uspb_backup` exports **all rows** of RLS-protected `users` and `audit_logs` (while verifying `uspb_app` without RLS context sees 0!).
   - Verify encrypted archive round-trip, wrong-key failure, tampered-byte rejection, `pg_restore --list`, safety-floor pruning, and sidecar reconciliation after restoring an older snapshot.
   - Verify mock S3 SigV4 (`PUT`/`GET`/`HEAD` only — assert no `DELETE` is ever sent!) upload/download + offline `PENDING` → retry `SYNCED`.
   - Verify manual delete enforces password re-auth and `min_keep` safety floor, leaving off-site metadata intact.
   - Verify `garbagefee` fails closed when `APP_ENV=production` with DB unavailable (unit test).
   - Verify restore preserves live `backup_settings`, checks schema compatibility, and records `pre_restore_backup_id` in `BACKUP_RESTORED` audit log.
3. **Live Browser Verification (`http://localhost:3000`):**
   - Log in as `uc_admin` → navigate to `/admin/backups`.
   - Inspect status cards, health panel, warning banner behavior.
   - Create manual backup → verify → download encrypted copy → change schedule/retention settings → run cleanup → restore backup with password re-auth + `RESTORE` confirmation → confirm audit log entries in `/admin/audit-logs`.
4. **Phase 2 Validation:**
   - Validate YAML syntax of `.github/workflows/*.yml`, `docker-compose.prod.yml` (`docker compose config`), Caddyfile syntax (via container if Docker daemon running), and shell script syntax (`bash -n` if available).
