# Urban Services Portal Balangoda (USPB) — Backend

Modular Monolith backend built with **Go (Fiber v2 + sqlx + PostgreSQL)** for Balangoda Urban Council municipal digital services.

---

## 🏗️ Architecture & Folder Structure

```text
uspb_backend/
├── cmd/
│   └── server/
│       └── main.go                  # Fiber server initialization & route mounting
├── internal/
│   ├── middleware/                  # jwt.go, rbac.go
│   ├── modules/
│   │   ├── garbagefee/              # Garbage Collection Fee Management Module
│   │   │   ├── model.go             # Domain structs, DTOs, and request/response models
│   │   │   ├── categories.go        # 35 official gazetted categories & tariff rates
│   │   │   ├── repository.go        # PostgreSQL (sqlx) + Resilient in-memory fallback
│   │   │   ├── service.go           # Core business logic, sequential numbering, assessments
│   │   │   └── handler.go           # Fiber REST HTTP route handlers
│   │   ├── envcert/                 # Environmental Certificate Management
│   │   └── schoolrewards/           # School Garbage Collection & Rewards
│   └── jobs/
│       └── monthly_cron.go          # Scheduled background recurring jobs
├── pkg/
│   ├── database/                    # PostgreSQL connection pool (sqlx + pgx)
│   └── utils/                       # API response envelopes & hashing utilities
├── migrations/
│   ├── 000001_init_schema.up.sql    # Users & Roles schema
│   ├── 000001_init_schema.down.sql
│   ├── 000002_garbage_fee_schema.up.sql   # Businesses & Garbage fee payments schema + seeds
│   └── 000002_garbage_fee_schema.down.sql
├── .env.example
├── .env                             # Environment configuration
├── go.mod
└── go.sum
```

---

## 🚀 Getting Started

### 1. Prerequisites
- **Go 1.21+** (Download from [golang.org/dl](https://golang.org/dl/))
- **PostgreSQL 14+** (Optional — the server includes an automatic in-memory fallback with initial Balangoda data if PostgreSQL is not active)

### 2. Configuration
Copy `.env.example` to `.env` (already created):
```env
PORT=8080
DB_HOST=localhost
DB_PORT=5432
DB_USER=postgres
DB_PASSWORD=your_password
DB_NAME=uspb_db
DB_SSLMODE=disable
JWT_SECRET=super_secret_key_change_in_production
```

### 3. Run Server
```bash
cd uspb_backend
go run cmd/server/main.go
```
The server will start listening on `http://localhost:8080`.

---

## 📡 Garbage Fee Management Endpoints

Base path: `/api/v1/garbage-fees`

| Method | Endpoint | Description |
|---|---|---|
| `GET` | `/dashboard?year=2026` | Top-level KPIs, collection summary, and payment records for the year |
| `GET` | `/annual?year=2026` | Annual payment assessment records and report data |
| `GET` | `/categories` | 35 official Balangoda Urban Council gazetted business categories & tariff rates |
| `GET` | `/next-reg-no?year=2026` | Generates next sequential registration number (`BAL-BUS-2026-XXX`) |
| `GET` | `/next-receipt-no?year=2026` | Generates next sequential receipt number (`REC-2026-XXXX`) |
| `GET` | `/businesses` | List registered businesses (supports `search`, `status`, `type`, `page`, `limit`) |
| `GET` | `/businesses/:id` | Get single business profile by ID or registration number |
| `POST` | `/businesses` | Register a new business with automated category pricing & initial fee assessment |
| `PUT` | `/businesses/:id` | Update business profile details |
| `PATCH` | `/businesses/:id/status` | Toggle business status between `active` and `inactive` |
| `DELETE` | `/businesses/:id` | Remove business registration |
| `GET` | `/payments` | List payment records (supports `year`, `search`, `status`, `type`, `businessId`) |
| `GET` | `/payments/:id` | Get specific payment record details |
| `POST` | `/payments` | Record new fee payment (generates receipt number if paid) |
| `PUT` | `/payments/:id` | Update fee payment or mark as paid |
| `DELETE` | `/payments/:id` | Delete payment record |

---

## 💾 Resilient Storage Architecture
- **PostgreSQL Mode**: If `DB_HOST` is accessible, `repository.go` connects via `sqlx`, verifies/creates tables automatically, and persists all business and payment records.
- **Standalone / Dev Mode**: If PostgreSQL is temporarily offline or not configured, the backend automatically uses its thread-safe in-memory store preloaded with official Balangoda sample records across 2024–2026, so all endpoints remain 100% operational.
