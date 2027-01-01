"use client";

import { useCallback, useEffect, useState } from "react";
import axios from "axios";
import { useAuth } from "@/lib/auth";
import { StatCard } from "@/components/shared/StatCard";
import {
  CreateSchoolPayoutInput,
  FinancialReportData,
  SchoolPayoutRecord,
  financialService,
} from "@/services/financialService";
import {
  Coins,
  Download,
  FileText,
  Landmark,
  Plus,
  Recycle,
  RotateCcw,
  Scale,
  X,
} from "lucide-react";
import { exportFinancialReportPdf } from "@/lib/exportUtils";

const EMPTY_REPORT: FinancialReportData = {
  summary: {
    total_weight_kg: 0,
    total_points_earned: 0,
    student_redeemed_lkr: 0,
    school_payouts_lkr: 0,
    participating_schools: 0,
    completed_school_payouts: 0,
  },
  schools: [],
  categories: [],
  school_payouts: [],
};

const METHOD_LABELS: Record<SchoolPayoutRecord["payment_method"], string> = {
  cheque: "Council Cheque",
  bank_transfer: "Bank Transfer",
  cash: "Cash Voucher",
  eco_grant: "Eco-Grant",
};

function formatLKR(amount: number): string {
  return `LKR ${amount.toLocaleString("en-LK", {
    minimumFractionDigits: 2,
    maximumFractionDigits: 2,
  })}`;
}

export default function FinancialReportsPage() {
  const { user } = useAuth();
  const canManageSchoolPayouts =
    user?.role === "ADMIN" || user?.role === "GARBAGE_SUPERVISOR";

  const [report, setReport] = useState<FinancialReportData>(EMPTY_REPORT);
  const [schoolOptions, setSchoolOptions] = useState<
    { school_id: number; school_name: string; school_code: string }[]
  >([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [success, setSuccess] = useState<string | null>(null);

  // Filters
  const [schoolId, setSchoolId] = useState<string>("");
  const [startDate, setStartDate] = useState<string>("");
  const [endDate, setEndDate] = useState<string>("");

  // Issue School Payout modal
  const [isPayoutOpen, setIsPayoutOpen] = useState(false);
  const [submittingPayout, setSubmittingPayout] = useState(false);
  const [payoutForm, setPayoutForm] = useState<CreateSchoolPayoutInput>({
    school_id: 0,
    amount_lkr: 0,
    payment_method: "cheque",
    reference_no: "",
    notes: "",
  });

  // Reverse School Payout modal
  const [reverseTarget, setReverseTarget] = useState<SchoolPayoutRecord | null>(null);
  const [reverseReason, setReverseReason] = useState("");
  const [submittingReverse, setSubmittingReverse] = useState(false);

  const loadReport = useCallback(
    async (opts?: { school_id?: string; start_date?: string; end_date?: string }) => {
      setLoading(true);
      setError(null);
      try {
        const sid = opts?.school_id ?? schoolId;
        const sDate = opts?.start_date ?? startDate;
        const eDate = opts?.end_date ?? endDate;
        const data = await financialService.getFinancialReport({
          school_id: sid ? Number(sid) : undefined,
          start_date: sDate || undefined,
          end_date: eDate || undefined,
        });
        setReport(data);
        if (!sid && data.schools.length > 0) {
          setSchoolOptions(
            data.schools.map((s) => ({
              school_id: s.school_id,
              school_name: s.school_name,
              school_code: s.school_code,
            }))
          );
        }
      } catch (err: unknown) {
        const msg = axios.isAxiosError<{ error?: string }>(err)
          ? err.response?.data?.error || err.message
          : err instanceof Error
            ? err.message
            : "Failed to load financial report";
        setError(msg);
      } finally {
        setLoading(false);
      }
    },
    [schoolId, startDate, endDate]
  );

  useEffect(() => {
    const id = window.setTimeout(() => {
      void loadReport();
    }, 0);
    return () => window.clearTimeout(id);
  }, [loadReport]);

  const handleReset = () => {
    setSchoolId("");
    setStartDate("");
    setEndDate("");
    loadReport({ school_id: "", start_date: "", end_date: "" });
  };

  const handleExportCsv = () => {
    const headers = [
      "School Code",
      "School Name",
      "Active Students",
      "Total Weight (kg)",
      "Points Earned",
      "Student Redeemed (LKR)",
      "Council School Paid (LKR)",
      "Outstanding Balance (LKR)",
    ];
    const rows = report.schools.map((s) => [
      `"${s.school_code}"`,
      `"${s.school_name.replace(/"/g, '""')}"`,
      s.active_students,
      s.total_weight_kg.toFixed(2),
      s.total_points_earned.toFixed(2),
      s.student_redeemed_lkr.toFixed(2),
      s.school_paid_lkr.toFixed(2),
      s.outstanding_lkr.toFixed(2),
    ]);
    const csv = [headers.join(","), ...rows.map((r) => r.join(","))].join("\n");
    const blob = new Blob([csv], { type: "text/csv;charset=utf-8;" });
    const url = URL.createObjectURL(blob);
    const link = document.createElement("a");
    link.href = url;
    link.download = `uspb_school_financial_report_${new Date().toISOString().slice(0, 10)}.csv`;
    document.body.appendChild(link);
    link.click();
    link.remove();
    URL.revokeObjectURL(url);
  };

  const openPayoutModal = (preselectedSchoolId?: number) => {
    const fallbackSchool =
      preselectedSchoolId || report.schools[0]?.school_id || 0;
    setPayoutForm({
      school_id: fallbackSchool,
      amount_lkr: 0,
      payment_method: "cheque",
      reference_no: "",
      notes: "",
    });
    setIsPayoutOpen(true);
  };

  const handleCreatePayout = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!payoutForm.school_id || payoutForm.amount_lkr <= 0) {
      setError("Select a school and enter a positive LKR amount.");
      return;
    }
    setSubmittingPayout(true);
    setError(null);
    try {
      await financialService.createSchoolPayout(payoutForm);
      setIsPayoutOpen(false);
      setSuccess("School payout recorded successfully.");
      await loadReport();
    } catch (err: unknown) {
      const msg =
        err instanceof Error ? err.message : "Failed to record school payout";
      setError(msg);
    } finally {
      setSubmittingPayout(false);
    }
  };

  const handleReversePayout = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!reverseTarget || !reverseReason.trim()) return;
    setSubmittingReverse(true);
    setError(null);
    try {
      await financialService.reverseSchoolPayout(reverseTarget.id, reverseReason.trim());
      setReverseTarget(null);
      setReverseReason("");
      setSuccess("School payout reversed.");
      await loadReport();
    } catch (err: unknown) {
      const msg =
        err instanceof Error ? err.message : "Failed to reverse school payout";
      setError(msg);
    } finally {
      setSubmittingReverse(false);
    }
  };

  return (
    <div className="space-y-6">
      {/* Header */}
      <div className="flex flex-col sm:flex-row sm:items-center sm:justify-between gap-4">
        <div>
          <h1 className="text-2xl font-bold text-[#5a0000]">
            School Waste Rewards — Financial Report
          </h1>
          <p className="text-sm text-[#5a413d] mt-1">
            Live collection totals, student cash redemptions, and municipal payouts to schools.
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-2.5">
          <button
            type="button"
            onClick={() => {
              const selected = schoolOptions.find(
                (s) => String(s.school_id) === schoolId
              );
              exportFinancialReportPdf(report, {
                schoolName: selected?.school_name,
                startDate,
                endDate,
              });
            }}
            className="inline-flex items-center gap-2 rounded-lg border border-[#dcc6c4] bg-white px-4 py-2 text-sm font-semibold text-[#5a0000] hover:bg-[#f0e0df]"
          >
            <FileText className="h-4 w-4" />
            Export PDF
          </button>

          <button
            type="button"
            onClick={handleExportCsv}
            disabled={report.schools.length === 0}
            className="inline-flex items-center gap-2 rounded-lg border border-[#dcc6c4] bg-white px-4 py-2 text-sm font-semibold text-[#5a0000] hover:bg-[#f0e0df] disabled:opacity-50"
          >
            <Download className="h-4 w-4" />
            Export CSV
          </button>

          {canManageSchoolPayouts && (
            <button
              type="button"
              onClick={() => openPayoutModal()}
              className="inline-flex items-center gap-2 rounded-lg bg-[#800000] px-4 py-2 text-sm font-semibold text-white hover:bg-[#5a0000]"
            >
              <Plus className="h-4 w-4" />
              Issue School Payout
            </button>
          )}
        </div>
      </div>

      {/* Feedback banners */}
      {error && (
        <div className="rounded-lg border border-red-200 bg-red-50 px-4 py-3 text-sm text-red-800 flex items-center justify-between">
          <span>{error}</span>
          <button type="button" onClick={() => setError(null)}>
            <X className="h-4 w-4" />
          </button>
        </div>
      )}
      {success && (
        <div className="rounded-lg border border-emerald-200 bg-emerald-50 px-4 py-3 text-sm text-emerald-800 flex items-center justify-between">
          <span>{success}</span>
          <button type="button" onClick={() => setSuccess(null)}>
            <X className="h-4 w-4" />
          </button>
        </div>
      )}

      {/* Filter Bar */}
      <div className="rounded-xl border border-[#f0e6e5] bg-white p-4 shadow-xs">
        <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-3 items-end">
          {canManageSchoolPayouts && (
            <div>
              <label className="block text-xs font-semibold text-[#5a0000] mb-1">
                School
              </label>
              <select
                value={schoolId}
                onChange={(e) => setSchoolId(e.target.value)}
                className="w-full rounded-lg border border-[#dcc6c4] bg-white px-3 py-2 text-sm text-[#4a4a4a]"
              >
                <option value="">All Participating Schools</option>
                {(schoolOptions.length > 0 ? schoolOptions : report.schools).map((s) => (
                  <option key={s.school_id} value={s.school_id}>
                    {s.school_name} ({s.school_code})
                  </option>
                ))}
              </select>
            </div>
          )}

          <div>
            <label className="block text-xs font-semibold text-[#5a0000] mb-1">
              Start Date
            </label>
            <input
              type="date"
              value={startDate}
              onChange={(e) => setStartDate(e.target.value)}
              className="w-full rounded-lg border border-[#dcc6c4] px-3 py-2 text-sm text-[#4a4a4a]"
            />
          </div>

          <div>
            <label className="block text-xs font-semibold text-[#5a0000] mb-1">
              End Date
            </label>
            <input
              type="date"
              value={endDate}
              onChange={(e) => setEndDate(e.target.value)}
              className="w-full rounded-lg border border-[#dcc6c4] px-3 py-2 text-sm text-[#4a4a4a]"
            />
          </div>

          <div className="flex gap-2">
            <button
              type="button"
              onClick={() => loadReport()}
              className="flex-1 rounded-lg bg-[#800000] px-4 py-2 text-sm font-semibold text-white hover:bg-[#5a0000]"
            >
              Apply
            </button>
            <button
              type="button"
              onClick={handleReset}
              className="inline-flex items-center justify-center rounded-lg border border-[#dcc6c4] px-3 py-2 text-sm font-semibold text-[#5a0000] hover:bg-[#f0e0df]"
              title="Reset Filters"
            >
              <RotateCcw className="h-4 w-4" />
            </button>
          </div>
        </div>
      </div>

      {/* 4 Summary KPI Cards */}
      <div className="grid grid-cols-1 sm:grid-cols-2 xl:grid-cols-4 gap-4">
        <StatCard
          label="Recycled Weight"
          value={`${report.summary.total_weight_kg.toLocaleString("en-LK", { maximumFractionDigits: 2 })} kg`}
          description={`${report.summary.participating_schools} active school(s)`}
          icon={<Scale className="h-5 w-5" />}
        />
        <StatCard
          label="Points Earned"
          value={`${report.summary.total_points_earned.toLocaleString("en-LK")} pts`}
          description="From verified waste collections"
          icon={<Recycle className="h-5 w-5" />}
          variant="info"
        />
        <StatCard
          label="Student Cash Redeemed"
          value={formatLKR(report.summary.student_redeemed_lkr)}
          description="Issued to students by teachers"
          icon={<Coins className="h-5 w-5" />}
          variant="warning"
        />
        <StatCard
          label="Council School Payouts"
          value={formatLKR(report.summary.school_payouts_lkr)}
          description={`${report.summary.completed_school_payouts} completed payout(s)`}
          icon={<Landmark className="h-5 w-5" />}
          variant="success"
        />
      </div>

      {/* School Financial Summary Table */}
      <div className="rounded-xl border border-[#f0e6e5] bg-white shadow-xs overflow-hidden">
        <div className="border-b border-[#f0e6e5] px-5 py-4">
          <h2 className="text-base font-bold text-[#5a0000]">
            School Financial Summary
          </h2>
          <p className="text-xs text-[#5a413d]">
            Points earned (1 pt = LKR 1.00 value) compared against council payouts issued to each school.
          </p>
        </div>
        <div className="overflow-x-auto">
          <table className="w-full text-left text-sm">
            <thead className="bg-[#fcf8f7] text-xs uppercase text-[#5a0000]">
              <tr>
                <th className="px-4 py-3 font-semibold">School</th>
                <th className="px-4 py-3 font-semibold text-right">Students</th>
                <th className="px-4 py-3 font-semibold text-right">Weight (kg)</th>
                <th className="px-4 py-3 font-semibold text-right">Points Earned</th>
                <th className="px-4 py-3 font-semibold text-right">Student Redeemed</th>
                <th className="px-4 py-3 font-semibold text-right">Council Paid</th>
                <th className="px-4 py-3 font-semibold text-right">Outstanding</th>
                {canManageSchoolPayouts && (
                  <th className="px-4 py-3 font-semibold text-right">Action</th>
                )}
              </tr>
            </thead>
            <tbody className="divide-y divide-[#f0e6e5]">
              {loading ? (
                <tr>
                  <td colSpan={canManageSchoolPayouts ? 8 : 7} className="px-4 py-8 text-center text-[#5a413d]">
                    Loading financial report...
                  </td>
                </tr>
              ) : report.schools.length === 0 ? (
                <tr>
                  <td colSpan={canManageSchoolPayouts ? 8 : 7} className="px-4 py-8 text-center text-[#5a413d]">
                    No school records found for the selected filters.
                  </td>
                </tr>
              ) : (
                report.schools.map((row) => (
                  <tr key={row.school_id} className="hover:bg-[#fcf8f7]">
                    <td className="px-4 py-3">
                      <div className="font-semibold text-[#5a0000]">{row.school_name}</div>
                      <div className="text-xs text-[#7a5a58]">{row.school_code}</div>
                    </td>
                    <td className="px-4 py-3 text-right">{row.active_students}</td>
                    <td className="px-4 py-3 text-right">{row.total_weight_kg.toFixed(2)}</td>
                    <td className="px-4 py-3 text-right font-medium">
                      {row.total_points_earned.toLocaleString("en-LK")}
                    </td>
                    <td className="px-4 py-3 text-right">
                      {formatLKR(row.student_redeemed_lkr)}
                    </td>
                    <td className="px-4 py-3 text-right font-semibold text-emerald-700">
                      {formatLKR(row.school_paid_lkr)}
                    </td>
                    <td className="px-4 py-3 text-right font-semibold text-[#800000]">
                      {formatLKR(row.outstanding_lkr)}
                    </td>
                    {canManageSchoolPayouts && (
                      <td className="px-4 py-3 text-right">
                        <button
                          type="button"
                          onClick={() => openPayoutModal(row.school_id)}
                          className="rounded border border-[#800000] px-2.5 py-1 text-xs font-semibold text-[#800000] hover:bg-[#800000] hover:text-white"
                        >
                          Pay School
                        </button>
                      </td>
                    )}
                  </tr>
                ))
              )}
            </tbody>
          </table>
        </div>
      </div>

      {/* Council School Payouts Ledger + Category Breakdown */}
      <div className="grid grid-cols-1 lg:grid-cols-3 gap-6">
        <div className="lg:col-span-2 rounded-xl border border-[#f0e6e5] bg-white shadow-xs overflow-hidden">
          <div className="border-b border-[#f0e6e5] px-5 py-4">
            <h2 className="text-base font-bold text-[#5a0000]">
              Council School Payouts Ledger
            </h2>
            <p className="text-xs text-[#5a413d]">
              Municipal disbursements to schools (individual student payouts are managed separately by teachers).
            </p>
          </div>
          <div className="overflow-x-auto">
            <table className="w-full text-left text-sm">
              <thead className="bg-[#fcf8f7] text-xs uppercase text-[#5a0000]">
                <tr>
                  <th className="px-4 py-3 font-semibold">Date</th>
                  <th className="px-4 py-3 font-semibold">School</th>
                  <th className="px-4 py-3 font-semibold">Method / Ref</th>
                  <th className="px-4 py-3 font-semibold text-right">Amount</th>
                  <th className="px-4 py-3 font-semibold">Status</th>
                  {canManageSchoolPayouts && (
                    <th className="px-4 py-3 font-semibold text-right">Action</th>
                  )}
                </tr>
              </thead>
              <tbody className="divide-y divide-[#f0e6e5]">
                {report.school_payouts.length === 0 ? (
                  <tr>
                    <td colSpan={canManageSchoolPayouts ? 6 : 5} className="px-4 py-8 text-center text-[#5a413d]">
                      No school payouts recorded yet.
                    </td>
                  </tr>
                ) : (
                  report.school_payouts.map((p) => (
                    <tr key={p.id} className="hover:bg-[#fcf8f7]">
                      <td className="px-4 py-3 text-xs text-[#5a413d]">
                        {new Date(p.paid_at).toLocaleDateString("en-LK")}
                      </td>
                      <td className="px-4 py-3">
                        <div className="font-medium text-[#5a0000]">{p.school_name}</div>
                        <div className="text-xs text-[#7a5a58]">{p.school_code}</div>
                      </td>
                      <td className="px-4 py-3 text-xs">
                        <div>{METHOD_LABELS[p.payment_method] || p.payment_method}</div>
                        {p.reference_no && (
                          <div className="text-[#7a5a58]">Ref: {p.reference_no}</div>
                        )}
                      </td>
                      <td className="px-4 py-3 text-right font-semibold">
                        {formatLKR(p.amount_lkr)}
                      </td>
                      <td className="px-4 py-3">
                        <span
                          className={`inline-block rounded-full px-2.5 py-0.5 text-xs font-semibold ${
                            p.status === "paid"
                              ? "bg-emerald-100 text-emerald-800"
                              : "bg-red-100 text-red-700"
                          }`}
                        >
                          {p.status}
                        </span>
                      </td>
                      {canManageSchoolPayouts && (
                        <td className="px-4 py-3 text-right">
                          {p.status === "paid" ? (
                            <button
                              type="button"
                              onClick={() => {
                                setReverseTarget(p);
                                setReverseReason("");
                              }}
                              className="text-xs font-semibold text-red-700 hover:underline"
                            >
                              Reverse
                            </button>
                          ) : (
                            <span className="text-xs text-[#7a5a58]">—</span>
                          )}
                        </td>
                      )}
                    </tr>
                  ))
                )}
              </tbody>
            </table>
          </div>
        </div>

        {/* Category Breakdown */}
        <div className="rounded-xl border border-[#f0e6e5] bg-white shadow-xs overflow-hidden">
          <div className="border-b border-[#f0e6e5] px-5 py-4">
            <h2 className="text-base font-bold text-[#5a0000]">
              Waste Category Totals
            </h2>
            <p className="text-xs text-[#5a413d]">
              Verified quantities and points by recyclable type.
            </p>
          </div>
          <div className="overflow-x-auto">
            <table className="w-full text-left text-sm">
              <thead className="bg-[#fcf8f7] text-xs uppercase text-[#5a0000]">
                <tr>
                  <th className="px-4 py-3 font-semibold">Category</th>
                  <th className="px-4 py-3 font-semibold text-right">Qty</th>
                  <th className="px-4 py-3 font-semibold text-right">Points</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-[#f0e6e5]">
                {report.categories.length === 0 ? (
                  <tr>
                    <td colSpan={3} className="px-4 py-8 text-center text-[#5a413d]">
                      No collection items yet.
                    </td>
                  </tr>
                ) : (
                  report.categories.map((cat) => (
                    <tr key={cat.category_id} className="hover:bg-[#fcf8f7]">
                      <td className="px-4 py-3 font-medium text-[#5a0000]">
                        {cat.category_name}
                      </td>
                      <td className="px-4 py-3 text-right text-xs">
                        {cat.total_weight_kg.toFixed(2)} {cat.unit}
                      </td>
                      <td className="px-4 py-3 text-right font-semibold">
                        {cat.total_points.toLocaleString("en-LK")}
                      </td>
                    </tr>
                  ))
                )}
              </tbody>
            </table>
          </div>
        </div>
      </div>

      {/* Issue School Payout Modal */}
      {isPayoutOpen && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/40 px-4">
          <div className="w-full max-w-md rounded-xl bg-white p-6 shadow-xl border border-[#f0e6e5]">
            <div className="flex items-center justify-between mb-4">
              <h3 className="text-lg font-bold text-[#5a0000]">
                Issue School Payout
              </h3>
              <button type="button" onClick={() => setIsPayoutOpen(false)}>
                <X className="h-5 w-5 text-[#5a413d]" />
              </button>
            </div>
            <form onSubmit={handleCreatePayout} className="space-y-4">
              <div>
                <label className="block text-xs font-semibold text-[#5a0000] mb-1">
                  School
                </label>
                <select
                  required
                  value={payoutForm.school_id}
                  onChange={(e) =>
                    setPayoutForm((f) => ({ ...f, school_id: Number(e.target.value) }))
                  }
                  className="w-full rounded-lg border border-[#dcc6c4] px-3 py-2 text-sm"
                >
                  <option value={0}>Select a school...</option>
                  {report.schools.map((s) => (
                    <option key={s.school_id} value={s.school_id}>
                      {s.school_name} ({s.school_code})
                    </option>
                  ))}
                </select>
              </div>

              <div className="grid grid-cols-2 gap-3">
                <div>
                  <label className="block text-xs font-semibold text-[#5a0000] mb-1">
                    Amount (LKR)
                  </label>
                  <input
                    type="number"
                    min="1"
                    step="0.01"
                    required
                    value={payoutForm.amount_lkr || ""}
                    onChange={(e) =>
                      setPayoutForm((f) => ({
                        ...f,
                        amount_lkr: Number(e.target.value),
                      }))
                    }
                    className="w-full rounded-lg border border-[#dcc6c4] px-3 py-2 text-sm"
                  />
                </div>
                <div>
                  <label className="block text-xs font-semibold text-[#5a0000] mb-1">
                    Payment Method
                  </label>
                  <select
                    value={payoutForm.payment_method}
                    onChange={(e) =>
                      setPayoutForm((f) => ({
                        ...f,
                        payment_method: e.target
                          .value as CreateSchoolPayoutInput["payment_method"],
                      }))
                    }
                    className="w-full rounded-lg border border-[#dcc6c4] px-3 py-2 text-sm"
                  >
                    <option value="cheque">Council Cheque</option>
                    <option value="bank_transfer">Bank Transfer</option>
                    <option value="cash">Cash Voucher</option>
                    <option value="eco_grant">Eco-Grant</option>
                  </select>
                </div>
              </div>

              <div>
                <label className="block text-xs font-semibold text-[#5a0000] mb-1">
                  Reference / Cheque No.
                </label>
                <input
                  type="text"
                  placeholder="e.g. CHQ-2026-041"
                  value={payoutForm.reference_no}
                  onChange={(e) =>
                    setPayoutForm((f) => ({ ...f, reference_no: e.target.value }))
                  }
                  className="w-full rounded-lg border border-[#dcc6c4] px-3 py-2 text-sm"
                />
              </div>

              <div>
                <label className="block text-xs font-semibold text-[#5a0000] mb-1">
                  Notes
                </label>
                <textarea
                  rows={2}
                  value={payoutForm.notes}
                  onChange={(e) =>
                    setPayoutForm((f) => ({ ...f, notes: e.target.value }))
                  }
                  className="w-full rounded-lg border border-[#dcc6c4] px-3 py-2 text-sm"
                />
              </div>

              <div className="flex justify-end gap-2 pt-2">
                <button
                  type="button"
                  onClick={() => setIsPayoutOpen(false)}
                  className="rounded-lg border border-[#dcc6c4] px-4 py-2 text-sm font-semibold text-[#5a0000]"
                >
                  Cancel
                </button>
                <button
                  type="submit"
                  disabled={submittingPayout}
                  className="rounded-lg bg-[#800000] px-4 py-2 text-sm font-semibold text-white hover:bg-[#5a0000] disabled:opacity-60"
                >
                  {submittingPayout ? "Saving..." : "Record Payout"}
                </button>
              </div>
            </form>
          </div>
        </div>
      )}

      {/* Reverse School Payout Modal */}
      {reverseTarget && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/40 px-4">
          <div className="w-full max-w-md rounded-xl bg-white p-6 shadow-xl border border-[#f0e6e5]">
            <h3 className="text-lg font-bold text-[#5a0000] mb-2">
              Reverse School Payout #{reverseTarget.id}
            </h3>
            <p className="text-xs text-[#5a413d] mb-4">
              Reversing {formatLKR(reverseTarget.amount_lkr)} for {reverseTarget.school_name}.
            </p>
            <form onSubmit={handleReversePayout} className="space-y-4">
              <div>
                <label className="block text-xs font-semibold text-[#5a0000] mb-1">
                  Reversal Reason
                </label>
                <input
                  type="text"
                  required
                  placeholder="Reason for reversing this payout..."
                  value={reverseReason}
                  onChange={(e) => setReverseReason(e.target.value)}
                  className="w-full rounded-lg border border-[#dcc6c4] px-3 py-2 text-sm"
                />
              </div>
              <div className="flex justify-end gap-2">
                <button
                  type="button"
                  onClick={() => setReverseTarget(null)}
                  className="rounded-lg border border-[#dcc6c4] px-4 py-2 text-sm font-semibold text-[#5a0000]"
                >
                  Cancel
                </button>
                <button
                  type="submit"
                  disabled={submittingReverse}
                  className="rounded-lg bg-red-700 px-4 py-2 text-sm font-semibold text-white hover:bg-red-800 disabled:opacity-60"
                >
                  {submittingReverse ? "Reversing..." : "Confirm Reversal"}
                </button>
              </div>
            </form>
          </div>
        </div>
      )}
    </div>
  );
}
