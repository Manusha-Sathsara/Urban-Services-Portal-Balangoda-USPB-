"use client";

import { Suspense, useCallback, useEffect, useState } from "react";
import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import {
  AlertCircle,
  AlertTriangle,
  CheckCircle2,
  ClipboardCheck,
  Edit3,
  Eye,
  FilePlus2,
  FileText,
  Printer,
  RefreshCw,
  Search,
  ShieldCheck,
} from "lucide-react";
import { EnvCertStatCard, EnvCertStatusBadge } from "@/components/envcert/EnvCertBadges";
import { EnvCertFormDrawer } from "@/components/envcert/EnvCertFormDrawer";
import {
  EnvCertDetailDrawer,
  RenewCertModal,
  StatusActionModal,
} from "@/components/envcert/EnvCertDetailModals";
import { useAuth } from "@/lib/auth";
import { extractApiError, formatColomboDate } from "@/lib/garbageFeeUtils";
import { isMissingSinhalaPrintFields, maskNicForList } from "@/lib/sinhalaUtils";
import envCertService from "@/services/envCertService";
import { EnvCertStats, EnvCertStatus, EnvironmentalCert } from "@/types";

type TabKey = "overview" | "applications" | "inspections" | "renewals";

const VALID_TABS: TabKey[] = ["overview", "applications", "inspections", "renewals"];

function parseTab(raw: string | null): TabKey {
  if (raw && (VALID_TABS as string[]).includes(raw)) {
    return raw as TabKey;
  }
  return "overview";
}

function EnvironmentalPortalContent() {
  const router = useRouter();
  const searchParams = useSearchParams();
  const { user } = useAuth();
  const isAdmin = user?.role === "ADMIN";
  const activeTab = parseTab(searchParams.get("tab"));

  const [certs, setCerts] = useState<EnvironmentalCert[]>([]);
  const [total, setTotal] = useState(0);
  const [stats, setStats] = useState<EnvCertStats>({
    total_applications: 0,
    pending_count: 0,
    inspecting_count: 0,
    approved_active: 0,
    expiring_soon_count: 0,
    expired_count: 0,
    rejected_count: 0,
  });
  const [loading, setLoading] = useState(true);
  const [fetchError, setFetchError] = useState<string | null>(null);
  const [banner, setBanner] = useState<{ kind: "success" | "error"; text: string } | null>(null);

  const [search, setSearch] = useState("");
  const [debouncedSearch, setDebouncedSearch] = useState("");
  const [statusFilter, setStatusFilter] = useState<EnvCertStatus | "">("");
  const [page, setPage] = useState(1);
  const [refreshTick, setRefreshTick] = useState(0);
  const [scanningExpiry, setScanningExpiry] = useState(false);

  const [formState, setFormState] = useState<{ mode: "create" | "edit"; cert?: EnvironmentalCert } | null>(null);
  const [detailCert, setDetailCert] = useState<EnvironmentalCert | null>(null);
  const [statusModal, setStatusModal] = useState<{ cert: EnvironmentalCert; target: EnvCertStatus } | null>(null);
  const [renewCert, setRenewCert] = useState<EnvironmentalCert | null>(null);

  useEffect(() => {
    const t = setTimeout(() => {
      setDebouncedSearch(search.trim());
      setPage(1);
    }, 300);
    return () => clearTimeout(t);
  }, [search]);

  useEffect(() => {
    let active = true;
    const loadData = async () => {
      setLoading(true);
      setFetchError(null);
      try {
        if (activeTab === "renewals") {
          const [expRes, statsRes] = await Promise.all([
            envCertService.listExpiringEnvCerts(90, page, 20),
            envCertService.getEnvCertStats(),
          ]);
          if (!active) return;
          setCerts(expRes.records || []);
          setTotal(expRes.total || 0);
          setStats(statsRes);
        } else {
          const effectiveStatus =
            activeTab === "inspections"
              ? statusFilter || "PENDING,UNDER_INSPECTION"
              : activeTab === "applications"
              ? statusFilter
              : "";
          const res = await envCertService.listEnvCerts({
            status: effectiveStatus,
            search: activeTab === "overview" ? "" : debouncedSearch,
            page: activeTab === "overview" ? 1 : page,
            limit: activeTab === "overview" ? 8 : 20,
          });
          if (!active) return;
          setCerts(res.records || []);
          setTotal(res.total || 0);
          if (res.stats) setStats(res.stats);
        }
      } catch (err) {
        if (active) {
          setFetchError(
            extractApiError(err, "Unable to load environmental certificates. Please retry.")
          );
        }
      } finally {
        if (active) setLoading(false);
      }
    };
    void loadData();
    return () => {
      active = false;
    };
  }, [activeTab, debouncedSearch, statusFilter, page, refreshTick]);

  const goTab = useCallback(
    (tab: TabKey) => {
      setStatusFilter("");
      setSearch("");
      setDebouncedSearch("");
      setPage(1);
      router.push(`/environmental?tab=${tab}`);
    },
    [router]
  );

  const handleRunExpiryCheck = async () => {
    setScanningExpiry(true);
    setBanner(null);
    try {
      const res = await envCertService.runEnvCertExpiryCheck();
      setBanner({
        kind: "success",
        text: `Expiry scan complete (${res.checked_date}): ${res.expired_count} certificate(s) marked as Expired.`,
      });
      setRefreshTick((t) => t + 1);
    } catch (err) {
      setBanner({
        kind: "error",
        text: extractApiError(err, "Expiry scan failed. Please try again."),
      });
    } finally {
      setScanningExpiry(false);
    }
  };

  const tabMeta: Record<TabKey, { title: string; subtitle: string }> = {
    overview: {
      title: "Environmental Certificates",
      subtitle: "Manage business clearance applications, Sinhala print records, site inspections, and Gazette PDF printing.",
    },
    applications: {
      title: "Applications & Intake",
      subtitle: "Submit new business applications and manage Sinhala text fields printed on the official certificate.",
    },
    inspections: {
      title: "Inspections & Approvals",
      subtitle: "Review pending applications, record site inspection findings, approve validity periods, or reject with audit reasons.",
    },
    renewals: {
      title: "Renewals & Expiring Certificates",
      subtitle: "Track certificates expiring within 90 days or already expired, and process renewals with full audit history.",
    },
  };

  const totalPages = Math.max(1, Math.ceil(total / 20));

  return (
    <div className="space-y-6">
      {/* Header */}
      <div className="flex flex-wrap items-start justify-between gap-4">
        <div>
          <h1 className="text-2xl font-bold text-[#5a0000]">{tabMeta[activeTab].title}</h1>
          <p className="mt-1 max-w-2xl text-sm text-[#6f5a58]">{tabMeta[activeTab].subtitle}</p>
        </div>

        <div className="flex flex-wrap items-center gap-2.5">
          {activeTab === "renewals" && (
            <button
              type="button"
              onClick={() => void handleRunExpiryCheck()}
              disabled={scanningExpiry}
              className="inline-flex items-center gap-1.5 rounded-lg border border-[#dcc6c4] bg-white px-3.5 py-2 text-sm font-semibold text-[#5a0000] hover:bg-[#f0e0df] disabled:opacity-50"
            >
              <RefreshCw className={`h-4 w-4 ${scanningExpiry ? "animate-spin" : ""}`} />
              {scanningExpiry ? "Checking..." : "Run Expiry Check"}
            </button>
          )}
          <Link
            href="/environmental/print"
            className="inline-flex items-center gap-1.5 rounded-lg border border-[#dcc6c4] bg-white px-3.5 py-2 text-sm font-semibold text-[#5a0000] hover:bg-[#f0e0df]"
          >
            <Printer className="h-4 w-4" />
            Print Queue
          </Link>
          <button
            type="button"
            onClick={() => setFormState({ mode: "create" })}
            className="inline-flex items-center gap-1.5 rounded-lg bg-[#800000] px-4 py-2 text-sm font-semibold text-white hover:bg-[#5a0000]"
          >
            <FilePlus2 className="h-4 w-4" />
            New Application
          </button>
        </div>
      </div>

      {/* Feedback Banner */}
      {banner && (
        <div
          role={banner.kind === "error" ? "alert" : "status"}
          className={`flex items-center justify-between gap-3 rounded-lg border px-4 py-3 text-sm ${
            banner.kind === "success"
              ? "border-emerald-200 bg-emerald-50 text-emerald-900"
              : "border-red-200 bg-red-50 text-red-900"
          }`}
        >
          <div className="flex items-center gap-2">
            {banner.kind === "success" ? (
              <CheckCircle2 className="h-4 w-4 shrink-0 text-emerald-600" />
            ) : (
              <AlertCircle className="h-4 w-4 shrink-0 text-red-600" />
            )}
            <span>{banner.text}</span>
          </div>
          <button
            type="button"
            onClick={() => setBanner(null)}
            className="text-xs font-semibold underline hover:opacity-75"
          >
            Dismiss
          </button>
        </div>
      )}

      {/* Stats Grid (Shown on Overview & Renewals) */}
      {(activeTab === "overview" || activeTab === "renewals") && (
        <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
          <EnvCertStatCard
            label="Total Applications"
            value={stats.total_applications}
            hint={`${stats.rejected_count} rejected`}
            icon={<FileText className="h-5 w-5" />}
            onClick={() => goTab("applications")}
          />
          <EnvCertStatCard
            label="Pending / Inspecting"
            value={stats.pending_count + stats.inspecting_count}
            hint={`${stats.pending_count} pending • ${stats.inspecting_count} inspecting`}
            icon={<ClipboardCheck className="h-5 w-5" />}
            accentClass="text-blue-700"
            onClick={() => goTab("inspections")}
          />
          <EnvCertStatCard
            label="Active Approved"
            value={stats.approved_active}
            hint="Ready for A4 printing"
            icon={<ShieldCheck className="h-5 w-5" />}
            accentClass="text-emerald-700"
            onClick={() => router.push("/environmental/print")}
          />
          <EnvCertStatCard
            label="Expiring ≤ 90d / Expired"
            value={stats.expiring_soon_count + stats.expired_count}
            hint={`${stats.expiring_soon_count} expiring soon • ${stats.expired_count} expired`}
            icon={<AlertTriangle className="h-5 w-5" />}
            accentClass="text-amber-700"
            onClick={() => goTab("renewals")}
          />
        </div>
      )}

      {/* Sinhala Guidance Notice on Applications Tab */}
      {activeTab === "applications" && (
        <div className="flex items-start gap-2.5 rounded-xl border border-[#dcc6c4] bg-[#fcf8f7] px-4 py-3 text-xs text-[#5a3f3d]">
          <AlertTriangle className="h-4 w-4 shrink-0 mt-0.5 text-[#800000]" />
          <p>
            <strong>Sinhala Print Reminder:</strong> Official certificates are printed in Sinhala. Use{" "}
            <strong>Edit</strong> on any application to add or correct Sinhala business name, owner name, and address. English/mixed text is allowed and will not be blocked.
          </p>
        </div>
      )}

      {/* Search & Filter Toolbar */}
      {activeTab !== "overview" && activeTab !== "renewals" && (
        <div className="flex flex-wrap items-center gap-3 rounded-xl border border-[#f0e6e5] bg-white p-3.5 shadow-2xs">
          <div className="relative flex-1 min-w-[220px]">
            <Search className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-[#8a5a58]" />
            <input
              type="search"
              value={search}
              onChange={(e) => setSearch(e.target.value)}
              placeholder="Search business name (EN / සිංහල), ref no, owner, NIC..."
              aria-label="Search certificates"
              className="w-full rounded-lg border border-[#dcc6c4] bg-[#fcf8f7] py-2 pl-9 pr-3 text-sm text-[#3d2b2a] placeholder:text-[#a8908e] focus:border-[#800000] focus:bg-white focus:outline-none"
            />
          </div>

          <select
            value={statusFilter}
            onChange={(e) => {
              setStatusFilter(e.target.value as EnvCertStatus | "");
              setPage(1);
            }}
            aria-label="Filter by status"
            className="rounded-lg border border-[#dcc6c4] bg-white px-3 py-2 text-sm text-[#3d2b2a] focus:border-[#800000] focus:outline-none"
          >
            {activeTab === "inspections" ? (
              <>
                <option value="">Pending &amp; Under Inspection</option>
                <option value="PENDING">Pending Only</option>
                <option value="UNDER_INSPECTION">Under Inspection Only</option>
                <option value="REJECTED">Rejected (Review / Admin Reopen)</option>
              </>
            ) : (
              <>
                <option value="">All Statuses</option>
                <option value="PENDING">Pending</option>
                <option value="UNDER_INSPECTION">Under Inspection</option>
                <option value="APPROVED">Approved</option>
                <option value="EXPIRED">Expired</option>
                <option value="REJECTED">Rejected</option>
              </>
            )}
          </select>
        </div>
      )}

      {/* Main Table */}
      <div className="rounded-xl border border-[#f0e6e5] bg-white shadow-2xs overflow-hidden">
        <div className="flex items-center justify-between border-b border-[#f0e6e5] px-5 py-3.5">
          <h2 className="text-sm font-bold text-[#5a0000]">
            {activeTab === "overview"
              ? "Recent Applications"
              : activeTab === "renewals"
              ? "Certificates Requiring Renewal"
              : activeTab === "inspections"
              ? "Inspection & Approval Queue"
              : "All Certificate Applications"}
          </h2>
          <span className="text-xs font-medium text-[#8a5a58]">{total} record(s)</span>
        </div>

        {fetchError ? (
          <div role="alert" className="p-8 text-center space-y-3">
            <p className="text-sm text-red-700">{fetchError}</p>
            <button
              type="button"
              onClick={() => setRefreshTick((t) => t + 1)}
              className="rounded-lg border border-[#dcc6c4] bg-white px-4 py-1.5 text-xs font-semibold text-[#5a0000] hover:bg-[#f0e0df]"
            >
              Retry
            </button>
          </div>
        ) : loading ? (
          <div className="p-10 text-center text-sm text-[#8a5a58]">Loading records...</div>
        ) : certs.length === 0 ? (
          <div className="p-10 text-center space-y-3">
            <p className="text-sm text-[#6f5a58]">
              {activeTab === "renewals"
                ? "No certificates are expiring within 90 days or currently expired."
                : "No certificate applications match the current view."}
            </p>
            {activeTab !== "renewals" && (
              <button
                type="button"
                onClick={() => setFormState({ mode: "create" })}
                className="inline-flex items-center gap-1.5 rounded-lg bg-[#800000] px-4 py-2 text-xs font-semibold text-white hover:bg-[#5a0000]"
              >
                <FilePlus2 className="h-4 w-4" />
                Submit First Application
              </button>
            )}
          </div>
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full min-w-[780px] text-left text-sm">
              <thead className="border-b border-[#f0e6e5] bg-[#fcf8f7] text-[11px] font-semibold uppercase tracking-wide text-[#8a5a58]">
                <tr>
                  <th className="px-4 py-3">Business &amp; Ref No</th>
                  <th className="px-4 py-3">Owner / NIC</th>
                  <th className="px-4 py-3">Category</th>
                  <th className="px-4 py-3">Status</th>
                  <th className="px-4 py-3">Expiry</th>
                  <th className="sticky right-0 bg-[#fcf8f7] px-4 py-3 text-right">Actions</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-[#f0e6e5]">
                {certs.map((cert) => {
                  const missingSi = isMissingSinhalaPrintFields(cert);
                  const isEffectivelyExpired =
                    cert.status === "EXPIRED" || Boolean(cert.is_expired);
                  const canRenew =
                    isEffectivelyExpired ||
                    (cert.status === "APPROVED" && cert.is_renewal_due);
                  const canPrint = cert.status === "APPROVED" && !isEffectivelyExpired;
                  return (
                    <tr key={cert.id} className="hover:bg-[#fcf8f7]/70 transition-colors">
                      <td className="px-4 py-3 max-w-[260px]">
                        <p className="font-semibold text-[#5a0000] break-words">
                          {cert.business_name}
                        </p>
                        {cert.business_name_si ? (
                          <p className="text-xs text-[#4a4a4a] envcert-print-font break-words">
                            {cert.business_name_si}
                          </p>
                        ) : missingSi ? (
                          <span className="mt-0.5 inline-flex items-center gap-1 text-[11px] text-amber-700">
                            <AlertTriangle className="h-3 w-3" /> Missing Sinhala text
                          </span>
                        ) : null}
                        <p className="mt-0.5 font-mono text-[11px] text-[#8a5a58]">
                          {cert.registration_no}
                        </p>
                      </td>
                      <td className="px-4 py-3">
                        <p className="text-[#3d2b2a]">{cert.owner_name}</p>
                        <p className="font-mono text-[11px] text-[#8a5a58]">
                          {maskNicForList(cert.owner_nic)}
                        </p>
                      </td>
                      <td className="px-4 py-3 max-w-[180px]">
                        <p className="text-xs font-medium text-[#3d2b2a] break-words">
                          {cert.business_category}
                        </p>
                        {cert.business_category_si && (
                          <p className="text-[11px] text-[#8a5a58] envcert-print-font break-words">
                            {cert.business_category_si}
                          </p>
                        )}
                      </td>
                      <td className="px-4 py-3">
                        <EnvCertStatusBadge
                          status={cert.status}
                          isRenewalDue={cert.is_renewal_due}
                          isExpired={isEffectivelyExpired}
                        />
                      </td>
                      <td className="px-4 py-3 text-xs text-[#4a4a4a] whitespace-nowrap">
                        {formatColomboDate(cert.expiry_date)}
                      </td>
                      <td className="sticky right-0 bg-white px-4 py-3 text-right">
                        <div className="inline-flex flex-wrap items-center justify-end gap-1.5">
                          <button
                            type="button"
                            onClick={() => setDetailCert(cert)}
                            className="inline-flex items-center gap-1 rounded-md border border-[#dcc6c4] bg-white px-2.5 py-1 text-xs font-semibold text-[#5a0000] hover:bg-[#f0e0df]"
                          >
                            <Eye className="h-3.5 w-3.5" />
                            View
                          </button>

                          {cert.status === "PENDING" && (
                            <button
                              type="button"
                              onClick={() =>
                                setStatusModal({ cert, target: "UNDER_INSPECTION" })
                              }
                              className="inline-flex items-center gap-1 rounded-md bg-blue-700 px-2.5 py-1 text-xs font-semibold text-white hover:bg-blue-800"
                            >
                              Inspect
                            </button>
                          )}

                          {cert.status === "UNDER_INSPECTION" && (
                            <button
                              type="button"
                              onClick={() => setStatusModal({ cert, target: "APPROVED" })}
                              className="inline-flex items-center gap-1 rounded-md bg-emerald-700 px-2.5 py-1 text-xs font-semibold text-white hover:bg-emerald-800"
                            >
                              Approve
                            </button>
                          )}

                          {canRenew && (
                            <button
                              type="button"
                              onClick={() => setRenewCert(cert)}
                              className="inline-flex items-center gap-1 rounded-md bg-amber-600 px-2.5 py-1 text-xs font-semibold text-white hover:bg-amber-700"
                            >
                              <RefreshCw className="h-3.5 w-3.5" />
                              Renew
                            </button>
                          )}

                          {canPrint && (
                            <Link
                              href={`/environmental/print?id=${cert.id}`}
                              className="inline-flex items-center gap-1 rounded-md bg-[#800000] px-2.5 py-1 text-xs font-semibold text-white hover:bg-[#5a0000]"
                            >
                              <Printer className="h-3.5 w-3.5" />
                              Print
                            </Link>
                          )}

                          <button
                            type="button"
                            onClick={() => setFormState({ mode: "edit", cert })}
                            className="inline-flex items-center gap-1 rounded-md border border-[#dcc6c4] bg-white px-2.5 py-1 text-xs font-semibold text-[#5a0000] hover:bg-[#f0e0df]"
                          >
                            <Edit3 className="h-3.5 w-3.5" />
                            Edit
                          </button>
                        </div>
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
        )}

        {activeTab !== "overview" && totalPages > 1 && (
          <div className="flex items-center justify-between border-t border-[#f0e6e5] px-5 py-3 text-xs text-[#6f5a58]">
            <span>
              Page {page} of {totalPages}
            </span>
            <div className="flex gap-2">
              <button
                type="button"
                disabled={page <= 1}
                onClick={() => setPage((p) => Math.max(1, p - 1))}
                className="rounded-md border border-[#dcc6c4] bg-white px-3 py-1 font-semibold text-[#5a0000] hover:bg-[#f0e0df] disabled:opacity-40"
              >
                Previous
              </button>
              <button
                type="button"
                disabled={page >= totalPages}
                onClick={() => setPage((p) => p + 1)}
                className="rounded-md border border-[#dcc6c4] bg-white px-3 py-1 font-semibold text-[#5a0000] hover:bg-[#f0e0df] disabled:opacity-40"
              >
                Next
              </button>
            </div>
          </div>
        )}
      </div>

      {/* Drawers & Modals */}
      {formState && (
        <EnvCertFormDrawer
          key={`${formState.mode}-${formState.cert?.id ?? "new"}`}
          mode={formState.mode}
          initial={formState.cert}
          isAdmin={isAdmin}
          onClose={() => setFormState(null)}
          onSaved={(saved) => {
            setFormState(null);
            setDetailCert(null);
            setBanner({
              kind: "success",
              text:
                formState.mode === "create"
                  ? `Application submitted: ${saved.registration_no} (${saved.business_name}).`
                  : `Saved updates for ${saved.registration_no}.`,
            });
            setRefreshTick((t) => t + 1);
          }}
        />
      )}

      {detailCert && (
        <EnvCertDetailDrawer
          key={detailCert.id}
          cert={detailCert}
          isAdmin={isAdmin}
          onClose={() => setDetailCert(null)}
          onEdit={(c) => {
            setDetailCert(null);
            setFormState({ mode: "edit", cert: c });
          }}
          onStartAction={(c, target) => {
            setDetailCert(null);
            setStatusModal({ cert: c, target });
          }}
          onRenew={(c) => {
            setDetailCert(null);
            setRenewCert(c);
          }}
        />
      )}

      {statusModal && (
        <StatusActionModal
          cert={statusModal.cert}
          targetStatus={statusModal.target}
          onClose={() => setStatusModal(null)}
          onDone={(updated) => {
            setStatusModal(null);
            setBanner({
              kind: "success",
              text: `${updated.registration_no} updated to ${updated.status.replace(/_/g, " ")}.`,
            });
            setRefreshTick((t) => t + 1);
          }}
        />
      )}

      {renewCert && (
        <RenewCertModal
          cert={renewCert}
          onClose={() => setRenewCert(null)}
          onDone={(updated) => {
            setRenewCert(null);
            setBanner({
              kind: "success",
              text: `Renewed ${updated.registration_no} until ${formatColomboDate(updated.expiry_date)}.`,
            });
            setRefreshTick((t) => t + 1);
          }}
        />
      )}
    </div>
  );
}

export default function EnvironmentalPortalPage() {
  return (
    <Suspense
      fallback={
        <div className="p-10 text-center text-sm text-[#8a5a58]">
          Loading Environmental Certificates...
        </div>
      }
    >
      <EnvironmentalPortalContent />
    </Suspense>
  );
}
