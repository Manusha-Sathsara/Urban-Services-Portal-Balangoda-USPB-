# Urban Services Portal Balangoda (USPB) — Backend

Modular Monolith backend built with **Go (Fiber v2 + sqlx + PostgreSQL 18)** for Balangoda Urban Council municipal digital services.

## Architecture Overview

- `cmd/server/main.go` — Fiber server bootstrap, JWT/CSRF/RBAC middleware, cron jobs, backups scheduler.
- `internal/middleware/jwt.go` — HS256 JWT validation (exp required), `HttpOnly` cookie or Bearer auth, `auth_source`-aware CSRF double-submit check.
- `internal/modules/auth/` — Auth, sessions, staff management, RBAC, audit logs.
- `internal/modules/garbagefee/` — Garbage Collection Fee Management (RLS-enforced, server-side gazetted tariffs, atomic sequential numbering via `garbage_fee_sequences`, `Idempotency-Key`, append-only payment reversals, `audit_logs`).
- `internal/modules/schoolrewards/` — School Waste Rewards (`schools`, `categories`, `badges`, `school-rewards` ledger).
- `internal/modules/envcert/` — Environmental Certificate Management.
- `internal/modules/backups/` — Encrypted chunked backups, append-only off-site sync, safe restore, health checks.

## Migrations

> **Important:** The repository uses custom filename-sorted migration tracking (`deploy/scripts/migrate.sh` and `internal/modules/backups/migrator.go`) rather than numeric-only `golang-migrate`, because two early migrations share the `000002_` prefix (`000002_auth_security_and_rls` and `000002_garbage_fee_schema`). **Do not renumber existing migrations.** CI enforces unique prefixes for all new migrations (`>= 000012`).

Key Garbage Fee migrations:
- `000002_garbage_fee_schema.up.sql` — Base `businesses` and `garbage_fee_payments` tables (no demo seed rows; use `scripts/seed_garbage_fee_dev.sql` for local dev only).
- `000012_garbage_fee_hardening.up.sql` — Dedicated `garbage_fee_categories` (35 gazetted categories), `garbage_fee_sequences`, `ON DELETE RESTRICT`, `DATE`/`TIMESTAMPTZ`, `CHECK` constraints, partial unique indexes (receipts, idempotency, active year), reversal columns, `FORCE ROW LEVEL SECURITY` (`ADMIN`, `FEE_OFFICER`), and explicit `GRANT`s to `uspb_app` and `uspb_backup`.

## Garbage Fee API (`/api/v1/garbage-fees`)

Protected by `JWTMiddleware` + `CSRFMiddleware` + `RequireRoles("FEE_OFFICER", "ADMIN")`.

| Method | Endpoint | Access | Notes |
| --- | --- | --- | --- |
| `GET` | `/dashboard?year=YYYY&page=1&limit=50` | `FEE_OFFICER`, `ADMIN` | SQL-aggregated KPIs + paginated records |
| `GET` | `/annual?year=YYYY&page=1&limit=200` | `FEE_OFFICER`, `ADMIN` | Annual standing & printable report source |
| `GET` | `/categories` | `FEE_OFFICER`, `ADMIN` | 35 gazetted categories from `garbage_fee_categories` |
| `GET` | `/next-reg-no?year=YYYY` | `FEE_OFFICER`, `ADMIN` | Read-only preview (actual ID assigned atomically on insert) |
| `GET` | `/next-receipt-no?year=YYYY` | `FEE_OFFICER`, `ADMIN` | Read-only preview (actual receipt assigned atomically on insert) |
| `GET`/`POST` | `/businesses` | `FEE_OFFICER`, `ADMIN` | Server enforces fixed tariffs (override requires `ADMIN` + reason) |
| `GET`/`PUT` | `/businesses/:id` | `FEE_OFFICER`, `ADMIN` | Syncs unpaid assessments; paid receipts remain immutable |
| `PATCH` | `/businesses/:id/status` | `FEE_OFFICER`, `ADMIN` | Toggle `active` / `inactive` (`DELETE` disabled: `405`) |
| `GET`/`POST` | `/payments` | `FEE_OFFICER`, `ADMIN` | `409 Conflict` on duplicate active `(business_id, fee_year)`; supports `Idempotency-Key` |
| `GET`/`PUT` | `/payments/:id` | `FEE_OFFICER`, `ADMIN` | Settled amounts/receipts immutable; cannot revert `paid -> unpaid` via `PUT` |
| `POST` | `/payments/:id/reverse` | `ADMIN` only | Append-only reversal (mandatory `reason`, preserves original receipt) |
| `DELETE` | `/businesses/:id`, `/payments/:id` | Disabled (`405`) | Use status toggle or reversal |

## Configuration & Running

- Set `DB_USER=uspb_app` (never `postgres` in production), `DB_SSLMODE=require` in production, strong `JWT_SECRET` (32+ chars), and `BACKUP_ENCRYPTION_KEY` (64 hex chars in production).
- In `APP_ENV=production`, the server **fails fast** if PostgreSQL is unreachable or migrations are missing (no runtime DDL, no in-memory fallback).
- In `APP_ENV=development` or `test`, `garbagefee.NewRepositoryWithEnv(nil, "development")` uses an in-memory store for unit tests.

```bash
cd uspb_backend
go test -race ./...
go build ./...
```
