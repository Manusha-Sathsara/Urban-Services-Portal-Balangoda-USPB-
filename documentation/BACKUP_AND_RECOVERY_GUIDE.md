# USPB Backup & Recovery Guide

This guide explains how Balangoda Urban Council's **Backups & Health** system works, why it is built the way it is, and how to recover the entire portal if a computer or server fails. It is written in plain English for council administrators and new team members.

---

## 1. What Gets Backed Up (and Why It Works Safely)

Every backup captures a complete snapshot of the PostgreSQL database (`uspb_auth_db`):
- Staff accounts, roles, sessions, and audit logs (`users`, `auth_sessions`, `audit_logs`)
- Garbage Fee businesses, gazetted categories, sequences, and payment receipts (`businesses`, `garbage_fee_categories`, `garbage_fee_sequences`, `garbage_fee_payments`) — protected by `FORCE ROW LEVEL SECURITY` (`ADMIN` / `FEE_OFFICER`)
- Environmental certificates (once active) and all School Waste Rewards tables (schools, classes, students, waste collections, cash payouts, points ledger, badges)
- Backup settings and history (`backup_settings`, `backup_records`) and migration tracking (`schema_migrations`)

**Optional file attachments (`BACKUP_EXTRA_DIRS`):** Right now, USPB stores all data inside PostgreSQL. When future modules save uploaded PDFs or photos on disk, listing those folder paths in `BACKUP_EXTRA_DIRS` automatically bundles them inside the same encrypted backup archive.

### Why a Special `uspb_backup` Database Account Is Required
USPB protects sensitive tables (`users`, `auth_sessions`, `audit_logs`, school rewards, and backup tables) with **PostgreSQL Row-Level Security (RLS)** (`FORCE ROW LEVEL SECURITY`). The normal website account (`uspb_app`) cannot read rows unless an active user role is set.

If you ran `pg_dump` using `uspb_app`, **the backup would silently miss rows and look valid while actually being empty**.
- Solution: Backups run using a separate, read-only PostgreSQL account named **`uspb_backup`** (`BYPASSRLS`, `SELECT` only — it can never modify or delete data).
- It is created once as PostgreSQL superuser using `uspb_backend/scripts/setup_backup_role.sql` (existing database) or `uspb_backend/migrations/bootstrap_db.sql` (fresh install).
- `ALTER DEFAULT PRIVILEGES FOR ROLE uspb_app` grants `uspb_backup` read access to **future tables automatically**, so upcoming module merges are protected without extra manual work.

---

## 2. How Encryption & Recovery Keys Work

Every backup file (`uspb-backup-YYYYMMDD-HHMMSS-<id>.uspb.enc`) is encrypted with **AES-256-GCM** using `BACKUP_ENCRYPTION_KEY` (64 hexadecimal characters = 32 bytes), separate from `JWT_SECRET` and database passwords.
- Each 1 MiB chunk is authenticated against header tampering, byte flips, reordering, and cut-off (truncated) downloads.
- A small companion file (`<filename>.meta.json`) stores non-secret facts: backup ID, date/time, checksums, PostgreSQL version, table count, applied migrations list, and a **12-character key fingerprint** (never the key itself).

> **CRITICAL RULE — STORE THE RECOVERY KEY OFFLINE**
> If the server crashes and `BACKUP_ENCRYPTION_KEY` existed **only** inside `.env.prod` on that server, **no one can unlock your encrypted backups**.
>
> Keep two offline copies:
> 1. In Balangoda Urban Council's shared password manager.
> 2. Printed inside a sealed, labeled envelope in the council's locked safe.
>
> Compare the **12-character Recovery Key Fingerprint** shown in `/admin/backups` → **Schedule & Safety Settings** against your saved record to confirm you have the right key.

---

## 3. Free Online Safe Copy (Append-Only Cloudflare R2)

To protect against server loss, fire, or disk failure, USPB can automatically copy every encrypted backup online to **Cloudflare R2** (10 GB free storage, `$0` download/egress fee).

### Why "Append-Only" (Read & Write Only — No Delete)?
The VPS only receives an API token with **Object Read & Write** permissions (**NO Delete permission**). Even if a hacker breaks into the server or an admin clicks delete by mistake, **online recovery points cannot be wiped early**.

### Step-by-Step R2 Setup (~5 minutes)
1. Sign in to the council's Cloudflare account → **R2 Object Storage** → **Create bucket**:
   - Name: `uspb-backups`
   - Location: Automatic (or Asia-Pacific)
2. Go to **R2 → Manage R2 API Tokens → Create API token**:
   - Permission: **Object Read & Write** (do *not* grant Admin Read & Write or Delete).
   - Scope: Apply to **specific bucket only** → `uspb-backups`.
   - Copy the **Access Key ID**, **Secret Access Key**, and **S3 Endpoint** (`https://<account-id>.r2.cloudflarestorage.com`).
3. Set up automatic online expiry (**Object Lifecycle Rule**):
   - Open bucket `uspb-backups` → **Settings → Object lifecycle rules → Add rule**.
   - Prefix: `uspb-backups/`
   - Action: **Delete objects** after **180 days**.
   - **Free-tier math:** A typical council database dump is ~1–5 MB encrypted. `180 days × 5 MB ≈ 0.9 GB` — comfortably under the **10 GB free tier**.
4. Put the values into `.env.prod` (never commit them to Git):
   ```env
   OFFSITE_S3_ENDPOINT=https://<account-id>.r2.cloudflarestorage.com
   OFFSITE_S3_REGION=auto
   OFFSITE_S3_BUCKET=uspb-backups
   OFFSITE_S3_ACCESS_KEY_ID=<your-access-key-id>
   OFFSITE_S3_SECRET_ACCESS_KEY=<your-secret-access-key>
   OFFSITE_S3_PREFIX=uspb-backups/
   ```
5. Restart the backend container, open `/admin/backups` → **Schedule & Safety Settings**, and turn on **Online Safe Copy**.

If the council internet drops during a backup, **the local backup still finishes and marks Verified**, shows `Waiting` under Online Copy, and retries automatically every 15 minutes until the connection returns.

---

## 4. Using `/admin/backups` (For Council Administrators)

Open **System & Access → Backups & Health** in the Admin sidebar. All dates and times use **Sri Lanka time (`Asia/Colombo`, UTC+05:30)**.

### Status Cards & Warning Banner
- **Last Verified Backup:** Age and timestamp of the newest healthy backup.
- **Online Copy:** Shows `Ready`, `Waiting`, `Paused`, `Not Set Up`, or failed count.
- **Disk Space:** Free server disk percentage (turns amber above 80%).
- **Auto-Backup:** Shows whether daily automatic backups are turned on and next run time.
- **Top Warning Banner:** Appears across Admin pages *only* when something needs attention (stale backup, failed upload, disk full, missing encryption key, or backup tool problem). It disappears automatically once resolved.

### Common Actions
1. **Create Backup Now:** Runs a full dump, verifies it, encrypts it, saves it on the server, and queues an online copy (if enabled).
2. **Verify:** Re-checks the encrypted file's checksums, decrypts it to a temporary spot, and verifies the database archive structure without changing live data.
3. **Download (Save Copy to Council PC):** Asks for your Admin password and defaults to **Encrypted Safe Copy (`.uspb.enc`)** — keep this on an office USB drive or computer. Only choose **Decrypted Database Dump (`.dump`)** if you need to open it manually in PostgreSQL tools, and delete it securely afterward because it is *not* encrypted.
4. **Restore From This Backup:**
   - Requires your **Admin password**, typing **`RESTORE`** exactly, ticking the brief downtime confirmation, and (if restoring an older schema) ticking **Upgrade restored database to current schema**.
   - USPB automatically pauses normal users briefly (`503`), takes a **mandatory `PRE_RESTORE` safety snapshot** (preserving all recent activity and audit logs for forensics!), checks schema compatibility (refusing snapshots newer than the running software), restores atomically in one transaction, upgrades any older schema forward, **keeps your live schedule/alert settings**, reconciles disk backup history, and records `BACKUP_RESTORED`.
   - If the backup included extra file folders (`BACKUP_EXTRA_DIRS`), those files are placed safely in a timestamped folder (`/data/backups/restored-files-<id>/`) rather than overwriting live uploads.
   - Ask signed-in officers to sign in again after restoring.
5. **Upload Backup File:** Upload a `.uspb.enc` copy saved on a council PC so you can verify or restore it directly inside the portal.
6. **Remove Local Copy:** Asks for your Admin password and removes **only the local server copy** (refusing to delete your very last local verified backup). Any online copy in Cloudflare R2 stays untouched until the 180-day Lifecycle Rule removes it automatically.
7. **Run Cleanup:** Applies automatic server retention right away:
   - Defaults: keep **14 daily**, **8 weekly**, **12 monthly** verified backups, plus any **`PRE_RESTORE`** snapshot from the last 7 days.
   - **Hard Safety Floor:** Never auto-deletes if doing so would drop below **`min_keep` (default `5`)** verified local backups.
8. **Schedule & Safety Settings tab:** Toggle auto-backup on/off, pick the **Time of Day (Sri Lanka time)** (default `02:00`), adjust retention counts, enable email alerts, send a **Test Alert**, and view your 12-char Recovery Key Fingerprint.
9. **System Health tab:** Green/amber/red checklist for Database, Backup Tool, Encryption Key, Disk Space, Online Backup Storage, Email Alerts, and Next Scheduled Backup.

---

## 5. Bare-Metal Disaster Recovery (Brand-New Server)

Use this procedure if the main VPS is completely destroyed. You need:
- Access to this GitHub repository (or GHCR images)
- One verified `.uspb.enc` backup (from Cloudflare R2 or a council PC/USB drive) plus its `.meta.json` sidecar if available
- Your offline **`BACKUP_ENCRYPTION_KEY`**

### Option A — Recover Through `/admin/backups` (Recommended for Admins)
1. Provision a fresh Ubuntu 24.04 LTS VPS and run `deploy/scripts/setup_vps.sh` (see [Deployment & Hosting Guide](./DEPLOYMENT_AND_HOSTING_GUIDE.md)).
2. Create `/opt/uspb/.env.prod` from `deploy/.env.prod.example` using the **same `BACKUP_ENCRYPTION_KEY`** from your offline safe.
3. Start PostgreSQL, run `bootstrap_db.sql` (sets up `uspb_app` and `uspb_backup` with strong passwords), and run `deploy/scripts/deploy.sh <tag>` to start the fresh portal and apply migrations `000001`–`000011`.
4. Create the initial Admin account from a developer machine or build checkout (pointing `.env` at the fresh DB):
   ```bash
   cd uspb_backend
   ADMIN_USERNAME="uc_admin" ADMIN_PASSWORD="<temp-strong-pass>" go run ./cmd/seed_admin
   ```
   *(Alternatively, skip this step and use Option B below to restore your existing Admin accounts directly.)*
5. Sign in to `/admin/backups`, click **Upload Backup File**, upload your `.uspb.enc`, then click **Restore From This Backup** (confirm with password + `RESTORE`).

### Option B — Direct CLI Restore (Fastest for Full Recovery)
1. Set up the new VPS and `.env.prod` with the saved `BACKUP_ENCRYPTION_KEY`, and copy `backup.uspb.enc` into a temporary folder (e.g. `/tmp/restore/`).
2. Start only PostgreSQL and initialize `uspb_app` + `uspb_backup`:
   ```bash
   docker compose --env-file .env.prod -f docker-compose.prod.yml up -d postgres
   docker compose --env-file .env.prod -f docker-compose.prod.yml exec -T postgres \
     psql -U postgres < uspb_backend/migrations/bootstrap_db.sql
   ```
   *(Replace the placeholder passwords in a temporary copy of `bootstrap_db.sql` first, matching `.env.prod`!)*
3. Copy `backup.uspb.enc` + `backup.uspb.enc.meta.json` into the `uspb_backups` volume, then run `migrate.sh` (only if restoring an older pre-`000011` schema after restore):
   - Decrypt the `.uspb.enc` file using a short Go command (running from `uspb_backend/` with `BACKUP_ENCRYPTION_KEY` in env calling `backups.DecryptStream`) or restore via a temporary admin + Option A.
   - Restore the plaintext `.dump` atomically:
     ```bash
     docker compose --env-file .env.prod -f docker-compose.prod.yml exec -T postgres \
       pg_restore --clean --if-exists --single-transaction --no-owner --no-acl \
       -U uspb_app -d uspb_auth_db < /tmp/restore/db.dump
     ```
   - Delete `/tmp/restore/db.dump` immediately (`shred -u` or `rm -f`).
4. Run `deploy/scripts/migrate.sh --env-file .env.prod --compose-file docker-compose.prod.yml --image-tag <tag>` so any newer forward `.up.sql` migrations are applied safely.
5. Start the full portal and verify health:
   ```bash
   docker compose --env-file .env.prod -f docker-compose.prod.yml up -d
   curl -fsS https://<your-domain>/api/v1/ready
   ```
6. Sign in to `/admin/backups`, run **Verify**, run **Create Backup Now**, and check `/admin/audit-logs`.

### Quick Recovery Checklist
- [ ] All staff can sign in and see their assigned module/school.
- [ ] `/admin/audit-logs`, `/financial-reports`, and `/garbage-fees/dashboard` (plus sample paid receipt numbers) match expected latest records.
- [ ] If restoring an archive created before migration `000002_garbage_fee_schema` or `000012_garbage_fee_hardening`, restore into a fresh empty DB before running `migrate.sh`, and always use `BACKUP_RESTORE_DB_USER=uspb_app` so `uspb_backup` default privileges remain intact.
- [ ] `BACKUP_ENCRYPTION_KEY` matches the fingerprint displayed in `/admin/backups`.
- [ ] Cloudflare R2 sync is `Ready` and external uptime monitoring is green.
