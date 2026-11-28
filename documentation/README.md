# Urban Services Portal Balangoda (USPB) — Project Documentation

Welcome to the central engineering, security, and operational documentation for the **Balangoda Urban Council — Health Division Information Management System (USPB)**.

---

## Documentation Index

| Document | Scope & Purpose |
| :--- | :--- |
| **[Architecture & Security](./ARCHITECTURE_AND_SECURITY.md)** | System architecture, auth flow (HttpOnly cookies + CSRF + refresh rotation), PostgreSQL RLS, and RBAC route matrix. |
| **[Database ERD](./DATABASE_ERD.md)** | Entity-Relationship diagrams covering all 16 tables across migrations `000001`–`000009`. |
| **[School Waste Rewards System](./SCHOOL_REWARDS_SYSTEM.md)** | 3R Sampath Kendraya workflow, shared `point_transactions` ledger, 1,000-pt = Rs. 1,000 payouts, class management, and automatic badge sync. |
| **[Testing & Changelog](./TESTING_AND_CHANGELOG.md)** | Backend & frontend test coverage, architectural decision records (ADRs), and chronological bug-fix & release log. |

---

## System Modules & Delivery Status

| Module | Description | Status |
| :--- | :--- | :--- |
| **Public Portal & Governance** | Official municipal landing page, Ratepayer FAQ (`/faq`), RTI & Citizen Charter (`/rti`), Privacy Policy, Terms, Accessibility, and custom 404 page. | **Completed** |
| **Auth, Security & Admin** | Cookie-based JWT + CSRF, brute-force lockout, server-side sessions, PostgreSQL RLS (`uspb_app`), Staff & School provisioning, Audit Logs, and System Settings. | **Completed** |
| **Garbage Fee Management** | Commercial business ledger, annual billing cycles, and municipal fee receipts. | **Completed** |
| **Environmental Certificates** | PHI site inspection workflows, license applications, and renewal tracking. | **Completed** |
| **School Waste Rewards (3R)** | School & class management, student points ledger (`SELECT ... FOR UPDATE`), 1,000-pt cash payouts, official waste category rates, auto-awarded badges, and financial reports. | **Completed** |
