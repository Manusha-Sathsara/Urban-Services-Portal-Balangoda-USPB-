"use client";

import { useEffect } from "react";
import { X } from "lucide-react";
import { EnvCertStatus } from "@/types";

export function EnvCertStatusBadge({
  status,
  isRenewalDue,
  isExpired,
}: {
  status: EnvCertStatus;
  isRenewalDue?: boolean;
  isExpired?: boolean;
}) {
  if (status === "EXPIRED" || isExpired) {
    return (
      <span className="inline-flex items-center whitespace-nowrap rounded-full bg-orange-100 px-2.5 py-0.5 text-xs font-semibold text-orange-800 border border-orange-200">
        Expired
      </span>
    );
  }
  if (status === "APPROVED" && isRenewalDue) {
    return (
      <span className="inline-flex items-center whitespace-nowrap rounded-full bg-amber-100 px-2.5 py-0.5 text-xs font-semibold text-amber-800 border border-amber-200">
        Expiring Soon
      </span>
    );
  }
  switch (status) {
    case "APPROVED":
      return (
        <span className="inline-flex items-center whitespace-nowrap rounded-full bg-emerald-100 px-2.5 py-0.5 text-xs font-semibold text-emerald-800 border border-emerald-200">
          Approved
        </span>
      );
    case "UNDER_INSPECTION":
      return (
        <span className="inline-flex items-center whitespace-nowrap rounded-full bg-blue-100 px-2.5 py-0.5 text-xs font-semibold text-blue-800 border border-blue-200">
          Under Inspection
        </span>
      );
    case "REJECTED":
      return (
        <span className="inline-flex items-center whitespace-nowrap rounded-full bg-red-100 px-2.5 py-0.5 text-xs font-semibold text-red-800 border border-red-200">
          Rejected
        </span>
      );
    default:
      return (
        <span className="inline-flex items-center whitespace-nowrap rounded-full bg-[#f0e0df] px-2.5 py-0.5 text-xs font-semibold text-[#5a0000] border border-[#dcc6c4]">
          Pending
        </span>
      );
  }
}

export function EnvCertStatCard({
  label,
  value,
  hint,
  icon,
  accentClass = "text-[#5a0000]",
  onClick,
}: {
  label: string;
  value: number | string;
  hint?: string;
  icon: React.ReactNode;
  accentClass?: string;
  onClick?: () => void;
}) {
  const interactive = Boolean(onClick);
  const content = (
    <div className="flex items-start justify-between gap-3">
      <div className="min-w-0">
        <p className="text-xs font-semibold text-[#8a5a58]">{label}</p>
        <p className={`mt-1.5 text-2xl font-bold tracking-tight ${accentClass}`}>{value}</p>
        {hint && <p className="mt-1 text-xs text-[#6f5a58]">{hint}</p>}
      </div>
      <div className="flex h-10 w-10 shrink-0 items-center justify-center rounded-lg bg-[#faf4f3] border border-[#f0e6e5] text-[#800000]">
        {icon}
      </div>
    </div>
  );

  if (interactive) {
    return (
      <button
        type="button"
        onClick={onClick}
        className="w-full text-left rounded-xl border border-[#f0e6e5] bg-white p-4 shadow-2xs hover:border-[#dcc6c4] hover:bg-[#fcf8f7] transition-colors"
      >
        {content}
      </button>
    );
  }

  return (
    <div className="rounded-xl border border-[#f0e6e5] bg-white p-4 shadow-2xs">
      {content}
    </div>
  );
}

export function EnvCertDialog({
  title,
  subtitle,
  onClose,
  locked = false,
  variant = "modal",
  children,
  footer,
}: {
  title: string;
  subtitle?: string;
  onClose: () => void;
  locked?: boolean;
  variant?: "modal" | "drawer";
  children: React.ReactNode;
  footer?: React.ReactNode;
}) {
  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === "Escape" && !locked) {
        onClose();
      }
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [locked, onClose]);

  return (
    <div
      className={`fixed inset-0 z-50 flex bg-black/40 backdrop-blur-[2px] ${
        variant === "drawer" ? "justify-end" : "items-center justify-center p-4"
      }`}
      onClick={() => {
        if (!locked) onClose();
      }}
    >
      <div
        role="dialog"
        aria-modal="true"
        aria-label={title}
        onClick={(e) => e.stopPropagation()}
        className={`flex flex-col bg-white shadow-xl border border-[#dcc6c4] ${
          variant === "drawer"
            ? "h-full w-full max-w-2xl"
            : "max-h-[90vh] w-full max-w-lg rounded-xl overflow-hidden"
        }`}
      >
        <div className="flex items-start justify-between gap-4 border-b border-[#f0e6e5] px-6 py-4 bg-[#fcf8f7]">
          <div className="min-w-0">
            <h2 className="text-lg font-bold text-[#5a0000]">{title}</h2>
            {subtitle && <p className="mt-0.5 text-xs text-[#8a5a58]">{subtitle}</p>}
          </div>
          <button
            type="button"
            onClick={onClose}
            disabled={locked}
            aria-label="Close dialog"
            className="rounded-lg p-1.5 text-[#8a5a58] hover:bg-[#f0e0df] hover:text-[#5a0000] disabled:opacity-40 transition-colors"
          >
            <X className="h-5 w-5" />
          </button>
        </div>
        <div className="flex-1 overflow-y-auto px-6 py-5">{children}</div>
        {footer && (
          <div className="flex flex-wrap items-center justify-end gap-2.5 border-t border-[#f0e6e5] bg-[#fcf8f7] px-6 py-3.5">
            {footer}
          </div>
        )}
      </div>
    </div>
  );
}
