# Testing Summary, ADRs & Changelog

## 1. Automated Verification Status

### Backend (`uspb_backend`)
- `go test ./internal/config/... ./internal/middleware/... ./internal/modules/auth/... ./internal/modules/schoolrewards/...` — **PASS**
- `go build ./...` — **PASS**
- **Covered Suites:**
  - `config`: Fail-fast environment validation and origin parsing.
  - `middleware`: JWT signature validation, RBAC role guards, and Double-Submit CSRF checks.
  - `auth`: Password hashing, login lockout, session creation/revocation, and refresh token rotation.
  - `schoolrewards`: Waste category rate validation, badge milestone threshold evaluation & auto-sync, 1,000-point redemption block rules, and atomic points ledger concurrency/idempotency tests.

### Frontend (`uspb_frontend`)
- `npm run build` (Next.js 16.4.6 + Turbopack) — **PASS** (includes public portal, auth pages, admin, garbage fees, environmental certificates, school rewards, teacher workspace, financial reports, 404, and government compliance pages).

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

---

## 3. Changelog (Recent Milestones)

- **Nov 28, 2026:**
  - Added custom `404` page (`not-found.tsx`) and real-world municipal public pages: `/faq`, `/rti` (RTI Act No. 12 of 2016 & Citizen Charter), `/privacy-policy`, `/terms`, and `/accessibility`.
  - Updated `documentation/` (`SCHOOL_REWARDS_SYSTEM.md`, `ARCHITECTURE_AND_SECURITY.md`, `DATABASE_ERD.md`, `TESTING_AND_CHANGELOG.md`, `README.md`) and root `README.md`.
- **Nov 27, 2026:**
  - Merged School Waste Rewards (3R Sampath Kendraya) into `dev` (PR #11) and `master` (PR #12).
  - Added `school_classes` CRUD (`/school-rewards/classes`), automatic student badge syncing (`/school-rewards/student-badges`), individual student payout entry, separated Admin module navigation, sticky sidebar layout, and landing-page serif font restoration.
- **Nov 15–26, 2026:**
  - Completed Auth & Security hardening (`uspb_app` RLS, HttpOnly cookies + CSRF, lockout), Admin staff/school/audit management, and Next.js 16 Turbopack instant-navigation compatibility fixes.
