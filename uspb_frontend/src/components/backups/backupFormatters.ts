import axios from "axios";
import { ApiResponse, BackupStatus, BackupTriggerType, OffsiteStatus } from "@/types";

const COLOMBO_FORMATTER = new Intl.DateTimeFormat("en-GB", {
  timeZone: "Asia/Colombo",
  year: "numeric",
  month: "short",
  day: "2-digit",
  hour: "2-digit",
  minute: "2-digit",
  hour12: true,
});

export function formatColomboDateTime(value?: string | null): string {
  if (!value) return "—";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return "—";
  return COLOMBO_FORMATTER.format(date);
}

export function formatBytes(bytes?: number | null): string {
  if (!bytes || bytes <= 0) return "0 B";
  const units = ["B", "KB", "MB", "GB", "TB"];
  const idx = Math.min(units.length - 1, Math.floor(Math.log(bytes) / Math.log(1024)));
  const scaled = bytes / Math.pow(1024, idx);
  return `${scaled >= 10 || idx === 0 ? scaled.toFixed(0) : scaled.toFixed(1)} ${units[idx]}`;
}

export function formatAgeHours(hours?: number | null): string {
  if (hours === null || hours === undefined || Number.isNaN(hours)) return "No backups yet";
  if (hours < 1) {
    const mins = Math.max(1, Math.round(hours * 60));
    return `${mins} min ago`;
  }
  if (hours < 48) {
    return `${hours.toFixed(hours < 10 ? 1 : 0)} hr ago`;
  }
  const days = Math.floor(hours / 24);
  return `${days} day${days === 1 ? "" : "s"} ago`;
}

export function formatUptime(seconds: number): string {
  if (!seconds || seconds < 0) return "Just started";
  const days = Math.floor(seconds / 86400);
  const hours = Math.floor((seconds % 86400) / 3600);
  const mins = Math.floor((seconds % 3600) / 60);
  if (days > 0) return `${days}d ${hours}h`;
  if (hours > 0) return `${hours}h ${mins}m`;
  return `${Math.max(1, mins)}m`;
}

export function scheduleExprToTime(expr: string): { time: string; isDaily: boolean } {
  const match = expr.trim().match(/^(\d{1,2})\s+(\d{1,2})\s+\*\s+\*\s+\*$/);
  if (!match) return { time: "02:00", isDaily: false };
  const minute = Number(match[1]);
  const hour = Number(match[2]);
  if (minute < 0 || minute > 59 || hour < 0 || hour > 23) {
    return { time: "02:00", isDaily: false };
  }
  return {
    time: `${String(hour).padStart(2, "0")}:${String(minute).padStart(2, "0")}`,
    isDaily: true,
  };
}

export function timeToScheduleExpr(time: string): string {
  const [rawHour, rawMinute] = time.split(":");
  const hour = Number(rawHour);
  const minute = Number(rawMinute);
  if (
    Number.isNaN(hour) ||
    Number.isNaN(minute) ||
    hour < 0 ||
    hour > 23 ||
    minute < 0 ||
    minute > 59
  ) {
    return "0 2 * * *";
  }
  return `${minute} ${hour} * * *`;
}

export function formatTriggerLabel(trigger: BackupTriggerType): string {
  switch (trigger) {
    case "SCHEDULED":
      return "Daily Auto";
    case "MANUAL":
      return "Manual";
    case "PRE_RESTORE":
      return "Safety Copy";
    case "PRE_DEPLOY":
      return "Before Update";
    case "UPLOADED":
      return "Uploaded File";
    default:
      return trigger;
  }
}

export function formatStatusBadge(status: BackupStatus): { label: string; className: string } {
  switch (status) {
    case "VERIFIED":
      return {
        label: "Ready & Checked",
        className: "bg-emerald-50 text-emerald-800 border-emerald-200",
      };
    case "RESTORED":
      return {
        label: "Restored",
        className: "bg-sky-50 text-sky-800 border-sky-200",
      };
    case "RUNNING":
      return {
        label: "In Progress",
        className: "bg-amber-50 text-amber-800 border-amber-200",
      };
    case "FAILED":
      return {
        label: "Failed",
        className: "bg-red-50 text-[#800000] border-red-200",
      };
    default:
      return {
        label: status,
        className: "bg-[#faf4f3] text-[#5a413d] border-[#dcc6c4]",
      };
  }
}

export function formatOffsiteBadge(status: OffsiteStatus): { label: string; className: string } {
  switch (status) {
    case "SYNCED":
      return {
        label: "Saved Online",
        className: "bg-emerald-50 text-emerald-800 border-emerald-200",
      };
    case "PENDING":
      return {
        label: "Waiting to Upload",
        className: "bg-amber-50 text-amber-800 border-amber-200",
      };
    case "FAILED":
      return {
        label: "Upload Failed",
        className: "bg-red-50 text-[#800000] border-red-200",
      };
    case "DELETED":
      return {
        label: "Expired / Removed",
        className: "bg-[#f5f5f5] text-[#666] border-[#ddd]",
      };
    case "DISABLED":
    default:
      return {
        label: "Local Only",
        className: "bg-[#faf4f3] text-[#8a5a58] border-[#dcc6c4]",
      };
  }
}

export async function extractBackupErrorMessage(
  err: unknown,
  fallback: string
): Promise<string> {
  if (axios.isAxiosError<ApiResponse | Blob>(err)) {
    const data = err.response?.data;
    if (data instanceof Blob) {
      try {
        const text = await data.text();
        const parsed = JSON.parse(text) as ApiResponse;
        if (parsed.error) return parsed.error;
        if (parsed.message) return parsed.message;
      } catch {
        // Ignore unparseable blob error payload and fall back below.
      }
    } else if (data && typeof data === "object") {
      if (data.error) return data.error;
      if (data.message) return data.message;
    }
    if (err.response?.status === 413) {
      return "This backup file is larger than the allowed upload limit.";
    }
    if (err.response?.status === 503) {
      return err.message || "This feature is temporarily unavailable.";
    }
  }
  if (err instanceof Error && err.message) {
    return err.message;
  }
  return fallback;
}
