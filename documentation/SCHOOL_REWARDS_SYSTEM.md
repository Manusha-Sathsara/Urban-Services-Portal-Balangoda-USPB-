# 3R Sampath Kendraya — School Waste Rewards System

**Module Owner:** Balangoda Urban Council Health Division  
**Database Migrations:** `000003_schools_table`, `000005_school_rewards_ledger`, `000006_create_waste_categories_tables`, `000007_create_badge_management_tables`, `000008_unify_schools_and_official_rates`, `000009_school_classes`

---

## 1. Overview

The **School Waste Rewards System** digitizes Balangoda Urban Council's **3R Sampath Kendraya** program. Participating schools collect segregated recyclable materials from students, award points based on Council-approved category rates, automatically grant environmental milestone badges, and disburse cash rewards in 1,000-point blocks.

---

## 2. Core Business Rules

### 2.1 Shared Points Ledger & Concurrency Safety
- Every point credit (`COLLECTION_CREDIT`), cash redemption (`REDEMPTION_DEBIT`), and manual adjustment (`ADJUSTMENT`) is recorded as an immutable row in `point_transactions`.
- Student balances (`total_earned_points`, `total_redeemed_points`, `available_points`) on `students` are updated atomically inside a PostgreSQL transaction using `SELECT ... FOR UPDATE` row-level locking on the student record.
- `available_points = total_earned_points - total_redeemed_points`.
- Duplicate collection or redemption submissions are rejected via `idempotency_key` (`UNIQUE` constraint).

### 2.2 Official Waste Categories & Point Rates
Waste category rates are stored in `garbage_categories` with full rate change auditing in `category_rate_history`:
- Teachers and officers select from active categories (`GET /api/v1/categories/active`).
- Points per item are computed from `weight_kg * points_per_kg_snapshot` at the time of collection, preserving historical accuracy even if rates change later.

### 2.3 Cash Redemption Rule (1,000 pts = Rs. 1,000)
- Students can redeem points once `available_points >= 1000`.
- Redemptions occur in integer blocks of **1,000 points** (`Rs. 1,000` per block).
- Any remainder below 1,000 points stays in the student's `available_points` balance for future redemptions.
- Individual student payouts are recorded in `reward_payouts` and debited in `point_transactions`.

### 2.4 Automatic Badge Awarding & Sync
- Milestone badges (`badge_definitions`, e.g., *Eco-Sprout* at 50 pts, *Waste Warrior* at 100 pts, *Recycling Champion* at 250 pts, *Green Ambassador* at 500 pts, *Balangoda Green Guardian* at 1,000 pts) are evaluated against a student's `total_earned_points`.
- Badges are **automatically awarded and synchronized** (`SyncAllStudentBadges` / `SyncStudentBadges`) whenever:
  - A collection is recorded,
  - A badge threshold is created, edited, toggled, or deleted, or
  - Student badge awards are queried via `GET /api/v1/school-rewards/student-badges`.
- Teachers have a read-only view of students and their earned badges; only `GARBAGE_SUPERVISOR` and `ADMIN` can create or modify badge definitions.

### 2.5 Class Management (`school_classes`)
- Teachers and supervisors can create and manage classes/grades (`GET`, `POST`, `PATCH /api/v1/school-rewards/classes`) scoped to a school, and assign students to structured classes (`class_id` / `grade_class`).

---

## 3. Role-Based Access & School Isolation

| Role | Default Route | Capabilities & Data Scope |
| :--- | :--- | :--- |
| **`TEACHER`** | `/schools/teacher` | Scoped strictly to their `assigned_school_id`. Can record collections (primary tab), issue individual student redemptions/payouts, manage classes & students, view earned student badges, and view school financial reports. |
| **`GARBAGE_SUPERVISOR`** | `/schools` | Cross-school oversight: manage schools, waste categories & rates, badge definitions & thresholds, and municipal-wide financial reports. |
| **`ADMIN`** | `/admin` | Full access to all modules via dedicated admin sections (Staff, Schools, Audit Logs, Settings) alongside Garbage Fees, Environmental Certificates, and School Waste Rewards. |

---

## 4. API Endpoints Summary

All endpoints are mounted under `/api/v1` and protected by `JWTMiddleware`, `CSRFMiddleware`, and `RequireRoles(TEACHER, GARBAGE_SUPERVISOR, ADMIN)`:

- **Schools:** `/api/v1/schools` (`GET`, `POST`, `PUT`, `PATCH`, `DELETE`)
- **Classes:** `/api/v1/school-rewards/classes` (`GET`, `POST`, `PATCH /:id`)
- **Students:** `/api/v1/school-rewards/students` (`GET`, `POST`, `PATCH /:id`)
- **Collections:** `/api/v1/school-rewards/collections` (`GET`, `POST`)
- **Redemptions & Payouts:** `/api/v1/school-rewards/payouts` (`GET`, `POST`)
- **Dashboard & Reports:** `/api/v1/school-rewards/dashboard` (`GET`)
- **Waste Categories:** `/api/v1/categories`, `/api/v1/categories/active`
- **Badges & Student Awards:** `/api/v1/badges`, `/api/v1/school-rewards/student-badges`
