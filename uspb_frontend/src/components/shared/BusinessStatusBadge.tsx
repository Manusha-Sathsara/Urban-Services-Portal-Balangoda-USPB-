/**
 * BusinessStatusBadge — Reusable badge for business active/inactive status.
 * Guards against unexpected status strings so tables never crash.
 */

export type BusinessStatus = "active" | "inactive";

interface BusinessStatusBadgeProps {
  status: string;
}

const badgeStyles: Record<string, { bg: string; text: string; dot: string; label: string }> = {
  active: {
    bg: "bg-emerald-100",
    text: "text-emerald-800",
    dot: "bg-emerald-500",
    label: "Active",
  },
  inactive: {
    bg: "bg-[#f0e0df]",
    text: "text-[#5a0000]",
    dot: "bg-[#8a5a58]",
    label: "Inactive",
  },
};

export function BusinessStatusBadge({ status }: BusinessStatusBadgeProps) {
  const key = String(status ?? "").trim().toLowerCase();
  const { bg, text, dot, label } = badgeStyles[key] ?? {
    bg: "bg-slate-100",
    text: "text-slate-700",
    dot: "bg-slate-400",
    label: key ? key.charAt(0).toUpperCase() + key.slice(1) : "Unknown",
  };
  return (
    <span
      className={`inline-flex items-center gap-1.5 rounded-full px-2.5 py-0.5 text-xs font-semibold ${bg} ${text}`}
    >
      <span className={`w-1.5 h-1.5 rounded-full ${dot} shrink-0`} aria-hidden="true" />
      {label}
    </span>
  );
}
