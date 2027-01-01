# Environmental Certificate Management Module (`envcert`)

Handles business Environmental Protection License / Environmental Certificate intake, inspection workflows, Sinhala print fields, automated expiry tracking, append-only renewal history, and audit logging.

## Security & Database Controls
- Migration: `uspb_backend/migrations/000014_env_cert_hardening.{up,down}.sql`
- PostgreSQL `FORCE ROW LEVEL SECURITY` on `env_cert_businesses`, `env_cert_renewals`, and `env_cert_sequences` (restricted to `ADMIN` and `ENV_OFFICER`).
- Least-privilege grants: `uspb_app` has no `DELETE` privilege on any table and no `UPDATE` privilege on `env_cert_renewals` (append-only history). `uspb_backup` has read-only `SELECT` access.
- Every query runs inside `database.WithRLS(...)`.
- Server-assigned `registration_no` (`ENV-BAL-YYYY-NNNN`), `status` (`PENDING` on create), `created_by`, `issued_date`, and `expiry_date`.
- Sinhala text fields (`*_si`, `special_conditions_si`) preserve Unicode `U+200D` ZWJ for conjunct shaping while stripping control, BiDi override, and extraneous zero-width characters.

## API Endpoints (`/api/v1/environmental-certs`)
All routes require `jwtMW`, `csrfMW`, and `RequireRoles(ENV_OFFICER, ADMIN)`.

| Method | Path | Description |
| :--- | :--- | :--- |
| `GET` | `/` | Paginated list (`page`, `limit`, `status`, `search`) + aggregate `stats` |
| `GET` | `/stats` | Aggregate KPI counts |
| `GET` | `/approved` | Paginated print queue of active approved certificates |
| `GET` | `/expiring-soon?days=90` | Expiring (`1..365` days) and expired certificates |
| `GET` | `/:id` | Single certificate details |
| `GET` | `/:id/renewals` | Append-only renewal history |
| `POST` | `/` | Create new application (supports `Idempotency-Key`, forces `PENDING`) |
| `PUT` | `/:id` | Update descriptive and Sinhala print fields (does not alter status) |
| `PATCH` | `/:id/status` | Strict workflow transitions (`PENDING -> UNDER_INSPECTION/REJECTED`, `UNDER_INSPECTION -> APPROVED/REJECTED`, `ADMIN`-only `REJECTED -> PENDING`) |
| `POST` | `/:id/renew` | Rate-limited transactional renewal (supports `Idempotency-Key`; expired or ≤ 90 days remaining) |
| `POST` | `/check-expiry` | Rate-limited manual expiry scan (also runs daily at `01:00 Asia/Colombo`) |
| `DELETE` | `/:id` | Disabled (`405 Method Not Allowed`) |
