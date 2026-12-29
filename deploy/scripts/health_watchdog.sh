#!/usr/bin/env bash
# USPB independent health & backup watchdog (designed for cron every 15 minutes).
#
# Cron example:
#   */15 * * * * /opt/uspb/deploy/scripts/health_watchdog.sh >> /var/log/uspb-watchdog.log 2>&1
#
# Checks (independently throttled to max 1 alert per 6 hours per condition):
#   1. Core Docker containers running: postgres, backend, frontend, caddy
#   2. Backend readiness endpoint: http://127.0.0.1:8080/api/v1/ready
#   3. Disk usage > 80% (override via WATCHDOG_DISK_THRESHOLD_PCT)
#   4. Newest *.uspb.enc backup archive age > 26h inside uspb_backups volume
#      (works even if the Go backend container is stopped or crashed!)

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
APP_DIR="$(cd "${SCRIPT_DIR}/../.." && pwd)"

ENV_FILE="${USPB_ENV_FILE:-${APP_DIR}/.env.prod}"
COMPOSE_FILE="${USPB_COMPOSE_FILE:-${APP_DIR}/docker-compose.prod.yml}"
STATE_DIR="${WATCHDOG_STATE_DIR:-/tmp/uspb-watchdog-state}"
LOCK_FILE="${WATCHDOG_LOCK_FILE:-/tmp/uspb-watchdog.lock}"
THROTTLE_SECONDS="${WATCHDOG_THROTTLE_SECONDS:-21600}" # 6 hours
DISK_THRESHOLD_PCT="${WATCHDOG_DISK_THRESHOLD_PCT:-80}"
BACKUP_MAX_AGE_HOURS="${WATCHDOG_BACKUP_MAX_AGE_HOURS:-26}"
BACKUP_INSPECT_IMAGE="${WATCHDOG_BACKUP_INSPECT_IMAGE:-postgres:18-alpine}"

mkdir -p "$STATE_DIR"
chmod 0700 "$STATE_DIR"

exec 9>"$LOCK_FILE"
if ! flock -n 9; then
  echo "[INFO] $(date -Is) Previous watchdog run still active; exiting."
  exit 0
fi

# Safely read a single key from a dotenv file without sourcing or eval.
get_env_value() {
  local file="$1"
  local target_key="$2"
  local line key val
  [ -f "$file" ] || return 1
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

# Send alert via webhook and/or SMTP (works even when Go backend is dead).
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
    echo "[WARN] $(date -Is) No alert channel configured for [${severity}] ${title}: ${message}" >&2
    return 0
  fi

  if ! command -v python3 >/dev/null 2>&1; then
    echo "[WARN] $(date -Is) python3 unavailable; cannot deliver alert [${severity}] ${title}." >&2
    return 1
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
  python3 - <<'PY'
import datetime
import email.message
import json
import os
import smtplib
import ssl
import sys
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

NOW_TS="$(date +%s)"
HAS_FAILURE=false
HOST_LABEL="$(hostname -s 2>/dev/null || hostname)"

record_failure() {
  local key="$1"
  local severity="$2"
  local title="$3"
  local message="$4"
  local state_file="${STATE_DIR}/${key}.last_alert"
  local last_ts=0

  HAS_FAILURE=true
  echo "[FAIL] $(date -Is) [${key}] ${title}: ${message}" >&2

  if [ -f "$state_file" ]; then
    last_ts="$(tr -d '[:space:]' < "$state_file" || echo 0)"
    [[ "$last_ts" =~ ^[0-9]+$ ]] || last_ts=0
  fi

  if [ "$((NOW_TS - last_ts))" -ge "$THROTTLE_SECONDS" ]; then
    if send_alert "${title} (${HOST_LABEL})" "$severity" "$message"; then
      printf '%s\n' "$NOW_TS" > "$state_file"
    fi
  else
    echo "[INFO] $(date -Is) [${key}] Alert throttled (last sent $((NOW_TS - last_ts))s ago)."
  fi
}

record_recovery() {
  local key="$1"
  local title="$2"
  local state_file="${STATE_DIR}/${key}.last_alert"
  if [ -f "$state_file" ]; then
    rm -f "$state_file"
    echo "[RECOVERED] $(date -Is) [${key}] ${title}"
    send_alert "Recovered: ${title} (${HOST_LABEL})" "INFO" \
      "Watchdog check '${key}' is healthy again on ${HOST_LABEL}." || true
  fi
}

compose() {
  docker compose --env-file "$ENV_FILE" -f "$COMPOSE_FILE" "$@"
}

if [ ! -f "$ENV_FILE" ] || [ ! -f "$COMPOSE_FILE" ]; then
  record_failure "config_missing" "CRITICAL" "Watchdog config missing" \
    "Expected ${ENV_FILE} and ${COMPOSE_FILE} to exist on ${HOST_LABEL}."
  exit 1
fi

# Check 3: Disk usage (runs even if Docker daemon is down).
disk_pct="$(df -P / | awk 'NR==2 {gsub(/%/, "", $5); print $5}')"
if [[ "$disk_pct" =~ ^[0-9]+$ ]] && [ "$disk_pct" -gt "$DISK_THRESHOLD_PCT" ]; then
  record_failure "disk_root" "WARNING" "High disk usage on /" \
    "Root filesystem usage is ${disk_pct}% (threshold: >${DISK_THRESHOLD_PCT}%)."
else
  record_recovery "disk_root" "Root filesystem disk usage"
fi

# Check Docker daemon reachability before container/volume checks.
if ! docker info >/dev/null 2>&1; then
  record_failure "docker_daemon" "CRITICAL" "Docker daemon unreachable" \
    "The Docker daemon did not respond to 'docker info' on ${HOST_LABEL}."
  exit 1
else
  record_recovery "docker_daemon" "Docker daemon reachability"
fi

# Check 1: Core containers running.
BACKEND_RUNNING=false
for svc in postgres backend frontend caddy; do
  cid="$(compose ps -q --status running "$svc" 2>/dev/null || true)"
  if [ -z "$cid" ]; then
    record_failure "container_${svc}" "CRITICAL" "Container not running: ${svc}" \
      "Service '${svc}' is not in running state in ${COMPOSE_FILE}."
  else
    record_recovery "container_${svc}" "Container ${svc} running"
    if [ "$svc" = "backend" ]; then
      BACKEND_RUNNING=true
    fi
  fi
done

# Check 2: Backend /api/v1/ready endpoint.
if [ "$BACKEND_RUNNING" = true ]; then
  if compose exec -T backend wget -qO- http://127.0.0.1:8080/api/v1/ready >/dev/null 2>&1; then
    record_recovery "backend_ready" "Backend /api/v1/ready"
  else
    record_failure "backend_ready" "CRITICAL" "Backend readiness check failed" \
      "GET http://127.0.0.1:8080/api/v1/ready failed inside the backend container."
  fi
fi

# Check 4: Newest *.uspb.enc backup archive age inside uspb_backups volume.
# Inspects the volume directly via an ephemeral read-only container so it works even if backend is dead.
resolve_backup_volume() {
  local vol=""
  local any_backend_cid
  any_backend_cid="$(compose ps -a -q backend 2>/dev/null || true)"
  if [ -n "$any_backend_cid" ]; then
    vol="$(docker inspect -f '{{range .Mounts}}{{if eq .Destination "/data/backups"}}{{.Name}}{{end}}{{end}}' "$any_backend_cid" 2>/dev/null || true)"
  fi
  if [ -z "$vol" ]; then
    local project_name
    project_name="$(basename "$APP_DIR" | tr '[:upper:]' '[:lower:]' | tr -cd 'a-z0-9_-')"
    vol="$(docker volume ls \
      --filter "label=com.docker.compose.project=${project_name}" \
      --filter "label=com.docker.compose.volume=uspb_backups" \
      --format '{{.Name}}' 2>/dev/null | head -n 1 || true)"
  fi
  if [ -z "$vol" ]; then
    vol="$(docker volume ls \
      --filter "label=com.docker.compose.volume=uspb_backups" \
      --format '{{.Name}}' 2>/dev/null | head -n 1 || true)"
  fi
  printf '%s' "$vol"
}

BACKUP_VOLUME="$(resolve_backup_volume)"
if [ -z "$BACKUP_VOLUME" ]; then
  record_failure "backup_age" "CRITICAL" "Backup volume not found" \
    "Could not locate Docker volume 'uspb_backups' to inspect backup freshness."
else
  # Read-only mount as root inside the ephemeral container so 0700 /data/backups is readable.
  newest_ts="$(docker run --rm --user 0:0 -v "${BACKUP_VOLUME}:/backups:ro" --entrypoint sh "$BACKUP_INSPECT_IMAGE" -c '
    ts=$(find /backups -maxdepth 2 -type f -name "*.uspb.enc" -exec stat -c "%Y" {} + 2>/dev/null | sort -rn | head -n 1)
    printf "%s\n" "${ts:-0}"
  ' 2>/dev/null || echo "ERR")"

  if [ "$newest_ts" = "ERR" ] || [[ ! "$newest_ts" =~ ^[0-9]+$ ]]; then
    record_failure "backup_age" "CRITICAL" "Backup freshness check failed" \
      "Failed to inspect *.uspb.enc files in volume '${BACKUP_VOLUME}'."
  elif [ "$newest_ts" -eq 0 ]; then
    record_failure "backup_age" "CRITICAL" "No encrypted backup archive found" \
      "No *.uspb.enc backup files were found in Docker volume '${BACKUP_VOLUME}'."
  else
    age_seconds="$((NOW_TS - newest_ts))"
    max_age_seconds="$((BACKUP_MAX_AGE_HOURS * 3600))"
    age_hours="$((age_seconds / 3600))"
    if [ "$age_seconds" -gt "$max_age_seconds" ]; then
      record_failure "backup_age" "CRITICAL" "Backup archive is stale" \
        "Newest *.uspb.enc archive in volume '${BACKUP_VOLUME}' is ${age_hours}h old (threshold: >${BACKUP_MAX_AGE_HOURS}h)."
    else
      record_recovery "backup_age" "Backup archive freshness"
    fi
  fi
fi

if [ "$HAS_FAILURE" = true ]; then
  exit 1
fi
echo "[OK] $(date -Is) All watchdog checks passed (disk=${disk_pct}%, backup_age_h=${age_hours:-n/a})."
