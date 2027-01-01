/**
 * PaymentStatusBadge — Reusable badge for payment status.
 * Guards against unexpected or legacy status strings so tables never crash.
 */

interface PaymentStatusBadgeProps {
  status: string;
}

const badgeStyles: Record<string, { bg: string; text: string; label: string }> = {
  paid: {
    bg: "bg-emerald-100",
    text: "text-emerald-800",
    label: "Paid",
  },
  unpaid: {
    bg: "bg-amber-100",
    text: "text-amber-800",
    label: "Unpaid",
  },
  overdue: {
    bg: "bg-red-100",
    text: "text-[#800000]",
    label: "Overdue",
  },
  reversed: {
    bg: "bg-slate-200",
    text: "text-slate-700",
    label: "Reversed",
  },
};

const fallbackStyle = {
  bg: "bg-slate-100",
  text: "text-slate-700",
  label: "Unknown",
};

export function PaymentStatusBadge({ status }: PaymentStatusBadgeProps) {
  const key = String(status ?? "").trim().toLowerCase();
  const { bg, text, label } = badgeStyles[key] ?? {
    ...fallbackStyle,
    label: key ? key.charAt(0).toUpperCase() + key.slice(1) : "Unknown",
  };
  return (
    <span
      className={`inline-block rounded-full px-2.5 py-0.5 text-xs font-semibold ${bg} ${text}`}
    >
      {label}
    </span>
  );
}
