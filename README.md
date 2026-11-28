# Urban Services Portal Balangoda (USPB)

The **Health Division Information Management System (USPB)** is a full-stack municipal platform built for **Balangoda Urban Council, Sri Lanka**. It digitizes commercial garbage fee collection, environmental protection certificates, and the **3R Sampath Kendraya** school waste rewards program.

---

## Core Modules

1. **Public Municipal Portal & Governance**
   - Public landing page (`/`), Ratepayer FAQ (`/faq`), Right to Information & Citizen Charter (`/rti`), Privacy Policy (`/privacy-policy`), Terms of Public Service (`/terms`), Accessibility Statement (`/accessibility`), and a custom 404 page.
2. **Authentication, Security & Administration**
   - HttpOnly cookie JWT + Double-Submit CSRF protection, refresh token rotation, brute-force account lockout, PostgreSQL Row-Level Security (`uspb_app`), and Admin dashboards (`/admin`) for staff, schools, audit logs, and settings.
3. **Garbage Fee Management (`/garbage-fees`)**
   - Commercial business registry, annual billing cycles, and municipal fee payment receipts.
4. **Environmental Certificates (`/environmental`)**
   - Public Health Inspector (PHI) site inspection tracking, certificate issuance, and renewals.
5. **School Waste Rewards — 3R Sampath Kendraya (`/schools`, `/schools/teacher`)**
   - School and class management (`school_classes`), official waste category rates (`/categories`), atomic points ledger (`SELECT ... FOR UPDATE`), 1,000-point = Rs. 1,000 individual student cash redemptions, automatic milestone badge awards (`/badges`), and financial reports (`/financial-reports`).

---

## Technology Stack

- **Frontend:** Next.js 16.4.6 (App Router + Turbopack), React 19, TypeScript, Tailwind CSS v4
- **Backend:** Go 1.24, Fiber v2, `lib/pq`
- **Database:** PostgreSQL 16 (16 tables across migrations `000001`–`000009` with RLS)

---

## Repository Structure

```text
Urban Services Portal Balangoda (USPB)/
├── documentation/                # Architecture, ERD, School Rewards, Testing & Changelog
├── uspb_backend/
│   ├── cmd/server/main.go        # API entrypoint (default port :4000)
│   ├── internal/                 # config, middleware, jobs, auth, garbagefee, envcert, schoolrewards
│   ├── migrations/               # SQL migrations 000001–000009 + bootstrap_db.sql
│   └── .env.example              # Environment variable template (never commit real secrets)
└── uspb_frontend/
    ├── src/app/                  # Next.js App Router pages (public, auth, dashboard, 404)
    ├── src/components/           # Landing, sidebar, and module UI components
    └── src/lib/                  # AuthContext & CSRF-aware apiFetch helper
```

---

## Quick Local Setup

### 1. Database & Migrations
Ensure PostgreSQL is running and apply migrations `000001` through `000009` from `uspb_backend/migrations/` (plus `bootstrap_db.sql` for the `uspb_app` runtime role).

### 2. Backend (`uspb_backend`)
```powershell
cd uspb_backend
Copy-Item .env.example .env
# Fill in local DB credentials and a strong JWT_SECRET in .env
go run ./cmd/server
```
Default local API URL: `http://localhost:4000/api/v1` (health check: `/api/v1/health`).

### 3. Frontend (`uspb_frontend`)
```powershell
cd uspb_frontend
npm install
npm run dev -- -p 3100
```
Default local UI URL: `http://localhost:3100`.

---

## Testing

```powershell
# Backend unit & integration tests
cd uspb_backend
go test ./internal/config/... ./internal/middleware/... ./internal/modules/auth/... ./internal/modules/schoolrewards/...
go build ./...

# Frontend production build check
cd ../uspb_frontend
npm run build
```

---

## Further Documentation

See the **[documentation/](./documentation/README.md)** folder for detailed guides:
- [Architecture & Security](./documentation/ARCHITECTURE_AND_SECURITY.md)
- [Database ERD](./documentation/DATABASE_ERD.md)
- [3R School Waste Rewards System](./documentation/SCHOOL_REWARDS_SYSTEM.md)
- [Testing Summary, ADRs & Changelog](./documentation/TESTING_AND_CHANGELOG.md)
