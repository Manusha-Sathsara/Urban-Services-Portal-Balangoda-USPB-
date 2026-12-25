# System Architecture & Security Design

## 1. High-Level Architecture (Modular Monolith)

```mermaid
graph TB
    subgraph Edge ["Edge & Reverse Proxy (Production)"]
        CF["Cloudflare Free (DNS + WAF + DDoS + R2 Append-Only Storage)"]
        CADDY["Caddy 2 (Auto HTTPS, Security Headers, 510MiB Upload / 4MB API Cap)"]
    end

    subgraph Client ["Frontend (Next.js 16.4.6 Standalone &bull; Port 3000/3100)"]
        PUB["Public Portal (/, /faq, /rti, /privacy-policy, /terms, /accessibility, 404)"]
        UI["Authenticated Dashboards (/admin, /admin/backups, /schools, /schools/teacher, /garbage-fees, /environmental)"]
        AUTH_CTX["AuthContext + api (Cookie + CSRF)"]
    end

    subgraph Backend ["Backend (Go 1.27 + Fiber v2 &bull; Port 8080/4000)"]
        MW["CORS + Limiter + Maintenance + JWT + CSRF + RequireRoles"]
        MOD_AUTH["Auth & Admin Module"]
        MOD_GF["Garbage Fee Module (fail-closed in prod)"]
        MOD_ENV["Environmental Certs Module"]
        MOD_SR["School Rewards Module (Schools, Classes, Categories, Badges, Ledger)"]
        MOD_BK["Backups & Health Module (AES-256-GCM + SigV4 + SMTP/Webhook)"]
        CRON["Cron Jobs (Asia/Colombo Backup Schedule & Retry Ticker)"]
    end

    subgraph Data ["PostgreSQL 18 Database (FORCE RLS Enforced)"]
        DB[("PostgreSQL 18 (uspb_app + read-only BYPASSRLS uspb_backup)")]
        VOL[("uspb_backups Volume (/data/backups/*.uspb.enc + .meta.json)")]
    end

    CF --> CADDY
    CADDY --> PUB
    CADDY --> MW
    PUB --> UI
    UI --> AUTH_CTX
    AUTH_CTX -->|HttpOnly Cookies + X-CSRF-Token| MW
    MW --> MOD_AUTH
    MW --> MOD_GF
    MW --> MOD_ENV
    MW --> MOD_SR
    MW --> MOD_BK
    MOD_AUTH --> DB
    MOD_GF --> DB
    MOD_ENV --> DB
    MOD_SR --> DB
    MOD_BK --> DB
    MOD_BK --> VOL
    MOD_BK -.->|Append-Only PUT/GET/HEAD| CF
    CRON --> MOD_BK
```

---

## 2. Authentication & Session Lifecycle

```mermaid
sequenceDiagram
    actor User
    participant FE as Next.js Frontend
    participant API as Go Fiber API
    participant DB as PostgreSQL

    User->>FE: Submit credentials on /login
    FE->>API: POST /api/v1/auth/login
    API->>DB: Verify bcrypt hash & lockout window
    DB-->>API: User record + assigned_school_id
    API->>DB: Create session in auth_sessions
    API-->>FE: Set-Cookie: access_token, refresh_token (HttpOnly) + csrf_token
    FE->>API: Authenticated Mutation (X-CSRF-Token header)
    API->>API: Validate JWT + Double-Submit CSRF + Role
    API->>DB: SET LOCAL app.current_school_id (for TEACHER RLS)
    API-->>FE: JSON Response
```

---

## 3. Role-Based Access Control (RBAC) Matrix

| Role | Default Dashboard | Permitted Modules & Scope |
| :--- | :--- | :--- |
| **`ADMIN`** | `/admin` | Full system administration (`/admin/staff`, `/admin/schools`, `/admin/audit-logs`, `/admin/settings`) plus Garbage Fees, Environmental Certificates, and School Waste Rewards. |
| **`FEE_OFFICER`** | `/garbage-fees` | Commercial Garbage Fee registration, annual billing, and payment receipts. |
| **`ENV_OFFICER`** | `/environmental` | Environmental Protection Certificate applications and PHI inspections. |
| **`GARBAGE_SUPERVISOR`** | `/schools` | School registry, waste category rates (`/categories`), badge definitions (`/badges`), and municipal-wide financial reports (`/financial-reports`). |
| **`TEACHER`** | `/schools/teacher` | Single-school isolated workspace: Record Collection, Redemptions & Payouts, Earned Student Badges, Financial Reports, Student Management, and Class Management. |

---

## 4. Key Security Controls

1. **Database Least Privilege & RLS:** Runtime queries execute under the non-superuser `uspb_app` PostgreSQL role with Row-Level Security policies enforcing school isolation for `TEACHER` accounts.
2. **HttpOnly Cookie Auth + Double-Submit CSRF:** Tokens are never stored in `localStorage`. State-changing requests (`POST`, `PUT`, `PATCH`, `DELETE`) require matching `csrf_token` cookie and `X-CSRF-Token` header values.
3. **Refresh Token Rotation & Server-Side Revocation:** Refresh tokens rotate on use; logout and administrative suspension immediately revoke sessions in `auth_sessions`.
4. **Brute-Force Lockout & Rate Limiting:** IP-level Fiber rate limiting on `/api/v1/auth/login` combined with per-account failed-attempt tracking (`failed_login_attempts`, `locked_until`).
5. **Fail-Fast Configuration (`config.Load()`):** The backend validates required environment variables (`JWT_SECRET`, database credentials, allowed origins, `BACKUP_ENCRYPTION_KEY` length/hex and distinctness from `JWT_SECRET`/`DB_PASSWORD`/`BACKUP_DB_PASSWORD`) on startup and refuses to boot with insecure defaults. `garbagefee` also fails closed when `APP_ENV=production` and PostgreSQL is unavailable.
6. **Least-Privilege Backups & Encryption:** Dedicated read-only `uspb_backup` (`BYPASSRLS`) PostgreSQL role avoids silent empty dumps under `FORCE ROW LEVEL SECURITY`. Archives use chunked **AES-256-GCM** (`USPBENC1`), strict filename allowlisting, path-traversal/symlink rejection, password re-authentication for download/restore/delete, and append-only off-site S3 storage (zero `DELETE` API calls).
7. **Isolated Runtime Containers & Reverse Proxy:** Production Docker Compose exposes only Caddy (`80`/`443`), scopes `POSTGRES_SUPERUSER_PASSWORD` out of `backend`, runs non-root containers (`uspb`, `nextjs`), and enforces `HSTS`, `X-Content-Type-Options`, `X-Frame-Options`, `Referrer-Policy`, `Permissions-Policy`, and route-level body caps (`510MiB` upload, `4MB` other `/api/*`).
