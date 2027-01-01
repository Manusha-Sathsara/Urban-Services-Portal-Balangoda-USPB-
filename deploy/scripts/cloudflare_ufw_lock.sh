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

# Compute diff against existing tagged Cloudflare rules so unchanged rules are NEVER deleted.
ufw status numbered > "${TMP_DIR}/ufw-status.txt"
python3 - \
  "${TMP_DIR}/validated-v4" \
  "${TMP_DIR}/validated-v6" \
  "${TMP_DIR}/ufw-status.txt" \
  "${TMP_DIR}/to-add.txt" \
  "${TMP_DIR}/to-delete.txt" \
  "$RULE_COMMENT" <<'PY'
import ipaddress
import re
import sys

v4_path, v6_path, status_path, add_path, del_path, rule_comment = sys.argv[1:7]

desired_list = []
desired_set = set()
for p in (v4_path, v6_path):
    with open(p, "r", encoding="utf-8") as fh:
        for raw in fh:
            cidr = raw.strip()
            if not cidr:
                continue
            canonical = str(ipaddress.ip_network(cidr, strict=False))
            for port in ("80", "443"):
                key = (canonical, port)
                if key not in desired_set:
                    desired_set.add(key)
                    desired_list.append(key)

rule_re = re.compile(
    r"^\[\s*(\d+)\]\s+(80|443)/tcp(?:\s+\(v6\))?\s+ALLOW IN\s+(\S+)\s+#\s*"
    + re.escape(rule_comment)
    + r"\s*$"
)

existing_kept = set()
stale_rule_nums = []
with open(status_path, "r", encoding="utf-8") as fh:
    for line in fh:
        m = rule_re.match(line.rstrip("\r\n"))
        if not m:
            continue
        rule_num = int(m.group(1))
        port = m.group(2)
        src = m.group(3)
        try:
            canonical = str(ipaddress.ip_network(src, strict=False))
        except ValueError:
            # Unrecognized source under our comment tag: treat as stale.
            stale_rule_nums.append(rule_num)
            continue
        key = (canonical, port)
        if key in desired_set and key not in existing_kept:
            existing_kept.add(key)
        else:
            stale_rule_nums.append(rule_num)

to_add = [item for item in desired_list if item not in existing_kept]
stale_rule_nums.sort(reverse=True)

with open(add_path, "w", encoding="utf-8") as fh:
    for cidr, port in to_add:
        fh.write(f"{cidr} {port}\n")

with open(del_path, "w", encoding="utf-8") as fh:
    for num in stale_rule_nums:
        fh.write(f"{num}\n")

print(
    f"[INFO] UFW diff: {len(existing_kept)} unchanged (kept), "
    f"{len(to_add)} to add, {len(stale_rule_nums)} stale to delete."
)
PY

# Add missing Cloudflare rules BEFORE removing any stale rules so traffic is never dropped.
while IFS=' ' read -r cidr port; do
  [ -n "$cidr" ] && [ -n "$port" ] || continue
  ufw allow proto tcp from "$cidr" to any port "$port" comment "$RULE_COMMENT" >/dev/null
done < "${TMP_DIR}/to-add.txt"

# Delete ONLY stale (or duplicate) tagged rules in descending rule-number order.
while IFS= read -r num; do
  [ -n "$num" ] || continue
  ufw --force delete "$num" >/dev/null || true
done < "${TMP_DIR}/to-delete.txt"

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
