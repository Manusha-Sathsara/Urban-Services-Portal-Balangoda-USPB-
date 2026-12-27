# Testing Summary, ADRs & Changelog

## 1. Automated Verification Status

### Backend (`uspb_backend`)
- `go test -race ./internal/config/... ./internal/middleware/... ./internal/modules/garbagefee/... ./internal/modules/schoolrewards/... ./internal/modules/backups/...` — **PASS** (including live PostgreSQL 18.3 `TestPostgresRepository_TryAdvisoryLock` with `TEST_DATABASE_URL`).
- `go test ./...`, `go vet ./...`, `go build ./...` — **PASS**
  - *(Note: pre-existing `TestHandler_LoginMeLogoutFlow` in `internal/modules/auth/handler_test.go` can hit Fiber's 1000 ms default timeout under `-race` bcrypt cost 12 on Windows; passes cleanly under `go test ./...`.)*
- **Live PostgreSQL 18.3 & Browser Checks (Dec 27–28, 2026):**
  - Applied `000002_garbage_fee_schema.up.sql` and `000011_backups_system.up.sql` cleanly as `uspb_app`.
  - Confirmed RLS behavior live: `uspb_app` without RLS sees `0` rows; with `ADMIN` context sees `4` users / `56` audit logs / `1` backup setting; `pg_dump` as `uspb_app` fails with `ERROR: query would be affected by row-level security policy for table "audit_logs"` (proving `uspb_backup` is required).
  - Verified `--run-backup` fails fast in `<1s` with exit code `1` (no interactive stdin hang after adding `-w` / `--no-password`).
  - Browser check at `http://localhost:3000` (`uc_admin`): verified `AdminHealthBanner`, `/admin/backups` KPI cards, `Schedule & Safety Settings` persistence across reload (`14 -> 15 -> 14`), 7-item `System Health` panel, and `/admin/audit-logs` `BACKUP_*` filters + `BACKUP_SETTINGS_UPDATED` entries. Full live backup/restore round-trip awaits superuser execution of `setup_backup_role.sql`.
- **Covered Suites:**
  - `config`: Fail-fast validation, `BACKUP_ENCRYPTION_KEY` hex/fingerprint & secret-reuse checks, off-site/SMTP flags.
  - `middleware`: JWT signature validation, RBAC role guards, and Double-Submit CSRF checks.
  - `auth`: Password hashing, login lockout, session creation/revocation, and refresh token rotation.
  - `garbagefee`: Production fail-closed guard (`APP_ENV=production` rejects nil DB without RAM fallback).
  - `schoolrewards`: Waste category rate validation, badge milestone threshold evaluation & auto-sync, 1,000-point redemption block rules, and atomic points ledger concurrency/idempotency tests.
  - `backups`: Chunked AES-256-GCM encryption/tamper/truncation/wrong-key checks, zip-slip/symlink guards, append-only SigV4 signature vector (zero `DELETE`), SMTP plain-text refusal & webhook JSON alerts, GFS retention safety floor, off-site outage fallback, off-site-only restore sidecar/schema checks, FK retries, maintenance middleware, RBAC/rate-limit/POST-download handlers.

### Frontend (`uspb_frontend`)
- `npx tsc --noEmit` — **PASS**
- `npm run build` (Next.js 16.4.6 Turbopack, `output: "standalone"`) — **PASS** (31/31 pages including `/admin/backups`).
- Scoped ESLint on all Task 7 backup/banner/audit files — **PASS** (0 errors, 0 warnings; 21 pre-existing errors / 29 warnings remain in unrelated legacy files on `dev`).

### Infrastructure Static Validation
- `docker compose --env-file deploy/.env.prod.example -f docker-compose.prod.yml config --quiet` (default & `--profile monitoring`) — **PASS**
- `bash -n` on all 5 `deploy/scripts/*.sh` scripts + embedded Python `ast.parse` + behavioral diff tests (`cloudflare_ufw_lock.sh`, `migrate.sh`, `deploy.sh`) + zero-CRLF check — **PASS** (live Docker builds & VPS runtime checks pending Docker daemon / VPS launch).

---

## 2. Architectural Decision Records (ADRs)

1. **ADR-001 — Shared `point_transactions` Ledger with `SELECT ... FOR UPDATE`:**
   - All collections (`COLLECTION_CREDIT`) and cash redemptions (`REDEMPTION_DEBIT`) lock the student row inside a PostgreSQL transaction before computing `available_points` and appending an immutable ledger entry. `idempotency_key` prevents double-submissions.
2. **ADR-002 — Automatic Milestone Badge Synchronization:**
   - Badges are never manually assigned; `SyncAllStudentBadges` / `SyncStudentBadges` evaluates `total_earned_points` against active `badge_definitions` whenever collections are recorded or badge thresholds change.
3. **ADR-003 — Structured Class Management (`school_classes`):**
   - Classes are modeled as first-class school-scoped records (`000009_school_classes`) rather than free-text strings alone, keeping teacher rosters organized and filterable.
4. **ADR-004 — Dedicated Teacher Workspace (`/schools/teacher`):**
   - Teachers land directly on `/schools/teacher` with Record Collection prioritized first, individual student cash payout entry, read-only badge tracking, financial reports, and class/student management—isolated to `assigned_school_id`.
5. **ADR-005 — Append-Only Off-Site Backups & `uspb_backup` Role:**
   - Dedicated read-only `uspb_backup` (`BYPASSRLS`) prevents silent empty dumps under `FORCE ROW LEVEL SECURITY`. Chunked AES-256-GCM encryption (`USPBENC1`) protects local and online copies; Cloudflare R2 tokens grant Read/Write only (no `DELETE`) so online backups expire solely via bucket Lifecycle Rules.
6. **ADR-006 — Caddy + Lightweight Watchdog Instead of Nginx/Grafana:**
   - Single-domain Caddy 2 provides automatic HTTPS and kills production CORS headaches; external free uptime monitoring + built-in `/admin/backups` Health panel + `health_watchdog.sh` save ~1–2 GB RAM on low-cost VPS plans (with optional `--profile monitoring` Beszel).

---

## 3. Changelog (Recent Milestones)

- **Dec 3–25, 2026 (`feat/backup-cicd-ops`, awaiting live verification Task 11):**
  - Fixed PR #14 `main.go` integration bug, made `garbagefee` fail closed in `APP_ENV=production`, and added CORS/network error handling on `/login`.
  - Added `uspb_backup` role script, migration `000011_backups_system` (`FORCE ROW LEVEL SECURITY`), chunked AES-256-GCM backup engine, append-only S3 SigV4 client, SMTP/webhook notifier, GFS retention with safety floor, guarded restore with schema checks & `PRE_RESTORE` snapshots, `--run-backup` CLI mode, `/admin/backups` UI, and `AdminHealthBanner`.
  - Added Dockerfiles (`postgres:18-alpine` client parity, `STOPSIGNAL SIGTERM`, Next.js standalone), `docker-compose.prod.yml`, `deploy/Caddyfile`, GitHub Actions `ci.yml`/`deploy.yml` (auto-rollback), VPS hardening & watchdog scripts, and plain-English Backup/Hosting/Runbook guides.
- **Nov 28, 2026:**
  - Added custom `404` page (`not-found.tsx`) and real-world municipal public pages: `/faq`, `/rti` (RTI Act No. 12 of 2016 & Citizen Charter), `/privacy-policy`, `/terms`, and `/accessibility`.
  - Updated `documentation/` (`SCHOOL_REWARDS_SYSTEM.md`, `ARCHITECTURE_AND_SECURITY.md`, `DATABASE_ERD.md`, `TESTING_AND_CHANGELOG.md`, `README.md`) and root `README.md`.
- **Nov 27, 2026:**
  - Merged School Waste Rewards (3R Sampath Kendraya) into `dev` (PR #11) and `master` (PR #12).
  - Added `school_classes` CRUD (`/school-rewards/classes`), automatic student badge syncing (`/school-rewards/student-badges`), individual student payout entry, separated Admin module navigation, sticky sidebar layout, and landing-page serif font restoration.
- **Nov 15–26, 2026:**
  - Completed Auth & Security hardening (`uspb_app` RLS, HttpOnly cookies + CSRF, lockout), Admin staff/school/audit management, and Next.js 16 Turbopack instant-navigation compatibility fixes.
