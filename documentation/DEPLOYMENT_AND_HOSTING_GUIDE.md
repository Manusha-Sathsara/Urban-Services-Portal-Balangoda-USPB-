# USPB Deployment & Hosting Guide

This guide walks a first-time operator through hosting the **Urban Services Portal Balangoda (USPB)** reliably at the lowest possible cost, setting up automatic HTTPS, CI/CD deployments, automatic rollbacks, and lightweight monitoring.

---

## 1. Why Shared cPanel Hosting Will Not Work

USPB runs three persistent services plus scheduled background jobs:
- **Go 1.27 API server (`uspb-server`)**
- **Next.js 16 standalone frontend (`node server.js`)**
- **PostgreSQL 18** with Row-Level Security, `pg_dump`, and `pg_restore`

Standard shared cPanel hosting cannot run persistent Go/Next.js/PostgreSQL 18 processes or Docker containers. You need an **Ubuntu 24.04 LTS Linux VPS**.

### Budget VPS Options Compared *(approximate ranges — verify current pricing before buying)*

| Option | Approx. Cost | Specs | Architecture | Notes |
| :--- | :--- | :--- | :--- | :--- |
| **Oracle Cloud Always Free (Ampere A1)** | **~$0/mo** | Up to 4 OCPU / 24 GB RAM (start with 2 / 12 GB) | `linux/arm64` | Cheapest possible; signup card check can be strict and idle free instances may be reclaimed — keep CPU/activity and Cloudflare R2 backups enabled! Set GitHub repo variable `TARGET_ARCH=linux/arm64`. |
| **Hetzner / DigitalOcean / Vultr / Linode** | **~$4–$6/mo** | 1–2 vCPU, 2–4 GB RAM, 40–80 GB SSD | `linux/amd64` | Most reliable beginner experience; Singapore region gives ~35–55 ms latency from Sri Lanka. Add 2 GB swap on 2 GB RAM (`setup_vps.sh` does this automatically). |
| **Sri Lanka KVM VPS (LankaHost / SLT / Dialog)** | **Varies (LKR)** | Ubuntu 24.04 KVM, 2 vCPU / 4 GB RAM | `linux/amd64` | Choose this only if council procurement requires local LKR invoicing or in-country hosting. Confirm full root SSH and Docker support before paying. |

Because everything runs inside Docker Compose, switching VPS providers later is simply setting up the new VPS and restoring one `.uspb.enc` backup — no code changes required.

---

## 2. Architecture & Why We Skip Grafana/Prometheus

```text
Users / Officers (HTTPS)
   │
   ▼
Cloudflare Free (DNS + DDoS + WAF + hides VPS IP)
   │  (Ports 80 / 443 only; optional firewall lock to Cloudflare IPs)
   ▼
Ubuntu 24.04 LTS VPS (Docker Compose)
   ├── caddy:2-alpine       (Auto HTTPS, security headers, 510MiB upload limit / 4MB API limit)
   ├── frontend (Next.js)   (internal :3000, non-root nextjs)
   ├── backend (Go Fiber)   (internal :8080, non-root uspb, PG 18 client, backups -> uspb_backups)
   └── postgres:18-alpine   (internal :5432, volume pgdata -> /var/lib/postgresql)
```

- **Why Caddy instead of Nginx?** Automatic HTTPS renewal, HTTP/2–3, security headers, and single-domain routing (`/api/*` → backend, `/*` → frontend) in ~30 lines (`deploy/Caddyfile`) — eliminating production CORS issues.
- **Why NO Grafana / Prometheus / Loki?** Those tools consume ~1–2 GB RAM and add heavy maintenance for a handful of municipal officers. Instead, USPB combines:
  1. **External free uptime monitor** (UptimeRobot or Better Stack Free) — alerts even if the VPS dies completely.
  2. **Built-in `/admin/backups` System Health panel + Admin warning banner** (0 extra RAM).
  3. **`deploy/scripts/health_watchdog.sh`** host cron every 15 minutes (0 MB resting RAM; checks containers, `/api/v1/ready`, disk > 80%, newest backup > 26h).
  4. **Optional `Beszel` lightweight graphs (~30 MB RAM):** Disabled by default; enable only if you want CPU/RAM history via `--profile monitoring` (bound strictly to `127.0.0.1:8090` — view safely via SSH tunnel `ssh -L 8090:127.0.0.1:8090 deploy@<vps-ip>`).

---

## 3. Step-by-Step First-Time Launch

### Step 1: Prepare Cloudflare Free (DNS + Security + R2)
1. Point your domain's nameservers to Cloudflare Free.
2. Add an `A` record pointing `portal.yourdomain.lk` → your VPS IP with **Proxy ON (orange cloud)**.
3. Under **SSL/TLS**, choose **Full (strict)**.
4. Follow [Backup & Recovery Guide §3](./BACKUP_AND_RECOVERY_GUIDE.md#3-free-online-safe-copy-append-only-cloudflare-r2) to create the `uspb-backups` R2 bucket, append-only API token (Read & Write only), and 180-day Lifecycle Rule.

### Step 2: Harden the Ubuntu 24.04 VPS
SSH into the new VPS as `root` (or the default Ubuntu sudo user), upload this repo (or copy `deploy/scripts/setup_vps.sh`), and run:
```bash
sudo bash deploy/scripts/setup_vps.sh
```
This script idempotently:
- Installs Docker + Compose plugin + `chrony` (`Asia/Colombo` timezone + NTP sync).
- Adds a 2 GB swap file if RAM ≤ 4 GB.
- Creates a non-root `deploy` user and adds it to the `docker` group.
- Configures `UFW` (allows `22`, `80`, `443` only), `fail2ban` (SSH jail), and `unattended-upgrades` (automatic OS security patches).
- Disables root/password SSH login **only after confirming `/home/deploy/.ssh/authorized_keys` is non-empty**.

> **Important:** Open a *second* terminal and verify `ssh deploy@<vps-ip>` works with your SSH key before closing your root session!

*(Optional extra security)* Restrict ports 80/443 strictly to Cloudflare IP addresses so nobody can bypass Cloudflare WAF:
```bash
sudo bash /opt/uspb/deploy/scripts/cloudflare_ufw_lock.sh
```
*(Safe to re-run monthly — it diffs existing rules and never locks you out if Cloudflare's download fails.)*

### Step 3: Create `/opt/uspb/.env.prod`
Copy `deploy/.env.prod.example` to `/opt/uspb/.env.prod`, set permissions `chmod 600 /opt/uspb/.env.prod`, and fill in **unique strong values**:
- Generate `JWT_SECRET` and `BACKUP_ENCRYPTION_KEY` separately with `openssl rand -hex 32` (never reuse them, and never leave `change_in_production` in `JWT_SECRET`).
- Save `BACKUP_ENCRYPTION_KEY` offline in the password manager + printed sealed envelope.
- Set `GHCR_OWNER` to the lowercase GitHub owner (`manusha-sathsara` or the council's GitHub org).
- **Important:** Every manual `docker compose` command **must** include `--env-file .env.prod -f docker-compose.prod.yml` so interpolation works properly.

### Step 4: Configure GitHub Secrets & Architecture Variable
In GitHub → **Settings → Secrets and variables → Actions**:

**Required Secrets (exact 5):**
| Secret Name | Value |
| :--- | :--- |
| `VPS_HOST` | Server IP or hostname (e.g. `203.0.113.10`) |
| `VPS_USER` | `deploy` |
| `VPS_SSH_KEY` | Dedicated Ed25519 private key whose public half is in `/home/deploy/.ssh/authorized_keys` |
| `VPS_PORT` | SSH port (usually `22`) |
| `VPS_APP_DIR` | Absolute path on VPS (e.g. `/opt/uspb`) |

**Optional Repository Variable:**
- `TARGET_ARCH`: defaults to `linux/amd64`. Set to `linux/arm64` **only** if using Oracle Always Free ARM or another ARM64 VPS (uses GitHub's free native `ubuntu-24.04-arm` runner).

**Public GHCR Note:** Because this GitHub repository is **public**, GHCR container images (`ghcr.io/<owner>/uspb-backend:<sha>` and `uspb-frontend:<sha>`) are public and hold **zero secrets** — the VPS can pull them without storing a GitHub token. If the repo is ever switched to **private**, create a read-only classic PAT (`read:packages`) and run `docker login ghcr.io` once as `deploy` on the VPS.

### Step 5: Bootstrap Database Roles & First Greenfield Deploy
1. Start PostgreSQL and create the least-privilege `uspb_app` and read-only `uspb_backup` (`BYPASSRLS`) accounts:
   ```bash
   cd /opt/uspb
   docker compose --env-file .env.prod -f docker-compose.prod.yml up -d postgres
   # Copy bootstrap_db.sql, replace CHANGE_ME passwords to match .env.prod, run once as postgres:
   docker compose --env-file .env.prod -f docker-compose.prod.yml exec -T postgres \
     psql -U postgres < /tmp/bootstrap_db_filled.sql
   rm -f /tmp/bootstrap_db_filled.sql
   ```
   *(If migrating an existing DB that already has tables, run `uspb_backend/scripts/setup_backup_role.sql` instead of recreating `uspb_app`, and run `migrate.sh --baseline` once.)*
   Note: PostgreSQL 18 mounts `pgdata:/var/lib/postgresql` (already configured in `docker-compose.prod.yml`).
2. Push to `master` (or manually run **Actions → Deploy → Run workflow**). On first greenfield deploy, `deploy/scripts/deploy.sh` skips the `PRE_DEPLOY` backup, runs `migrate.sh`, starts `backend`, `frontend`, and `caddy`, verifies `/api/v1/ready` + `/`, and records `.current_tag`.
3. Create the initial Admin account securely (seed script or CLI), sign in, and change the password immediately.

### Step 6: External Uptime Monitor & Email Alerts
1. **Free External Uptime Monitor (UptimeRobot or Better Stack Free):**
   - Monitor 1: `https://portal.yourdomain.lk/api/v1/ready` (every 5 minutes, alert on non-200).
   - Monitor 2: `https://portal.yourdomain.lk/` (every 5 minutes, enable SSL expiry warning).
   - Send alerts to the council's IT email address.
2. **Email Alerts (`SMTP_*`):** Free tiers from **Brevo** (300/day), **Resend**, or a dedicated Gmail account with an **App Password** (`SMTP_PORT=587`, STARTTLS). Put values in `.env.prod`, restart `backend`, and click **Send Test Alert** in `/admin/backups`.
3. **Host Watchdog Cron:** Install `health_watchdog.sh` for the `deploy` user (`crontab -e`):
   ```cron
   */15 * * * * /opt/uspb/deploy/scripts/health_watchdog.sh >> /var/log/uspb-watchdog.log 2>&1
   ```
   *(Ensure `/var/log/uspb-watchdog.log` is writable by `deploy`, or log to `/home/deploy/uspb-watchdog.log`.)*

---

## 4. Routine Maintenance Checklist

- **Weekly (2 min):** Glance at `/admin/backups` (verify green cards and recent `Synced` online copy).
- **Monthly (10 min):** Review `/admin/audit-logs` for unusual logins; re-run `sudo bash /opt/uspb/deploy/scripts/cloudflare_ufw_lock.sh` if enabled; check VPS disk space (`df -h`).
- **Quarterly (20 min):** Run a **test restore** on a spare test DB/VPS using a downloaded `.uspb.enc` + your offline `BACKUP_ENCRYPTION_KEY` to prove recovery works before a real emergency.
- **Annually:** Review council staff accounts (disable departed staff), rotate `SMTP_PASSWORD` / SSH deploy key, and renew domain registration.
