#!/usr/bin/env bash
# USPB production deploy script with pre-deploy backup, forward migrations, and automatic rollback.
#
# Usage:
#   deploy/scripts/deploy.sh <image-tag>
#
# Environment overrides (optional):
#   USPB_ENV_FILE      Path to .env.prod (default: <app_dir>/.env.prod)
#   USPB_COMPOSE_FILE  Path to docker-compose.prod.yml (default: <app_dir>/docker-compose.prod.yml)
#   USPB_LOCK_FILE     Path to flock lockfile (default: /tmp/uspb-deploy.lock)
#   HEALTH_TIMEOUT_SEC Health polling timeout in seconds (default: 60)

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
APP_DIR="$(cd "${SCRIPT_DIR}/../.." && pwd)"

ENV_FILE="${USPB_ENV_FILE:-${APP_DIR}/.env.prod}"
COMPOSE_FILE="${USPB_COMPOSE_FILE:-${APP_DIR}/docker-compose.prod.yml}"
CURRENT_TAG_FILE="${APP_DIR}/.current_tag"
LOCK_FILE="${USPB_LOCK_FILE:-/tmp/uspb-deploy.lock}"
HEALTH_TIMEOUT_SEC="${HEALTH_TIMEOUT_SEC:-60}"

if [ "$#" -ne 1 ]; then
  echo "Usage: $0 <image-tag>" >&2
  exit 1
fi

TARGET_TAG="$1"
if [[ ! "$TARGET_TAG" =~ ^[a-zA-Z0-9][a-zA-Z0-9._-]*$ ]]; then
  echo "ERROR: Invalid image tag format: '${TARGET_TAG}'" >&2
  exit 1
fi

if [ ! -f "$ENV_FILE" ]; then
  echo "ERROR: Environment file not found: ${ENV_FILE}" >&2
  exit 1
fi
if [ ! -f "$COMPOSE_FILE" ]; then
  echo "ERROR: Compose file not found: ${COMPOSE_FILE}" >&2
  exit 1
fi

# Prevent overlapping deployments.
exec 9>"$LOCK_FILE"
if ! flock -n 9; then
  echo "ERROR: Another deployment is currently running (lock held on ${LOCK_FILE})." >&2
  exit 1
fi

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

# Atomically update IMAGE_TAG inside .env.prod (if present) while preserving permissions.
update_env_image_tag() {
  local file="$1"
  local new_tag="$2"
  if ! grep -qE '^[[:space:]]*(export[[:space:]]+)?IMAGE_TAG=' "$file"; then
    return 0
  fi
  local tmp_file
  tmp_file="$(mktemp "$(dirname "$file")/.env.prod.tmp.XXXXXX")"
  chmod --reference="$file" "$tmp_file"
  awk -v tag="$new_tag" '
    /^[[:space:]]*(export[[:space:]]+)?IMAGE_TAG=/ { print "IMAGE_TAG=" tag; next }
    { print }
  ' "$file" > "$tmp_file"
  mv "$tmp_file" "$file"
}

write_current_tag() {
  local tag="$1"
  local tmp_file
  tmp_file="$(mktemp "${APP_DIR}/.current_tag.tmp.XXXXXX")"
  chmod 0644 "$tmp_file"
  printf '%s\n' "$tag" > "$tmp_file"
  mv "$tmp_file" "$CURRENT_TAG_FILE"
}

# Send operational alert via configured webhook and/or SMTP without echoing secrets.
send_alert() {
  local title="$1"
  local severity="$2"
  local message="$3"

  local webhook_url smtp_host smtp_port smtp_user smtp_password email_from email_to
  webhook_url="$(get_env_value "$ENV_FILE" "ALERT_WEBHOOK_URL" || true)"
  smtp_host="$(get_env_value "$ENV_FILE" "SMTP_HOST" || true)"
  smtp_port="$(get_env_value "$ENV_FILE" "SMTP_PORT" || true)"
  smtp_port="${smtp_port:-587}"
  smtp_user="$(get_env_value "$ENV_FILE" "SMTP_USER" || true)"
  smtp_password="$(get_env_value "$ENV_FILE" "SMTP_PASSWORD" || true)"
  email_from="$(get_env_value "$ENV_FILE" "ALERT_EMAIL_FROM" || true)"
  email_to="$(get_env_value "$ENV_FILE" "ALERT_EMAIL_TO" || true)"

  if [ -z "$webhook_url" ] && { [ -z "$smtp_host" ] || [ -z "$email_from" ] || [ -z "$email_to" ]; }; then
    return 0
  fi

  if ! command -v python3 >/dev/null 2>&1; then
    echo "[WARN] python3 not available; unable to send deploy alert." >&2
    return 0
  fi

  ALERT_TITLE="$title" \
  ALERT_SEVERITY="$severity" \
  ALERT_MESSAGE="$message" \
  ALERT_WEBHOOK_URL="$webhook_url" \
  SMTP_HOST="$smtp_host" \
  SMTP_PORT="$smtp_port" \
  SMTP_USER="$smtp_user" \
  SMTP_PASSWORD="$smtp_password" \
  ALERT_EMAIL_FROM="$email_from" \
  ALERT_EMAIL_TO="$email_to" \
  python3 - <<'PY' || echo "[WARN] Deploy alert delivery encountered an error." >&2
import datetime
import email.message
import json
import os
import smtplib
import ssl
import sys
import urllib.error
import urllib.request

title = os.environ["ALERT_TITLE"]
severity = os.environ["ALERT_SEVERITY"]
message = os.environ["ALERT_MESSAGE"]
tz = datetime.timezone(datetime.timedelta(hours=5, minutes=30))
timestamp = datetime.datetime.now(tz).isoformat(timespec="seconds")

webhook_url = os.environ.get("ALERT_WEBHOOK_URL", "").strip()
smtp_host = os.environ.get("SMTP_HOST", "").strip()
smtp_port_raw = os.environ.get("SMTP_PORT", "587").strip()
smtp_user = os.environ.get("SMTP_USER", "").strip()
smtp_password = os.environ.get("SMTP_PASSWORD", "")
email_from = os.environ.get("ALERT_EMAIL_FROM", "").strip()
email_to_raw = os.environ.get("ALERT_EMAIL_TO", "").strip()

had_error = False

if webhook_url:
    try:
        if not webhook_url.startswith(("http://", "https://")):
            raise ValueError("invalid webhook URL scheme")
        payload = json.dumps({
            "title": title,
            "severity": severity,
            "message": message,
            "timestamp": timestamp,
        }).encode("utf-8")
        req = urllib.request.Request(
            webhook_url,
            data=payload,
            headers={"Content-Type": "application/json"},
            method="POST",
        )
        with urllib.request.urlopen(req, timeout=10) as resp:
            if resp.status < 200 or resp.status >= 300:
                raise RuntimeError(f"HTTP {resp.status}")
    except Exception as exc:
        print(f"[WARN] Webhook alert failed: {exc.__class__.__name__}", file=sys.stderr)
        had_error = True

if smtp_host and email_from and email_to_raw:
    try:
        smtp_port = int(smtp_port_raw)
        recipients = [addr.strip() for addr in email_to_raw.split(",") if addr.strip()]
        if not recipients:
            raise ValueError("no valid recipients")
        msg = email.message.EmailMessage()
        msg["From"] = email_from
        msg["To"] = ", ".join(recipients)
        msg["Subject"] = f"[USPB {severity}] {title}"
        msg.set_content(
            f"Severity: {severity}\n"
            f"Timestamp: {timestamp}\n"
            f"Alert: {title}\n\n"
            f"{message}\n"
        )
        tls_ctx = ssl.create_default_context()
        if smtp_port == 465:
            with smtplib.SMTP_SSL(smtp_host, smtp_port, timeout=15, context=tls_ctx) as server:
                if smtp_user or smtp_password:
                    server.login(smtp_user, smtp_password)
                server.send_message(msg)
        else:
            with smtplib.SMTP(smtp_host, smtp_port, timeout=15) as server:
                if smtp_host.lower() not in ("localhost", "127.0.0.1", "::1"):
                    server.starttls(context=tls_ctx)
                if smtp_user or smtp_password:
                    server.login(smtp_user, smtp_password)
                server.send_message(msg)
    except Exception as exc:
        print(f"[WARN] SMTP alert failed: {exc.__class__.__name__}", file=sys.stderr)
        had_error = True

sys.exit(1 if had_error else 0)
PY
}

compose_with_tag() {
  local tag="$1"
  shift
  IMAGE_TAG="$tag" docker compose --env-file "$ENV_FILE" -f "$COMPOSE_FILE" "$@"
}

# Poll backend /api/v1/ready, frontend /, and caddy running status until timeout.
wait_for_stack_health() {
  local tag="$1"
  local timeout_sec="$2"
  local start_ts now_ts
  start_ts="$(date +%s)"

  echo "[INFO] Polling stack health (timeout: ${timeout_sec}s)..."
  while true; do
    local backend_ok=false
    local frontend_ok=false
    local caddy_ok=false

    if compose_with_tag "$tag" exec -T backend wget -qO- http://127.0.0.1:8080/api/v1/ready >/dev/null 2>&1; then
      backend_ok=true
    fi
    if compose_with_tag "$tag" exec -T frontend node -e \
      "fetch('http://127.0.0.1:3000/').then(r => process.exit(r.status < 500 ? 0 : 1)).catch(() => process.exit(1))" \
      >/dev/null 2>&1; then
      frontend_ok=true
    fi
    if [ -n "$(compose_with_tag "$tag" ps -q --status running caddy 2>/dev/null || true)" ]; then
      caddy_ok=true
    fi

    if [ "$backend_ok" = true ] && [ "$frontend_ok" = true ] && [ "$caddy_ok" = true ]; then
      echo "[INFO] Health check passed (backend=/api/v1/ready, frontend=/, caddy=running)."
      return 0
    fi

    now_ts="$(date +%s)"
    if [ "$((now_ts - start_ts))" -ge "$timeout_sec" ]; then
      echo "[ERROR] Health check timed out after ${timeout_sec}s (backend=${backend_ok}, frontend=${frontend_ok}, caddy=${caddy_ok})." >&2
      return 1
    fi
    sleep 3
  done
}

wait_for_postgres() {
  local tag="$1"
  local timeout_sec="$2"
  local start_ts now_ts
  start_ts="$(date +%s)"

  local pg_super db_name
  pg_super="$(get_env_value "$ENV_FILE" "POSTGRES_SUPERUSER" || true)"
  pg_super="${pg_super:-postgres}"
  db_name="$(get_env_value "$ENV_FILE" "DB_NAME" || true)"
  db_name="${db_name:-uspb_auth_db}"

  echo "[INFO] Waiting for PostgreSQL readiness..."
  while true; do
    if compose_with_tag "$tag" exec -T postgres pg_isready -U "$pg_super" -d "$db_name" >/dev/null 2>&1; then
      echo "[INFO] PostgreSQL is ready."
      return 0
    fi
    now_ts="$(date +%s)"
    if [ "$((now_ts - start_ts))" -ge "$timeout_sec" ]; then
      echo "[ERROR] PostgreSQL failed to become ready within ${timeout_sec}s." >&2
      return 1
    fi
    sleep 2
  done
}

print_recent_logs() {
  local tag="$1"
  echo "--- Recent backend logs ---" >&2
  compose_with_tag "$tag" logs --tail=50 backend >&2 || true
  echo "--- Recent frontend logs ---" >&2
  compose_with_tag "$tag" logs --tail=50 frontend >&2 || true
}

PREVIOUS_TAG=""
if [ -f "$CURRENT_TAG_FILE" ]; then
  PREVIOUS_TAG="$(tr -d '[:space:]' < "$CURRENT_TAG_FILE")"
fi

BACKEND_RUNNING_CID="$(compose_with_tag "$TARGET_TAG" ps -q --status running backend 2>/dev/null || true)"

if [ -z "$PREVIOUS_TAG" ] || [ -z "$BACKEND_RUNNING_CID" ]; then
  # ----------------------------------------------------------------------------
  # Greenfield first deploy
  # ----------------------------------------------------------------------------
  echo "[INFO] Greenfield first deploy detected (no previous tag or backend not running)."
  echo "[INFO] Skipping PRE_DEPLOY backup for first boot. Target tag: ${TARGET_TAG}"

  compose_with_tag "$TARGET_TAG" up -d postgres
  if ! wait_for_postgres "$TARGET_TAG" 60; then
    send_alert "Greenfield deploy failed" "CRITICAL" "PostgreSQL failed to become ready while deploying tag ${TARGET_TAG}."
    exit 1
  fi

  DB_USER="$(get_env_value "$ENV_FILE" "DB_USER" || true)"
  DB_USER="${DB_USER:-uspb_app}"
  DB_PASSWORD="$(get_env_value "$ENV_FILE" "DB_PASSWORD" || true)"
  DB_NAME="$(get_env_value "$ENV_FILE" "DB_NAME" || true)"
  DB_NAME="${DB_NAME:-uspb_auth_db}"

  if [ -z "$DB_PASSWORD" ] || ! PGPASSWORD="$DB_PASSWORD" IMAGE_TAG="$TARGET_TAG" \
      docker compose --env-file "$ENV_FILE" -f "$COMPOSE_FILE" \
      exec -T -e PGPASSWORD postgres psql -U "$DB_USER" -d "$DB_NAME" -tAc "SELECT 1" >/dev/null 2>&1; then
    echo "ERROR: Application role '${DB_USER}' cannot connect to '${DB_NAME}'." >&2
    echo "Before greenfield deploy, run uspb_backend/migrations/bootstrap_db.sql once as PostgreSQL superuser" >&2
    echo "and set matching passwords for uspb_app (DB_PASSWORD) and uspb_backup (BACKUP_DB_PASSWORD)." >&2
    exit 1
  fi
  echo "[INFO] Verified PostgreSQL connectivity as '${DB_USER}' on '${DB_NAME}' (ensure uspb_backup password matches BACKUP_DB_PASSWORD)."

  echo "[INFO] Pulling images for tag '${TARGET_TAG}'..."
  compose_with_tag "$TARGET_TAG" pull backend frontend

  echo "[INFO] Running forward migrations for tag '${TARGET_TAG}'..."
  bash "${SCRIPT_DIR}/migrate.sh" --env-file "$ENV_FILE" --compose-file "$COMPOSE_FILE" --image-tag "$TARGET_TAG"

  echo "[INFO] Starting backend, frontend, and caddy..."
  compose_with_tag "$TARGET_TAG" up -d backend frontend caddy

  if ! wait_for_stack_health "$TARGET_TAG" "$HEALTH_TIMEOUT_SEC"; then
    print_recent_logs "$TARGET_TAG"
    send_alert "Greenfield deploy failed" "CRITICAL" "Initial deploy of tag ${TARGET_TAG} failed health checks."
    exit 1
  fi

  write_current_tag "$TARGET_TAG"
  update_env_image_tag "$ENV_FILE" "$TARGET_TAG"
  echo "[INFO] Pruning dangling Docker images..."
  docker image prune -f >/dev/null
  echo "[INFO] Greenfield deployment of tag '${TARGET_TAG}' succeeded."
  exit 0
fi

# ------------------------------------------------------------------------------
# Subsequent deployment with mandatory PRE_DEPLOY backup & auto-rollback
# ------------------------------------------------------------------------------
if [[ ! "$PREVIOUS_TAG" =~ ^[a-zA-Z0-9][a-zA-Z0-9._-]*$ ]]; then
  echo "ERROR: Invalid value in ${CURRENT_TAG_FILE}: '${PREVIOUS_TAG}'" >&2
  exit 1
fi

echo "[INFO] Starting deployment: ${PREVIOUS_TAG} -> ${TARGET_TAG}"

echo "[INFO] Running mandatory PRE_DEPLOY backup before swapping..."
if ! compose_with_tag "$PREVIOUS_TAG" exec -T backend /app/uspb-server --run-backup; then
  echo "[ERROR] PRE_DEPLOY backup failed! Aborting deployment; current services left untouched on '${PREVIOUS_TAG}'." >&2
  send_alert "Deploy aborted: pre-deploy backup failed" "CRITICAL" \
    "Deployment ${PREVIOUS_TAG} -> ${TARGET_TAG} was aborted because the mandatory PRE_DEPLOY backup failed. Production remains on ${PREVIOUS_TAG}."
  exit 1
fi
echo "[INFO] PRE_DEPLOY backup completed and verified."

echo "[INFO] Pulling images for tag '${TARGET_TAG}'..."
if ! compose_with_tag "$TARGET_TAG" pull backend frontend; then
  echo "[ERROR] Failed to pull images for tag '${TARGET_TAG}'. Production remains on '${PREVIOUS_TAG}'." >&2
  send_alert "Deploy aborted: image pull failed" "CRITICAL" \
    "Deployment ${PREVIOUS_TAG} -> ${TARGET_TAG} failed while pulling images. Production remains on ${PREVIOUS_TAG}."
  exit 1
fi

echo "[INFO] Applying pending database migrations for tag '${TARGET_TAG}'..."
if ! bash "${SCRIPT_DIR}/migrate.sh" --env-file "$ENV_FILE" --compose-file "$COMPOSE_FILE" --image-tag "$TARGET_TAG"; then
  echo "[ERROR] Migration failed for tag '${TARGET_TAG}'. Aborting before container swap; production remains on '${PREVIOUS_TAG}'." >&2
  send_alert "Deploy aborted: migration failed" "CRITICAL" \
    "Deployment ${PREVIOUS_TAG} -> ${TARGET_TAG} failed during database migrations. Running containers remain on ${PREVIOUS_TAG}."
  exit 1
fi

echo "[INFO] Swapping backend and frontend containers to '${TARGET_TAG}'..."
swap_ok=true
if ! compose_with_tag "$TARGET_TAG" up -d --no-deps backend frontend; then
  echo "[ERROR] Failed to start containers for tag '${TARGET_TAG}'!" >&2
  swap_ok=false
fi
if [ "$swap_ok" = true ] && [ -z "$(compose_with_tag "$TARGET_TAG" ps -q --status running caddy 2>/dev/null || true)" ]; then
  echo "[INFO] Starting caddy reverse proxy..."
  if ! compose_with_tag "$TARGET_TAG" up -d --no-deps caddy; then
    echo "[ERROR] Failed to start caddy reverse proxy!" >&2
    swap_ok=false
  fi
fi

if [ "$swap_ok" = false ] || ! wait_for_stack_health "$TARGET_TAG" "$HEALTH_TIMEOUT_SEC"; then
  echo "[ERROR] New tag '${TARGET_TAG}' failed to start or pass health checks! Initiating automatic rollback to '${PREVIOUS_TAG}'..." >&2
  print_recent_logs "$TARGET_TAG"

  rollback_up_ok=true
  if ! compose_with_tag "$PREVIOUS_TAG" up -d --no-deps backend frontend; then
    rollback_up_ok=false
  fi

  if [ "$rollback_up_ok" = true ] && wait_for_stack_health "$PREVIOUS_TAG" "$HEALTH_TIMEOUT_SEC"; then
    rollback_status="Rollback to ${PREVIOUS_TAG} succeeded and passed health checks."
    echo "[INFO] ${rollback_status}" >&2
  else
    rollback_status="WARNING: Rollback to ${PREVIOUS_TAG} ALSO failed to start or pass health checks! Immediate manual intervention required."
    echo "[ERROR] ${rollback_status}" >&2
    print_recent_logs "$PREVIOUS_TAG"
  fi

  send_alert "Deploy failed and auto-rolled back" "CRITICAL" \
    "Deployment ${PREVIOUS_TAG} -> ${TARGET_TAG} failed. ${rollback_status}"
  exit 1
fi

write_current_tag "$TARGET_TAG"
update_env_image_tag "$ENV_FILE" "$TARGET_TAG"

# Only remove dangling (<none>) images; keep the previous tagged image cached for fast rollback.
echo "[INFO] Pruning dangling Docker images..."
docker image prune -f >/dev/null

echo "[INFO] Deployment succeeded: now running tag '${TARGET_TAG}' (previous: '${PREVIOUS_TAG}')."
