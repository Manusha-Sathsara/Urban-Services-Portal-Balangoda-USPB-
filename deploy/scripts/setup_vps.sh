#!/usr/bin/env bash
# Idempotent Ubuntu 24.04 LTS VPS bootstrap and hardening script for USPB.
#
# Run once as root on a fresh VPS:
#   sudo bash setup_vps.sh
#
# Optional environment overrides:
#   DEPLOY_USER=deploy
#   APP_DIR=/opt/uspb
#   SSH_PORT=22
#   TIMEZONE=Asia/Colombo
#   SWAP_SIZE_GB=2
#
# IMPORTANT: Do NOT close your existing root SSH session until you confirm key-based
# SSH login as DEPLOY_USER works in a second terminal!

set -euo pipefail

if [ "$(id -u)" -ne 0 ]; then
  echo "ERROR: setup_vps.sh must be run as root (use sudo)." >&2
  exit 1
fi

DEPLOY_USER="${DEPLOY_USER:-deploy}"
APP_DIR="${APP_DIR:-/opt/uspb}"
SSH_PORT="${SSH_PORT:-22}"
TIMEZONE="${TIMEZONE:-Asia/Colombo}"
SWAP_SIZE_GB="${SWAP_SIZE_GB:-2}"

if [[ ! "$DEPLOY_USER" =~ ^[a-z_][a-z0-9_-]*$ ]]; then
  echo "ERROR: Invalid DEPLOY_USER: '${DEPLOY_USER}'" >&2
  exit 1
fi
if [[ ! "$APP_DIR" =~ ^/[a-zA-Z0-9._/-]+$ ]]; then
  echo "ERROR: Invalid APP_DIR: '${APP_DIR}'" >&2
  exit 1
fi
if [[ ! "$SSH_PORT" =~ ^[0-9]+$ ]] || [ "$SSH_PORT" -lt 1 ] || [ "$SSH_PORT" -gt 65535 ]; then
  echo "ERROR: Invalid SSH_PORT: '${SSH_PORT}'" >&2
  exit 1
fi
if [[ ! "$SWAP_SIZE_GB" =~ ^[0-9]+$ ]] || [ "$SWAP_SIZE_GB" -lt 1 ]; then
  echo "ERROR: Invalid SWAP_SIZE_GB: '${SWAP_SIZE_GB}'" >&2
  exit 1
fi

if [ -r /etc/os-release ]; then
  # shellcheck disable=SC1091
  . /etc/os-release
  if [ "${ID:-}" != "ubuntu" ] || [ "${VERSION_ID:-}" != "24.04" ]; then
    echo "[WARN] Expected Ubuntu 24.04 LTS, detected '${PRETTY_NAME:-unknown}'. Continuing..." >&2
  fi
fi

echo "========================================================================"
echo "USPB VPS Setup & Hardening"
echo "  User:     ${DEPLOY_USER}"
echo "  App dir:  ${APP_DIR}"
echo "  SSH port: ${SSH_PORT}"
echo "  Timezone: ${TIMEZONE}"
echo "WARNING: SSH root & password login will be disabled ONLY if"
echo "/home/${DEPLOY_USER}/.ssh/authorized_keys exists and is non-empty."
echo "Keep this session open until you verify key login in a NEW terminal!"
echo "========================================================================"

export DEBIAN_FRONTEND=noninteractive

echo "[1/9] Installing baseline packages..."
apt-get update -qq
apt-get install -y -qq \
  ca-certificates \
  curl \
  gnupg \
  lsb-release \
  ufw \
  fail2ban \
  chrony \
  unattended-upgrades \
  apt-listchanges \
  python3 \
  jq \
  tar \
  util-linux

echo "[2/9] Creating deploy user '${DEPLOY_USER}' and app directory '${APP_DIR}'..."
if ! id -u "$DEPLOY_USER" >/dev/null 2>&1; then
  adduser --disabled-password --gecos "" "$DEPLOY_USER"
fi
usermod -aG sudo "$DEPLOY_USER"

DEPLOY_HOME="/home/${DEPLOY_USER}"
mkdir -p "${DEPLOY_HOME}/.ssh"
chmod 0700 "${DEPLOY_HOME}/.ssh"
if [ ! -s "${DEPLOY_HOME}/.ssh/authorized_keys" ] && [ -s /root/.ssh/authorized_keys ]; then
  cp /root/.ssh/authorized_keys "${DEPLOY_HOME}/.ssh/authorized_keys"
  echo "[INFO] Copied /root/.ssh/authorized_keys to ${DEPLOY_HOME}/.ssh/authorized_keys."
fi
if [ -f "${DEPLOY_HOME}/.ssh/authorized_keys" ]; then
  chmod 0600 "${DEPLOY_HOME}/.ssh/authorized_keys"
fi
chown -R "${DEPLOY_USER}:${DEPLOY_USER}" "${DEPLOY_HOME}/.ssh"

mkdir -p "$APP_DIR"
chown -R "${DEPLOY_USER}:${DEPLOY_USER}" "$APP_DIR"

echo "[3/9] Installing Docker Engine and Compose plugin..."
if ! command -v docker >/dev/null 2>&1; then
  install -m 0755 -d /etc/apt/keyrings
  curl -fsSL https://download.docker.com/linux/ubuntu/gpg -o /etc/apt/keyrings/docker.asc
  chmod a+r /etc/apt/keyrings/docker.asc
  ARCH="$(dpkg --print-architecture)"
  CODENAME="$(. /etc/os-release && echo "${VERSION_CODENAME}")"
  echo "deb [arch=${ARCH} signed-by=/etc/apt/keyrings/docker.asc] https://download.docker.com/linux/ubuntu ${CODENAME} stable" \
    > /etc/apt/sources.list.d/docker.list
  apt-get update -qq
  apt-get install -y -qq docker-ce docker-ce-cli containerd.io docker-buildx-plugin docker-compose-plugin
fi
systemctl enable --now docker
usermod -aG docker "$DEPLOY_USER"

echo "[4/9] Configuring timezone (${TIMEZONE}) and chrony NTP..."
timedatectl set-timezone "$TIMEZONE"
systemctl enable --now chrony

echo "[5/9] Checking RAM and configuring swap if RAM <= 4 GB..."
TOTAL_RAM_KB="$(awk '/MemTotal:/ {print $2}' /proc/meminfo)"
TOTAL_RAM_MB="$((TOTAL_RAM_KB / 1024))"
if [ "$TOTAL_RAM_MB" -le 4096 ]; then
  if swapon --show=NAME | grep -q .; then
    echo "[INFO] Swap already active (${TOTAL_RAM_MB} MB RAM); skipping swapfile creation."
  else
    if [ ! -f /swapfile ]; then
      fallocate -l "${SWAP_SIZE_GB}G" /swapfile || dd if=/dev/zero of=/swapfile bs=1M count="$((SWAP_SIZE_GB * 1024))" status=none
      chmod 0600 /swapfile
      mkswap /swapfile >/dev/null
    fi
    swapon /swapfile
    if ! grep -qE '^/swapfile[[:space:]]' /etc/fstab; then
      echo '/swapfile none swap sw 0 0' >> /etc/fstab
    fi
    echo "[INFO] Enabled ${SWAP_SIZE_GB}G /swapfile for ${TOTAL_RAM_MB} MB RAM host."
  fi
  printf 'vm.swappiness=10\n' > /etc/sysctl.d/99-uspb-swap.conf
  sysctl -q -p /etc/sysctl.d/99-uspb-swap.conf
else
  echo "[INFO] Host has ${TOTAL_RAM_MB} MB RAM (> 4096 MB); skipping automatic swapfile."
fi

echo "[6/9] Configuring UFW firewall (22/80/443)..."
ufw default deny incoming >/dev/null
ufw default allow outgoing >/dev/null
ufw allow "${SSH_PORT}/tcp" comment 'SSH' >/dev/null
ufw allow 80/tcp comment 'HTTP' >/dev/null
ufw allow 443/tcp comment 'HTTPS' >/dev/null
ufw --force enable >/dev/null
ufw status verbose

echo "[7/9] Configuring fail2ban SSH jail..."
cat > /etc/fail2ban/jail.d/uspb-sshd.local <<EOF
[sshd]
enabled = true
port = ${SSH_PORT}
backend = systemd
maxretry = 5
findtime = 10m
bantime = 1h
EOF
systemctl enable --now fail2ban
systemctl restart fail2ban

echo "[8/9] Configuring SSH key-only hardening..."
if [ -s "${DEPLOY_HOME}/.ssh/authorized_keys" ]; then
  cat > /etc/ssh/sshd_config.d/99-uspb-hardening.conf <<EOF
PermitRootLogin no
PasswordAuthentication no
KbdInteractiveAuthentication no
ChallengeResponseAuthentication no
PubkeyAuthentication yes
PermitEmptyPasswords no
X11Forwarding no
AllowUsers ${DEPLOY_USER}
EOF
  if sshd -t; then
    systemctl reload ssh || systemctl reload sshd
    echo "[INFO] SSH hardening applied (root & password login disabled; key-only for '${DEPLOY_USER}')."
  else
    rm -f /etc/ssh/sshd_config.d/99-uspb-hardening.conf
    echo "ERROR: sshd -t failed; hardening drop-in removed to prevent lockout." >&2
    exit 1
  fi
else
  echo "[WARN] Skipping SSH hardening because ${DEPLOY_HOME}/.ssh/authorized_keys is missing or empty!" >&2
  echo "[WARN] Add your public key to ${DEPLOY_HOME}/.ssh/authorized_keys and re-run setup_vps.sh." >&2
fi

echo "[9/9] Enabling unattended security upgrades..."
cat > /etc/apt/apt.conf.d/20auto-upgrades <<'EOF'
APT::Periodic::Update-Package-Lists "1";
APT::Periodic::Unattended-Upgrade "1";
EOF
systemctl enable --now unattended-upgrades

echo "========================================================================"
echo "Setup complete! Next steps:"
echo "  1. BEFORE closing this session, verify SSH login in a new terminal:"
echo "       ssh -p ${SSH_PORT} ${DEPLOY_USER}@<vps-ip>"
echo "  2. Copy deploy/.env.prod.example to ${APP_DIR}/.env.prod (chmod 600) and fill in real secrets."
echo "  3. After first deploy starts PostgreSQL, run uspb_backend/migrations/bootstrap_db.sql as superuser."
echo "  4. Install the watchdog cron job for ${DEPLOY_USER} (every 15 minutes):"
echo "       */15 * * * * ${APP_DIR}/deploy/scripts/health_watchdog.sh >> /var/log/uspb-watchdog.log 2>&1"
echo "  5. Once Cloudflare proxy (orange cloud) is active, optionally run:"
echo "       sudo bash ${APP_DIR}/deploy/scripts/cloudflare_ufw_lock.sh"
echo "========================================================================"
