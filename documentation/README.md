# Urban Services Portal Balangoda (USPB) — Project Documentation

Welcome to the central engineering, security, and operational documentation for the **Balangoda Urban Council — Health Division Information Management System (USPB)**.

---

## Documentation Index

| Document | Scope & Purpose |
| :--- | :--- |
| **[Architecture & Security](./ARCHITECTURE_AND_SECURITY.md)** | System architecture, auth flow (HttpOnly cookies + CSRF + refresh rotation), PostgreSQL RLS, and RBAC route matrix. |
| **[Database ERD](./DATABASE_ERD.md)** | Entity-Relationship diagrams covering identity, school rewards, and backup tables across migrations `000001`–`000011`. |
| **[School Waste Rewards System](./SCHOOL_REWARDS_SYSTEM.md)** | 3R Sampath Kendraya workflow, shared `point_transactions` ledger, 1,000-pt = Rs. 1,000 payouts, class management, and automatic badge sync. |
| **[Backup & Recovery Guide](./BACKUP_AND_RECOVERY_GUIDE.md)** | Plain-English guide to encrypted backups, `uspb_backup` (`BYPASSRLS`), append-only Cloudflare R2, `/admin/backups`, and bare-metal disaster recovery. |
| **[Deployment & Hosting Guide](./DEPLOYMENT_AND_HOSTING_GUIDE.md)** | Low-cost VPS comparison, Cloudflare Free + R2 setup, GitHub Secrets, greenfield launch, uptime monitoring, and maintenance checklist. |
| **[Developer & Maintenance Runbook](./DEVELOPER_AND_MAINTENANCE_RUNBOOK.md)** | Branching & free branch protection, expand-and-contract migrations, rollbacks, hotfixes, known repo notes, and council handover checklist. |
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
| **Backups, CI/CD & Ops** | Admin-managed encrypted backups (`/admin/backups`), append-only R2 sync, health banner, Docker Compose + Caddy, GitHub Actions CI/CD with auto-rollback, VPS hardening & watchdog scripts. | **Completed (live-verified; pending `uspb_backup` superuser provisioning for real dump/restore)** |
