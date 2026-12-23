#!/usr/bin/env bash
# Restricts UFW HTTP/HTTPS (80/443) ingress strictly to official Cloudflare IPv4/IPv6 ranges.
#
# Fail-closed design: downloads and validates every CIDR before touching any existing UFW rule.
# Re-run periodically (e.g., monthly cron) to keep Cloudflare IP ranges current.
#
# Usage:
#   sudo bash deploy/scripts/cloudflare_ufw_lock.sh
#
# Optional environment override:
#   SSH_PORT=22  (ensures SSH remains permitted)

set -euo pipefail

if [ "$(id -u)" -ne 0 ]; then
  echo "ERROR: cloudflare_ufw_lock.sh must be run as root (use sudo)." >&2
  exit 1
fi

SSH_PORT="${SSH_PORT:-22}"
if [[ ! "$SSH_PORT" =~ ^[0-9]+$ ]] || [ "$SSH_PORT" -lt 1 ] || [ "$SSH_PORT" -gt 65535 ]; then
  echo "ERROR: Invalid SSH_PORT: '${SSH_PORT}'" >&2
  exit 1
fi

IPV4_URL="https://www.cloudflare.com/ips-v4"
IPV6_URL="https://www.cloudflare.com/ips-v6"
RULE_COMMENT="uspb-cloudflare-origin"

TMP_DIR="$(mktemp -d)"
cleanup() {
  rm -rf "$TMP_DIR"
}
trap cleanup EXIT

echo "[INFO] Downloading official Cloudflare IPv4 and IPv6 lists..."
if ! curl -fsSL --connect-timeout 10 --max-time 30 "$IPV4_URL" -o "${TMP_DIR}/ips-v4"; then
  echo "ERROR: Failed to download ${IPV4_URL}. Existing UFW rules were NOT modified." >&2
  exit 1
fi
if ! curl -fsSL --connect-timeout 10 --max-time 30 "$IPV6_URL" -o "${TMP_DIR}/ips-v6"; then
  echo "ERROR: Failed to download ${IPV6_URL}. Existing UFW rules were NOT modified." >&2
  exit 1
fi

# Strictly validate every CIDR using Python's ipaddress module before making any firewall change.
echo "[INFO] Validating downloaded CIDR ranges..."
python3 - "${TMP_DIR}/ips-v4" "${TMP_DIR}/ips-v6" "${TMP_DIR}/validated-v4" "${TMP_DIR}/validated-v6" <<'PY'
import ipaddress
import sys

in_v4, in_v6, out_v4, out_v6 = sys.argv[1:5]

def load_and_validate(path, expected_version, min_count):
    cidrs = []
    with open(path, "r", encoding="utf-8") as fh:
        for raw in fh:
            line = raw.strip()
            if not line:
                continue
            net = ipaddress.ip_network(line, strict=False)
            if net.version != expected_version:
                raise ValueError(f"Expected IPv{expected_version} CIDR, got: {line}")
            cidrs.append(str(net))
    if len(cidrs) < min_count:
        raise ValueError(
            f"Refusing suspiciously short IPv{expected_version} list ({len(cidrs)} < {min_count})"
        )
    return cidrs

v4_cidrs = load_and_validate(in_v4, 4, 10)
v6_cidrs = load_and_validate(in_v6, 6, 5)

with open(out_v4, "w", encoding="utf-8") as fh:
    fh.write("\n".join(v4_cidrs) + "\n")
with open(out_v6, "w", encoding="utf-8") as fh:
    fh.write("\n".join(v6_cidrs) + "\n")

print(f"[INFO] Validated {len(v4_cidrs)} IPv4 and {len(v6_cidrs)} IPv6 Cloudflare CIDRs.")
PY

# Always keep SSH open.
ufw allow "${SSH_PORT}/tcp" comment 'SSH' >/dev/null

# Track existing tagged Cloudflare rules so we can prune stale ones AFTER adding fresh rules
# (avoids dropping live traffic during an update).
mapfile -t OLD_RULE_NUMS < <(
  ufw status numbered \
    | awk -v tag="$RULE_COMMENT" '$0 ~ tag && match($0, /^\[[ ]*[0-9]+\]/) {
        s = substr($0, RSTART + 1, RLENGTH - 2);
        gsub(/ /, "", s);
        print s;
      }' \
    | sort -rn
)

# Wait until fresh rules are added, then remove old numbered entries (adding appends after them).
echo "[INFO] Adding fresh Cloudflare-only rules for ports 80/tcp and 443/tcp..."
while IFS= read -r cidr; do
  [ -n "$cidr" ] || continue
  ufw allow proto tcp from "$cidr" to any port 80 comment "$RULE_COMMENT" >/dev/null
  ufw allow proto tcp from "$cidr" to any port 443 comment "$RULE_COMMENT" >/dev/null
done < "${TMP_DIR}/validated-v4"

while IFS= read -r cidr; do
  [ -n "$cidr" ] || continue
  ufw allow proto tcp from "$cidr" to any port 80 comment "$RULE_COMMENT" >/dev/null
  ufw allow proto tcp from "$cidr" to any port 443 comment "$RULE_COMMENT" >/dev/null
done < "${TMP_DIR}/validated-v6"

# Remove previously tagged rules in descending order so rule numbers do not shift.
for num in "${OLD_RULE_NUMS[@]}"; do
  ufw --force delete "$num" >/dev/null || true
done

# Remove wide-open generic 80/tcp and 443/tcp allow rules if present.
ufw --force delete allow 80/tcp >/dev/null 2>&1 || true
ufw --force delete allow 443/tcp >/dev/null 2>&1 || true
# Handle v6 entries if added separately.
while IFS= read -r num; do
  [ -n "$num" ] || continue
  ufw --force delete "$num" >/dev/null || true
done < <(
  ufw status numbered \
    | awk '/^\[[ ]*[0-9]+\][[:space:]]+(80|443)\/tcp([[:space:]]+\(v6\))?[[:space:]]+ALLOW IN[[:space:]]+Anywhere([[:space:]]+\(v6\))?([[:space:]]+#.*)?$/ {
        if (match($0, /^\[[ ]*[0-9]+\]/)) {
          s = substr($0, RSTART + 1, RLENGTH - 2);
          gsub(/ /, "", s);
          print s;
        }
      }' \
    | sort -rn
)

ufw reload >/dev/null
echo "[INFO] UFW updated: ports 80/443 now allow Cloudflare IPv4/IPv6 ranges only."
ufw status verbose
