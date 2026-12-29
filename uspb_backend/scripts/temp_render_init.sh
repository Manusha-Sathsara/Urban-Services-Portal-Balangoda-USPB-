#!/bin/sh
set -eu

export PGPASSWORD="${DB_PASSWORD:-}"
export PGSSLMODE="${DB_SSLMODE:-require}"

INIT_DB_HOST="${DB_HOST:-localhost}"
INIT_DB_PORT="${DB_PORT:-5432}"
INIT_DB_USER="${DB_USER:-uspb_app}"
INIT_DB_NAME="${DB_NAME:-uspb_auth_db}"

echo "[temp-init] checking database schema on ${INIT_DB_HOST}:${INIT_DB_PORT}/${INIT_DB_NAME}..."

EXISTS="$(psql -w -h "$INIT_DB_HOST" -p "$INIT_DB_PORT" -U "$INIT_DB_USER" -d "$INIT_DB_NAME" -tAc "SELECT to_regclass('public.users');" 2>/dev/null || echo "")"
EXISTS="$(echo "$EXISTS" | tr -d '[:space:]')"

if [ -z "$EXISTS" ] || [ "$EXISTS" = "" ]; then
  echo "[temp-init] public.users not found — applying migrations in sorted order..."
  for f in $(ls -1 /app/migrations/*.up.sql | sort); do
    echo "[temp-init] applying $(basename "$f")"
    psql -w -h "$INIT_DB_HOST" -p "$INIT_DB_PORT" -U "$INIT_DB_USER" -d "$INIT_DB_NAME" -v ON_ERROR_STOP=1 -f "$f"
  done
  echo "[temp-init] all migrations applied."
else
  echo "[temp-init] schema already initialized (public.users exists)."
fi

if [ -n "${ADMIN_USERNAME:-}" ] && [ -n "${ADMIN_PASSWORD:-}" ]; then
  echo "[temp-init] ensuring admin user '${ADMIN_USERNAME}' exists..."
  /app/seed-admin || echo "[temp-init] seed-admin exited non-zero (continuing)"
fi

exec /app/uspb-server "$@"
