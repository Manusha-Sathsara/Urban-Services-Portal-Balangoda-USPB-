#!/bin/sh
set -eu

export PGPASSWORD="${DB_PASSWORD:-}"
export PGSSLMODE="${DB_SSLMODE:-require}"

HOST="${DB_HOST:-localhost}"
PORT="${DB_PORT:-5432}"
USER="${DB_USER:-uspb_app}"
DB="${DB_NAME:-uspb_auth_db}"

echo "[temp-init] checking database schema on ${HOST}:${PORT}/${DB}..."

EXISTS="$(psql -w -h "$HOST" -p "$PORT" -U "$USER" -d "$DB" -tAc "SELECT to_regclass('public.users');" 2>/dev/null || echo "")"
EXISTS="$(echo "$EXISTS" | tr -d '[:space:]')"

if [ -z "$EXISTS" ] || [ "$EXISTS" = "" ]; then
  echo "[temp-init] public.users not found — applying migrations in sorted order..."
  for f in $(ls -1 /app/migrations/*.up.sql | sort); do
    echo "[temp-init] applying $(basename "$f")"
    psql -w -h "$HOST" -p "$PORT" -U "$USER" -d "$DB" -v ON_ERROR_STOP=1 -f "$f"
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
