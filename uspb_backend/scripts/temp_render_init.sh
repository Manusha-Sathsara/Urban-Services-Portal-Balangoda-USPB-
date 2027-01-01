#!/bin/sh
set -eu

export PGPASSWORD="${DB_PASSWORD:-}"
export PGSSLMODE="${DB_SSLMODE:-require}"

INIT_DB_HOST="${DB_HOST:-localhost}"
INIT_DB_PORT="${DB_PORT:-5432}"
INIT_DB_USER="${DB_USER:-uspb_app}"
INIT_DB_NAME="${DB_NAME:-uspb_auth_db}"

echo "[temp-init] checking database schema on ${INIT_DB_HOST}:${INIT_DB_PORT}/${INIT_DB_NAME}..."

psql -w -h "$INIT_DB_HOST" -p "$INIT_DB_PORT" -U "$INIT_DB_USER" -d "$INIT_DB_NAME" -v ON_ERROR_STOP=1 -c "DO \$\$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'uspb_app') THEN CREATE ROLE uspb_app NOLOGIN; END IF; IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'uspb_backup') THEN CREATE ROLE uspb_backup NOLOGIN; END IF; END \$\$;" || echo "[temp-init] note: could not ensure roles (continuing)"

USERS_EXISTS="$(psql -w -h "$INIT_DB_HOST" -p "$INIT_DB_PORT" -U "$INIT_DB_USER" -d "$INIT_DB_NAME" -tAc "SELECT to_regclass('public.users');" 2>/dev/null || echo "")"
USERS_EXISTS="$(echo "$USERS_EXISTS" | tr -d '[:space:]')"

if [ -z "$USERS_EXISTS" ]; then
  echo "[temp-init] public.users not found — applying all migrations in sorted order..."
  for f in $(ls -1 /app/migrations/*.up.sql | sort); do
    echo "[temp-init] applying $(basename "$f")"
    psql -w -h "$INIT_DB_HOST" -p "$INIT_DB_PORT" -U "$INIT_DB_USER" -d "$INIT_DB_NAME" -v ON_ERROR_STOP=1 -f "$f"
  done
  echo "[temp-init] all migrations applied."
else
  BACKUPS_EXISTS="$(psql -w -h "$INIT_DB_HOST" -p "$INIT_DB_PORT" -U "$INIT_DB_USER" -d "$INIT_DB_NAME" -tAc "SELECT to_regclass('public.backup_records');" 2>/dev/null || echo "")"
  BACKUPS_EXISTS="$(echo "$BACKUPS_EXISTS" | tr -d '[:space:]')"
  if [ -z "$BACKUPS_EXISTS" ]; then
    echo "[temp-init] public.backup_records not found — applying 000010 and 000011..."
    psql -w -h "$INIT_DB_HOST" -p "$INIT_DB_PORT" -U "$INIT_DB_USER" -d "$INIT_DB_NAME" -v ON_ERROR_STOP=1 -f /app/migrations/000010_school_payouts.up.sql
    psql -w -h "$INIT_DB_HOST" -p "$INIT_DB_PORT" -U "$INIT_DB_USER" -d "$INIT_DB_NAME" -v ON_ERROR_STOP=1 -f /app/migrations/000011_backups_system.up.sql
    echo "[temp-init] 000010 and 000011 applied."
  else
    echo "[temp-init] schema already initialized (public.users and public.backup_records exist)."
  fi

  GF_CATS_EXISTS="$(psql -w -h "$INIT_DB_HOST" -p "$INIT_DB_PORT" -U "$INIT_DB_USER" -d "$INIT_DB_NAME" -tAc "SELECT to_regclass('public.garbage_fee_categories');" 2>/dev/null || echo "")"
  GF_CATS_EXISTS="$(echo "$GF_CATS_EXISTS" | tr -d '[:space:]')"
  if [ -z "$GF_CATS_EXISTS" ]; then
    echo "[temp-init] public.garbage_fee_categories not found — applying 000012 and 000013..."
    psql -w -h "$INIT_DB_HOST" -p "$INIT_DB_PORT" -U "$INIT_DB_USER" -d "$INIT_DB_NAME" -v ON_ERROR_STOP=1 -f /app/migrations/000012_garbage_fee_hardening.up.sql
    psql -w -h "$INIT_DB_HOST" -p "$INIT_DB_PORT" -U "$INIT_DB_USER" -d "$INIT_DB_NAME" -v ON_ERROR_STOP=1 -f /app/migrations/000013_fix_sinhala_zwj.up.sql
    echo "[temp-init] 000012 and 000013 applied."
  else
    echo "[temp-init] garbage fee hardening tables already exist (public.garbage_fee_categories found)."
  fi

  ENVCERT_EXISTS="$(psql -w -h "$INIT_DB_HOST" -p "$INIT_DB_PORT" -U "$INIT_DB_USER" -d "$INIT_DB_NAME" -tAc "SELECT to_regclass('public.env_cert_businesses');" 2>/dev/null || echo "")"
  ENVCERT_EXISTS="$(echo "$ENVCERT_EXISTS" | tr -d '[:space:]')"
  if [ -z "$ENVCERT_EXISTS" ]; then
    echo "[temp-init] public.env_cert_businesses not found — applying 000014..."
    psql -w -h "$INIT_DB_HOST" -p "$INIT_DB_PORT" -U "$INIT_DB_USER" -d "$INIT_DB_NAME" -v ON_ERROR_STOP=1 -f /app/migrations/000014_env_cert_hardening.up.sql
    echo "[temp-init] 000014 applied."
  else
    echo "[temp-init] environmental certificate tables already exist (public.env_cert_businesses found)."
  fi
fi

if [ -n "${ADMIN_USERNAME:-}" ] && [ -n "${ADMIN_PASSWORD:-}" ]; then
  echo "[temp-init] ensuring admin user '${ADMIN_USERNAME}' exists..."
  /app/seed-admin || echo "[temp-init] seed-admin exited non-zero (continuing)"
fi

exec /app/uspb-server "$@"
