# USPB Developer & Maintenance Runbook

This runbook explains how developers safely merge new features, apply database migrations, roll back bad releases, and keep Balangoda Urban Council in full ownership of the portal.

---

## 1. Branching Workflow & Free Branch Protection

```text
feature/*  ──(PR + CI checks)──▶  dev  ──(PR + CI checks)──▶  master  ──(auto deploy)──▶  Production VPS
```

- Never commit directly to `master` or `dev`.
- `.github/workflows/ci.yml` runs on every PR and push to `dev` / `master`:
  - **Backend:** `gofmt -l`, `go vet ./...`, `go test -race ./...`, `go build ./...`, `govulncheck ./...`
  - **Frontend:** `npm ci`, `npm run lint`, `npx tsc --noEmit`, `npm run build`, `npm audit --audit-level=high`
  - **Security:** `gitleaks` secret scan (with `pull-requests: read` permission)
  - **Containers:** Docker build verification (`push: false`)

### Enabling Free GitHub Branch Protection (Public Repo)
Because `Manusha-Sathsara/Urban-Services-Portal-Balangoda-USPB-` is a **public** GitHub repository, branch protection is free:
1. GitHub → **Settings → Branches → Add branch protection rule** for `master` (and `dev`).
2. Enable **Require a pull request before merging** and **Require status checks to pass before merging**.
3. Select the backend, frontend, secret-scan, and Docker build checks.
4. > **Known legacy debt before requiring `lint`:** There are currently **21 pre-existing ESLint errors** (and 29 warnings) in older untouched frontend files on `dev` (not introduced by the backup/CI/CD work). Clean those up in a dedicated lint PR before marking the frontend lint job as a mandatory merge blocker.

---

## 2. Database Migration Rules (Protecting Ongoing Teammate PRs)

`deploy/scripts/migrate.sh` applies forward-only `.up.sql` files extracted directly from `/app/migrations/` inside the exact release backend image, tracking applied filenames in `schema_migrations(filename TEXT PRIMARY KEY, applied_at TIMESTAMPTZ)`.

- **Never renumber** already-merged migrations (in particular, keep both `000002_auth_security_and_rls` and `000002_garbage_fee_schema` as-is — they create disjoint tables and apply cleanly in alphabetical order).
- **Next new migration number:** Start at **`000012_...up.sql`** (pair with `.down.sql` for local dev reference only; production **never** auto-runs `.down.sql`).
- **No explicit `BEGIN;`/`COMMIT;`** or `CREATE INDEX CONCURRENTLY` inside `.up.sql` files — `migrate.sh` already wraps each file in a transaction with `ON_ERROR_STOP=1`.
- **Expand-and-contract rule (critical for rollback safety!):**
  - Container rollbacks revert *code*, not dropped columns.
  - **Never drop or rename a column** in the same release that stops reading it. Add the new column first (Release A), migrate code & data, then remove the old column in a later release (Release B).
- **Automatic backup coverage:** New tables created by `uspb_app` automatically inherit `SELECT` for `uspb_backup` via `ALTER DEFAULT PRIVILEGES FOR ROLE uspb_app` in `bootstrap_db.sql` / `setup_backup_role.sql`. Always confirm RLS tables have policies for `ADMIN` or intended roles.

---

## 3. Adding Future File Upload Folders to Backups

When `envcert` or future modules begin storing uploaded PDFs/images on disk:
1. Mount a persistent named Docker volume in `docker-compose.prod.yml` into `backend` (e.g. `uspb_uploads:/data/uploads`).
2. Add the path to `BACKUP_EXTRA_DIRS` in `.env.prod` (comma-separated, e.g. `/data/uploads`).
3. Backups automatically bundle `db.dump` + `files.tar.gz` inside the same encrypted `.uspb.enc` archive (`includes_files = true`).
4. **Restore behavior:** For safety, restoring an archive with `includes_files = true` extracts uploaded files into a timestamped staging folder (`/data/backups/restored-files-<id>/`) with strict path-traversal and symlink rejection rather than overwriting live uploads.

---

## 4. Rollbacks, Hotfixes & Known Notes

### How Automatic Rollback Works (`deploy/scripts/deploy.sh`)
On every push to `master` after initial launch:
1. Saves `PREVIOUS_TAG` from `.current_tag`.
2. Runs mandatory `PRE_DEPLOY` encrypted backup (`docker compose ... exec -T backend /app/uspb-server --run-backup`). **If backup fails, deployment aborts immediately.**
3. Pulls new images and runs `deploy/scripts/migrate.sh`.
4. Swaps `backend` + `frontend` (`STOPSIGNAL SIGTERM` for clean shutdown) and polls `/api/v1/ready` + `/` for up to 60 seconds.
5. **If either swap or health fails:** Automatically reverts to `PREVIOUS_TAG`, re-verifies health, prints logs, and fires an alert (`CRITICAL` alert if rollback itself also fails).

### Manual Rollback (No Code Edit Needed)
1. GitHub → **Actions → Deploy → Run workflow**.
2. Paste a previous known-good 12-char commit SHA (or `vX.Y.Z` tag) into **`rollback_tag`**.
3. Wait for `deploy.sh` to swap back and verify `/api/v1/ready`.
4. **If data itself was corrupted** (not just code), open `/admin/backups` and restore the `PRE_DEPLOY` backup created right before that release.

### Hotfix Procedure
Branch `hotfix/<short-name>` from `master` → minimal fix + test → PR into `master` (auto-deploys) → immediately merge `master` back into `dev` so the fix is not lost.

### Known Codebase Items to Track
- **`uspb_backend/server.js` (PR #14):** An unreferenced 491-line Node.js file exists inside the Go backend directory. It was intentionally left untouched during the backup/CI/CD work — **Oshen should confirm whether it can be safely removed in a separate cleanup PR.**
- **`garbagefee` production fail-closed fix:** As of Task 1 (`2b38667`), `garbagefee.NewRepositoryWithEnv(db, cfg.Env)` fails loudly when `APP_ENV=production` and PostgreSQL is unavailable (no silent in-memory fallback and no demo auto-seeding). Dev/local behavior remains unchanged.
- **Windows line endings:** All `deploy/scripts/*.sh` and `.github/workflows/*.yml` files are committed with LF endings; consider adding `*.sh text eol=lf` in `.gitattributes` to keep local Windows checkouts LF as well.
- **`auth/handler_test.go` under Windows `-race`:** `TestHandler_LoginMeLogoutFlow` occasionally exceeds Fiber's 1000 ms default `app.Test` timeout under `-race` bcrypt cost 12 on Windows (passes normally under `go test ./...` and on faster Linux CI runners).

---

## 5. Council Ownership & Bus-Factor Handover Checklist

Ensure **Balangoda Urban Council** (not a single student/developer's personal email) owns or has recovery admin access to:
- [ ] Domain registrar (e.g. `.lk` / DNS authority)
- [ ] GitHub organization / repository admin access
- [ ] Cloudflare account (DNS, WAF, and R2 `uspb-backups` bucket)
- [ ] VPS hosting account & billing
- [ ] Offline **`BACKUP_ENCRYPTION_KEY`** (password manager + sealed printed envelope in council office)
- [ ] SMTP email alert account (Brevo / Resend / Gmail) & external uptime monitor account (UptimeRobot / Better Stack)
- [ ] Portal `ADMIN` accounts for at least two trusted council officers
