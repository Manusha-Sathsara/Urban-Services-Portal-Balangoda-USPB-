#!/usr/bin/env bash
# USPB forward-only SQL migration runner.
#
# Tracks applied .up.sql files in schema_migrations(filename TEXT PRIMARY KEY, applied_at TIMESTAMPTZ).
# Never executes .down.sql files.
# By default, extracts /app/migrations/*.up.sql from the target backend container image so schema
# migrations always match the exact release image tag.
#
# Note: Each pending migration runs inside BEGIN ... COMMIT with ON_ERROR_STOP=1 so failures roll
# back cleanly. Avoid explicit BEGIN/COMMIT or CREATE INDEX CONCURRENTLY inside .up.sql files.
#
# Usage:
#   deploy/scripts/migrate.sh [--baseline] [--env-file PATH] [--compose-file PATH]
#                             [--image-tag TAG] [--source-dir PATH]

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
APP_DIR="$(cd "${SCRIPT_DIR}/../.." && pwd)"

ENV_FILE="${APP_DIR}/.env.prod"
COMPOSE_FILE="${APP_DIR}/docker-compose.prod.yml"
IMAGE_TAG_OVERRIDE=""
SOURCE_DIR=""
BASELINE=false

usage() {
  cat <<'EOF'
Usage: migrate.sh [OPTIONS]

Options:
  --baseline            Mark all current .up.sql files as applied without running their DDL
  --env-file PATH       Path to production env file (default: <repo>/.env.prod)
  --compose-file PATH   Path to compose file (default: <repo>/docker-compose.prod.yml)
  --image-tag TAG       Backend image tag to read /app/migrations/*.up.sql from
  --source-dir PATH     Read .up.sql files from a local directory instead of the backend image
  -h, --help            Show this help message
EOF
}

while [ "$#" -gt 0 ]; do
  case "$1" in
    --baseline)
      BASELINE=true
      shift
      ;;
    --env-file)
      [ "$#" -ge 2 ] || { echo "ERROR: --env-file requires a path" >&2; exit 1; }
      ENV_FILE="$2"
      shift 2
      ;;
    --compose-file)
      [ "$#" -ge 2 ] || { echo "ERROR: --compose-file requires a path" >&2; exit 1; }
      COMPOSE_FILE="$2"
      shift 2
      ;;
    --image-tag)
      [ "$#" -ge 2 ] || { echo "ERROR: --image-tag requires a tag" >&2; exit 1; }
      IMAGE_TAG_OVERRIDE="$2"
      shift 2
      ;;
    --source-dir)
      [ "$#" -ge 2 ] || { echo "ERROR: --source-dir requires a directory path" >&2; exit 1; }
      SOURCE_DIR="$2"
      shift 2
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      echo "ERROR: Unknown argument: $1" >&2
      usage >&2
      exit 1
      ;;
  esac
done

# Safely read a single key from a dotenv file without sourcing or eval.
get_env_value() {
  local file="$1"
  local target_key="$2"
  local line key val
  while IFS= read -r line || [ -n "$line" ]; do
    line="${line%$'\r'}"
    case "$line" in
      ''|'#'*) continue ;;
    esac
    if [[ "$line" == export\ * ]]; then
      line="${line#export }"
    fi
    [[ "$line" == *=* ]] || continue
    key="${line%%=*}"
    key="${key#"${key%%[![:space:]]*}"}"
    key="${key%"${key##*[![:space:]]}"}"
    if [ "$key" != "$target_key" ]; then
      continue
    fi
    val="${line#*=}"
    if [[ "$val" =~ ^\"(.*)\"$ ]]; then
      val="${BASH_REMATCH[1]}"
    elif [[ "$val" =~ ^\'(.*)\'$ ]]; then
      val="${BASH_REMATCH[1]}"
    fi
    printf '%s' "$val"
    return 0
  done < "$file"
  return 1
}

if [ ! -f "$ENV_FILE" ]; then
  echo "ERROR: Environment file not found: ${ENV_FILE}" >&2
  exit 1
fi
if [ ! -f "$COMPOSE_FILE" ]; then
  echo "ERROR: Compose file not found: ${COMPOSE_FILE}" >&2
  exit 1
fi

DB_USER="$(get_env_value "$ENV_FILE" "DB_USER" || true)"
DB_USER="${DB_USER:-uspb_app}"
DB_PASSWORD="$(get_env_value "$ENV_FILE" "DB_PASSWORD" || true)"
DB_NAME="$(get_env_value "$ENV_FILE" "DB_NAME" || true)"
DB_NAME="${DB_NAME:-uspb_auth_db}"

if [ -z "$DB_PASSWORD" ]; then
  echo "ERROR: DB_PASSWORD must be set in ${ENV_FILE}" >&2
  exit 1
fi

if [ -n "$IMAGE_TAG_OVERRIDE" ]; then
  TARGET_TAG="$IMAGE_TAG_OVERRIDE"
else
  TARGET_TAG="$(get_env_value "$ENV_FILE" "IMAGE_TAG" || true)"
  TARGET_TAG="${TARGET_TAG:-latest}"
fi

if [[ ! "$TARGET_TAG" =~ ^[a-zA-Z0-9][a-zA-Z0-9._-]*$ ]]; then
  echo "ERROR: Invalid image tag format: ${TARGET_TAG}" >&2
  exit 1
fi

compose() {
  IMAGE_TAG="$TARGET_TAG" docker compose --env-file "$ENV_FILE" -f "$COMPOSE_FILE" "$@"
}

# Pass PGPASSWORD via the process environment (not CLI args) so it stays hidden from ps.
psql_exec() {
  PGPASSWORD="$DB_PASSWORD" IMAGE_TAG="$TARGET_TAG" docker compose \
    --env-file "$ENV_FILE" -f "$COMPOSE_FILE" \
    exec -T -e PGPASSWORD postgres \
    psql -U "$DB_USER" -d "$DB_NAME" -v ON_ERROR_STOP=1 "$@"
}

# Verify database connectivity as least-privilege application role (owner of uspb_auth_db).
if ! psql_exec -tAc "SELECT 1" >/dev/null 2>&1; then
  echo "ERROR: Cannot connect to database '${DB_NAME}' as role '${DB_USER}'." >&2
  echo "If this is a fresh PostgreSQL instance, run uspb_backend/migrations/bootstrap_db.sql once as the PostgreSQL superuser (with strong passwords) first." >&2
  exit 1
fi

# Extract migrations from the target backend image unless --source-dir was specified.
TMP_MIGRATIONS=""
cleanup() {
  if [ -n "$TMP_MIGRATIONS" ] && [ -d "$TMP_MIGRATIONS" ]; then
    rm -rf "$TMP_MIGRATIONS"
  fi
}
trap cleanup EXIT

if [ -n "$SOURCE_DIR" ]; then
  if [ ! -d "$SOURCE_DIR" ]; then
    echo "ERROR: Migrations source directory not found: ${SOURCE_DIR}" >&2
    exit 1
  fi
  MIGRATIONS_DIR="$SOURCE_DIR"
  echo "[INFO] Reading .up.sql migrations from local directory: ${MIGRATIONS_DIR}"
else
  TMP_MIGRATIONS="$(mktemp -d)"
  echo "[INFO] Extracting /app/migrations/*.up.sql from backend image tag '${TARGET_TAG}'..."
  compose run -T --rm --no-deps --entrypoint sh backend -c \
    'cd /app/migrations && set -- *.up.sql && [ -e "$1" ] && tar -cf - "$@"' \
    | tar -xf - -C "$TMP_MIGRATIONS"
  MIGRATIONS_DIR="$TMP_MIGRATIONS"
fi

# Collect sorted *.up.sql filenames deterministically (never execute *.down.sql).
mapfile -t MIGRATION_FILES < <(
  find "$MIGRATIONS_DIR" -maxdepth 1 -type f -name '*.up.sql' -printf '%f\n' | LC_ALL=C sort
)

if [ "${#MIGRATION_FILES[@]}" -eq 0 ]; then
  echo "ERROR: No .up.sql migration files found in ${MIGRATIONS_DIR}" >&2
  exit 1
fi

# Ensure schema_migrations tracking table exists.
psql_exec -q <<'SQL'
CREATE TABLE IF NOT EXISTS schema_migrations (
    filename TEXT PRIMARY KEY,
    applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
SQL

# Load already-applied filenames via command substitution so psql errors trigger set -e.
applied_output="$(psql_exec -tAc "SELECT filename FROM schema_migrations ORDER BY filename;")"
declare -A APPLIED=()
while IFS= read -r applied_file; do
  applied_file="${applied_file%$'\r'}"
  if [ -n "$applied_file" ]; then
    APPLIED["$applied_file"]=1
  fi
done <<< "$applied_output"

applied_count=0
skipped_count=0

for filename in "${MIGRATION_FILES[@]}"; do
  # Strict allowlist: never touch *.down.sql or unexpected filenames.
  if [[ "$filename" == *.down.sql ]] || [[ ! "$filename" =~ ^[a-zA-Z0-9._-]+\.up\.sql$ ]]; then
    echo "ERROR: Refusing unexpected migration filename: ${filename}" >&2
    exit 1
  fi

  if [ -n "${APPLIED[$filename]+x}" ]; then
    skipped_count=$((skipped_count + 1))
    continue
  fi

  file_path="${MIGRATIONS_DIR}/${filename}"
  if [ "$BASELINE" = true ]; then
    echo "[BASELINE] Marking applied (DDL skipped): ${filename}"
    psql_exec -q -c "INSERT INTO schema_migrations (filename) VALUES ('${filename}') ON CONFLICT (filename) DO NOTHING;"
  else
    echo "[APPLY] ${filename}"
    {
      printf 'BEGIN;\n'
      cat "$file_path"
      printf "\nINSERT INTO schema_migrations (filename) VALUES ('%s') ON CONFLICT (filename) DO NOTHING;\nCOMMIT;\n" "$filename"
    } | psql_exec -q
  fi
  applied_count=$((applied_count + 1))
done

if [ "$BASELINE" = true ]; then
  echo "[INFO] Baseline complete: ${applied_count} marked applied, ${skipped_count} already recorded."
else
  echo "[INFO] Migrations complete: ${applied_count} applied, ${skipped_count} already up to date."
fi
