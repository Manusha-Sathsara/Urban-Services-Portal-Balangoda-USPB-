"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { AlertTriangle, ArrowRight, ShieldAlert } from "lucide-react";
import { useAuth } from "@/lib/auth";
import backupService from "@/services/backupService";
import { HealthWarning } from "@/types";

export const HEALTH_UPDATED_EVENT = "uspb:health-updated";

function filterActionableWarnings(list?: HealthWarning[] | null): HealthWarning[] {
  return (list || []).filter(
    (w) => w.severity === "CRITICAL" || w.severity === "WARNING"
  );
}

export function AdminHealthBanner() {
  const pathname = usePathname();
  const { user } = useAuth();
  const [warnings, setWarnings] = useState<HealthWarning[]>([]);
  const [refreshTick, setRefreshTick] = useState(0);

  useEffect(() => {
    const onHealthUpdated = (event: Event) => {
      const customEvent = event as CustomEvent<HealthWarning[] | undefined>;
      if (Array.isArray(customEvent.detail)) {
        setWarnings(filterActionableWarnings(customEvent.detail));
        return;
      }
      setRefreshTick((tick) => tick + 1);
    };
    window.addEventListener(HEALTH_UPDATED_EVENT, onHealthUpdated);
    return () => window.removeEventListener(HEALTH_UPDATED_EVENT, onHealthUpdated);
  }, []);

  useEffect(() => {
    if (user?.role !== "ADMIN") return;
    let active = true;

    backupService
      .getSystemHealth()
      .then((report) => {
        if (!active) return;
        setWarnings(filterActionableWarnings(report.warnings));
      })
      .catch(() => {
        // Fail silently so navigation is never disrupted if health cannot be checked.
      });

    return () => {
      active = false;
    };
  }, [user?.role, refreshTick]);

  if (user?.role !== "ADMIN" || warnings.length === 0 || pathname === "/admin/backups") {
    return null;
  }

  const criticalWarnings = warnings.filter((w) => w.severity === "CRITICAL");
  const isCritical = criticalWarnings.length > 0;
  const primary = isCritical ? criticalWarnings[0] : warnings[0];
  const extraCount = warnings.length - 1;

  return (
    <div
      role="status"
      className={`flex flex-col gap-2 px-4 py-2.5 text-xs sm:flex-row sm:items-center sm:justify-between md:px-8 ${
        isCritical
          ? "bg-[#800000] text-white"
          : "border-b border-[#fbbf24] bg-[#fff8e1] text-[#5a3a00]"
      }`}
    >
      <div className="flex items-start gap-2.5 sm:items-center min-w-0">
        {isCritical ? (
          <ShieldAlert className="h-4 w-4 shrink-0 text-[#fbbf24] mt-0.5 sm:mt-0" strokeWidth={1.8} />
        ) : (
          <AlertTriangle className="h-4 w-4 shrink-0 text-[#b45309] mt-0.5 sm:mt-0" strokeWidth={1.8} />
        )}
        <p className="min-w-0 leading-snug">
          <span className="font-semibold">{primary.title}:</span>{" "}
          <span>{primary.message}</span>
          {extraCount > 0 && (
            <span className="ml-1.5 font-medium opacity-90">
              (+{extraCount} more notice{extraCount === 1 ? "" : "s"})
            </span>
          )}
        </p>
      </div>

      <Link
        href="/admin/backups"
        className={`inline-flex shrink-0 items-center gap-1 self-start rounded-md px-3 py-1 text-xs font-semibold transition-colors sm:self-auto ${
          isCritical
            ? "bg-white text-[#5a0000] hover:bg-[#fcf8f7]"
            : "border border-[#d97706]/40 bg-white text-[#5a3a00] hover:bg-[#fef3c7]"
        }`}
      >
        <span>Open Backups &amp; Health</span>
        <ArrowRight className="h-3.5 w-3.5" strokeWidth={1.8} />
      </Link>
    </div>
  );
}

export default AdminHealthBanner;
