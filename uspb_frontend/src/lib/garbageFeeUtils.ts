/**
 * Shared security, validation, and Sri Lanka locale helpers for Garbage Fee Management.
 */

export function escapeHtml(value: unknown): string {
  if (value === null || value === undefined) return "";
  return String(value)
    .replace(/&/g, "&amp;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;")
    .replace(/"/g, "&quot;")
    .replace(/'/g, "&#39;");
}

export function getColomboToday(): string {
  return new Intl.DateTimeFormat("en-CA", {
    timeZone: "Asia/Colombo",
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
  }).format(new Date());
}

export function getColomboYear(): number {
  return Number(getColomboToday().slice(0, 4));
}

export function formatColomboDate(iso?: string | null): string {
  if (!iso) return "—";
  const match = /^(\d{4})-(\d{2})-(\d{2})/.exec(iso.trim());
  if (!match) return iso;
  const [, y, m, d] = match;
  const months = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"];
  const monthIdx = Number(m) - 1;
  if (monthIdx < 0 || monthIdx > 11) return iso;
  return `${d} ${months[monthIdx]} ${y}`;
}

export function formatLkrSafe(amount: number): string {
  const cents = Math.round((Number.isFinite(amount) ? amount : 0) * 100);
  const value = cents / 100;
  return `LKR ${value.toLocaleString("en-LK", {
    minimumFractionDigits: 2,
    maximumFractionDigits: 2,
  })}`;
}

export function isValidOptionalNic(nic: string): boolean {
  const cleaned = nic.trim();
  if (!cleaned) return true;
  return /^\d{9}[VXvx]$/.test(cleaned) || /^\d{12}$/.test(cleaned);
}

export function normalizePhone(phone: string): string {
  return phone.replace(/[\s\-()]/g, "");
}

export function isValidPhoneNumber(phone: string): boolean {
  const cleaned = normalizePhone(phone);
  return /^\+?\d{9,15}$/.test(cleaned);
}

export function sanitizeTelHref(phone?: string | null): string | undefined {
  if (!phone) return undefined;
  const cleaned = phone.replace(/[^\d+]/g, "");
  if (!cleaned || !/\d/.test(cleaned)) return undefined;
  return `tel:${cleaned.startsWith("+") ? "+" + cleaned.slice(1).replace(/\+/g, "") : cleaned.replace(/\+/g, "")}`;
}

export function isValidMoneyInput(raw: string, allowZero = false): { ok: boolean; value: number; error?: string } {
  const trimmed = raw.trim();
  if (!trimmed || !/^\d+(\.\d{1,2})?$/.test(trimmed)) {
    return { ok: false, value: 0, error: "Enter a valid amount with up to 2 decimal places." };
  }
  const value = Number(trimmed);
  if (!Number.isFinite(value) || value > 9999999999.99) {
    return { ok: false, value: 0, error: "Amount is out of allowed range." };
  }
  if (!allowZero && value <= 0) {
    return { ok: false, value: 0, error: "Amount must be greater than LKR 0.00." };
  }
  return { ok: true, value };
}

export function extractApiError(err: unknown, fallback: string): string {
  if (typeof err === "object" && err !== null && "response" in err) {
    const resp = (err as { response?: { status?: number; data?: { error?: string; message?: string } } }).response;
    if (resp?.status === 503) {
      return resp.data?.error || "Portal is briefly unavailable (maintenance or restore in progress). Please retry shortly.";
    }
    if (resp?.data?.error) return resp.data.error;
    if (resp?.data?.message) return resp.data.message;
  }
  if (err instanceof Error && err.message) return err.message;
  return fallback;
}
