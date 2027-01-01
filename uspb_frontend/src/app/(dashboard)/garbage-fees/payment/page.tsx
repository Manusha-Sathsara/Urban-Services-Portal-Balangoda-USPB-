"use client";

/**
 * Payment Management Page
 * Route: /garbage-fees/payment
 *
 * Implements:
 *  A. Page Header — title, subtitle, "+ Record Payment" button
 *  B. Payment Summary Cards — Total Businesses, Paid, Unpaid, Total Collected (LKR)
 *  C. Search & Filter Section — by business/reg-number, fee year, status, business type, reset
 *  D. Payment Records Table — 8 columns, badges, formatted currency, action menu
 *  E. Record / Update Payment Drawer — right-side sliding overlay with business auto-fill,
 *     fee calculation, validation, duplicate prevention, and update mode for unpaid records
 *  F. View Payment Details Modal — dialog inspecting receipt, notes, and timestamp
 *
 * Data: Isolated mock data (mockData.ts) stored in component state.
 *       ⚠️ Temporary frontend state flow. No backend persistence yet.
 *       Connect to GET/POST/PUT /api/v1/garbage-fees/payments when available.
 *
 * Theme: Balangoda Urban Council brand colors (#5a0000, #800000, #fbbf24, #f0e0df, #dcc6c4).
 * Components: Reuses StatCard, PaymentStatusBadge from components/shared/.
 */

import { useState, useMemo, useRef, useEffect } from "react";
import {
  AlertTriangle,
  CheckCircle2,
  Clock,
  Coins,
  CreditCard,
  Eye,
  Pencil,
  Save,
  Search,
  Store,
  X,
} from "lucide-react";
import { StatCard } from "@/components/shared/StatCard";
import { PaymentStatusBadge } from "@/components/shared/PaymentStatusBadge";
import {
  BUSINESS_TYPES,
  computePaymentStats,
  type PaymentRecord,
  type Business,
} from "./mockData";
import {
  fetchBusinesses,
  fetchPayments,
  recordPayment,
  updatePayment,
  reversePayment,
} from "@/services/garbageFeeService";
import {
  extractApiError,
  formatColomboDate,
  getColomboToday,
  getColomboYear,
  isValidMoneyInput,
} from "@/lib/garbageFeeUtils";
import { useAuth } from "@/lib/auth";

// ─────────────────────────────────────────────────────────────────────────────
// Constants
// ─────────────────────────────────────────────────────────────────────────────
const PAGE_SIZE = 8;
const CURRENT_COLOMBO_YEAR = getColomboYear();
const AVAILABLE_PAYMENT_YEARS = [
  CURRENT_COLOMBO_YEAR + 1,
  CURRENT_COLOMBO_YEAR,
  CURRENT_COLOMBO_YEAR - 1,
  CURRENT_COLOMBO_YEAR - 2,
  CURRENT_COLOMBO_YEAR - 3,
];

// ─────────────────────────────────────────────────────────────────────────────
// Utility Functions
// ─────────────────────────────────────────────────────────────────────────────
function formatLKR(amount: number): string {
  return `LKR ${amount.toLocaleString("en-LK", {
    minimumFractionDigits: 2,
    maximumFractionDigits: 2,
  })}`;
}

function formatDate(iso?: string): string {
  return formatColomboDate(iso);
}

function getTodayISODate(): string {
  return getColomboToday();
}

// ─────────────────────────────────────────────────────────────────────────────
// File-Level Component: FormField (Declared outside render to satisfy React rules)
// ─────────────────────────────────────────────────────────────────────────────
interface FormFieldProps {
  id: string;
  label: string;
  required?: boolean;
  error?: string;
  children: React.ReactNode;
}

function FormField({ id, label, required, error, children }: FormFieldProps) {
  return (
    <div className="flex flex-col gap-1">
      <label
        htmlFor={id}
        className="text-[12px] font-semibold text-[#5a0000] flex items-center gap-1"
      >
        {label}
        {required && (
          <span className="text-[#800000]" aria-hidden="true">
            *
          </span>
        )}
      </label>
      {children}
      {error && (
        <p className="text-[11px] text-red-600" role="alert" id={`${id}-error`}>
          {error}
        </p>
      )}
    </div>
  );
}

// ─────────────────────────────────────────────────────────────────────────────
// File-Level Component: Empty State
// ─────────────────────────────────────────────────────────────────────────────
function EmptyState({
  filtered,
  onReset,
}: {
  filtered: boolean;
  onReset: () => void;
}) {
  return (
    <div className="py-16 text-center">
      <div className="w-14 h-14 rounded-full bg-[#f0e0df] text-[#5a0000] grid place-items-center mx-auto mb-4">
        {filtered ? (
          <Search className="h-6 w-6" strokeWidth={1.75} aria-hidden="true" />
        ) : (
          <CreditCard className="h-6 w-6" strokeWidth={1.75} aria-hidden="true" />
        )}
      </div>
      <p className="text-sm font-semibold text-[#5a0000] mb-1">
        {filtered ? "No payment records match your filters" : "No payment records available"}
      </p>
      <p className="text-xs text-[#8a5a58] max-w-[320px] mx-auto mb-4">
        {filtered
          ? "Try adjusting your search keyword, fee year, status, or business type filters."
          : "Click \"+ Record Payment\" above to record the first annual garbage collection fee."}
      </p>
      {filtered && (
        <button
          type="button"
          onClick={onReset}
          className="inline-flex items-center gap-1.5 rounded border border-[#dcc6c4] bg-white px-3 py-1.5 text-xs font-semibold text-[#5a0000] hover:bg-[#f0e0df] transition-colors"
        >
          Reset All Filters
        </button>
      )}
    </div>
  );
}

// ─────────────────────────────────────────────────────────────────────────────
// File-Level Component: Table Pagination
// ─────────────────────────────────────────────────────────────────────────────
function Pagination({
  total,
  page,
  pageSize,
  onPage,
}: {
  total: number;
  page: number;
  pageSize: number;
  onPage: (p: number) => void;
}) {
  const totalPages = Math.ceil(total / pageSize);
  if (totalPages <= 1) return null;

  return (
    <div className="flex items-center justify-between px-6 py-3 border-t border-[#f0e6e5] bg-[#fcf8f7] rounded-b-lg">
      <p className="text-[11px] text-[#8a5a58]">
        Showing page {page} of {totalPages} ({total} records total)
      </p>
      <div className="flex items-center gap-1.5">
        <button
          type="button"
          onClick={() => onPage(page - 1)}
          disabled={page === 1}
          className="px-2.5 py-1 rounded border border-[#dcc6c4] text-xs text-[#5a0000] bg-white disabled:opacity-40 disabled:cursor-not-allowed hover:bg-[#f0e0df] transition-colors"
          aria-label="Previous page"
        >
          ←
        </button>
        {Array.from({ length: totalPages }, (_, i) => i + 1).map((p) => (
          <button
            key={p}
            type="button"
            onClick={() => onPage(p)}
            className={`px-2.5 py-1 rounded border text-xs font-medium transition-colors ${
              p === page
                ? "border-[#800000] bg-[#800000] text-white"
                : "border-[#dcc6c4] bg-white text-[#5a0000] hover:bg-[#f0e0df]"
            }`}
            aria-label={`Page ${p}`}
            aria-current={p === page ? "page" : undefined}
          >
            {p}
          </button>
        ))}
        <button
          type="button"
          onClick={() => onPage(page + 1)}
          disabled={page === totalPages}
          className="px-2.5 py-1 rounded border border-[#dcc6c4] text-xs text-[#5a0000] bg-white disabled:opacity-40 disabled:cursor-not-allowed hover:bg-[#f0e0df] transition-colors"
          aria-label="Next page"
        >
          →
        </button>
      </div>
    </div>
  );
}

// ─────────────────────────────────────────────────────────────────────────────
// File-Level Component: Row Action Menu
// ─────────────────────────────────────────────────────────────────────────────
function ActionMenu({
  record,
  onView,
  onUpdatePayment,
}: {
  record: PaymentRecord;
  onView: (r: PaymentRecord) => void;
  onUpdatePayment: (r: PaymentRecord) => void;
}) {
  const [open, setOpen] = useState(false);
  const ref = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!open) return;
    function handler(e: MouseEvent) {
      if (ref.current && !ref.current.contains(e.target as Node)) {
        setOpen(false);
      }
    }
    document.addEventListener("mousedown", handler);
    return () => document.removeEventListener("mousedown", handler);
  }, [open]);

  return (
    <div className="relative inline-block text-left" ref={ref}>
      <button
        type="button"
        onClick={() => setOpen((prev) => !prev)}
        className="p-1.5 rounded hover:bg-[#f0e0df] text-[#8a5a58] hover:text-[#5a0000] transition-colors"
        aria-label={`Actions for payment record ${record.id}`}
        aria-expanded={open}
        aria-haspopup="menu"
      >
        <span className="text-lg leading-none">⋯</span>
      </button>

      {open && (
        <div
          role="menu"
          className="absolute right-0 z-20 mt-1 w-48 rounded-lg border border-[#f0e6e5] bg-white shadow-[0_4px_16px_rgba(90,0,0,0.12)] py-1"
        >
          <button
            role="menuitem"
            type="button"
            onClick={() => {
              onView(record);
              setOpen(false);
            }}
            className="flex w-full items-center gap-2 px-4 py-2 text-sm text-[#5a0000] hover:bg-[#fcf8f7] transition-colors text-left"
          >
            <Eye className="h-4 w-4" strokeWidth={1.75} aria-hidden="true" /> View Details
          </button>

          {record.status === "unpaid" ? (
            <button
              role="menuitem"
              type="button"
              onClick={() => {
                onUpdatePayment(record);
                setOpen(false);
              }}
              className="flex w-full items-center gap-2 px-4 py-2 text-sm font-semibold text-emerald-700 hover:bg-emerald-50 transition-colors text-left"
            >
              <CreditCard className="h-4 w-4" strokeWidth={1.75} aria-hidden="true" /> Record Payment
            </button>
          ) : (
            <button
              role="menuitem"
              type="button"
              onClick={() => {
                onUpdatePayment(record);
                setOpen(false);
              }}
              className="flex w-full items-center gap-2 px-4 py-2 text-sm text-[#5a0000] hover:bg-[#fcf8f7] transition-colors text-left"
            >
              <Pencil className="h-4 w-4" strokeWidth={1.75} aria-hidden="true" /> Update Status
            </button>
          )}
        </div>
      )}
    </div>
  );
}

// ─────────────────────────────────────────────────────────────────────────────
// File-Level Component: View Payment Details Modal
// ─────────────────────────────────────────────────────────────────────────────
function ViewPaymentDetailsModal({
  record,
  onClose,
  onRecordPayment,
}: {
  record: PaymentRecord;
  onClose: () => void;
  onRecordPayment: (r: PaymentRecord) => void;
}) {
  useEffect(() => {
    function handler(e: KeyboardEvent) {
      if (e.key === "Escape") onClose();
    }
    document.addEventListener("keydown", handler);
    return () => document.removeEventListener("keydown", handler);
  }, [onClose]);

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center p-4"
      role="dialog"
      aria-modal="true"
      aria-label={`Payment details for ${record.businessName}`}
    >
      <div
        className="absolute inset-0 bg-[#1a0000]/40 backdrop-blur-sm"
        onClick={onClose}
        aria-hidden="true"
      />
      <div className="relative z-10 w-full max-w-lg rounded-xl bg-white border border-[#f0e6e5] shadow-[0_8px_32px_rgba(90,0,0,0.18)]">
        {/* Modal Header */}
        <div className="flex items-start justify-between px-6 py-4 border-b border-[#f0e6e5]">
          <div>
            <h3 className="font-serif text-[16px] text-[#5a0000]">
              Payment Record Details
            </h3>
            <p className="text-xs text-[#8a5a58] mt-0.5">
              Record ID: <span className="font-mono">{record.id}</span>
            </p>
          </div>
          <button
            type="button"
            onClick={onClose}
            className="ml-4 p-1.5 rounded hover:bg-[#f0e0df] text-[#8a5a58] hover:text-[#5a0000] transition-colors"
            aria-label="Close details"
          >
            ✕
          </button>
        </div>

        {/* Modal Body */}
        <div className="px-6 py-5 space-y-3.5">
          <div className="grid grid-cols-[160px_1fr] gap-2 text-sm">
            <span className="text-[#8a5a58] font-medium shrink-0">Business Name</span>
            <span className="font-semibold text-[#5a0000]">{record.businessName}</span>
          </div>
          <div className="grid grid-cols-[160px_1fr] gap-2 text-sm">
            <span className="text-[#8a5a58] font-medium shrink-0">Registration No.</span>
            <span className="font-mono text-[13px]">{record.registrationNumber}</span>
          </div>
          <div className="grid grid-cols-[160px_1fr] gap-2 text-sm">
            <span className="text-[#8a5a58] font-medium shrink-0">Business Type</span>
            <span>{record.businessType}</span>
          </div>
          <div className="grid grid-cols-[160px_1fr] gap-2 text-sm">
            <span className="text-[#8a5a58] font-medium shrink-0">Fee Assessment Year</span>
            <span className="font-semibold">FY {record.feeYear}</span>
          </div>
          <div className="grid grid-cols-[160px_1fr] gap-2 text-sm">
            <span className="text-[#8a5a58] font-medium shrink-0">Annual Fee Amount</span>
            <span className="font-bold text-[#5a0000]">{formatLKR(record.amount)}</span>
          </div>
          <div className="grid grid-cols-[160px_1fr] gap-2 text-sm items-center">
            <span className="text-[#8a5a58] font-medium shrink-0">Payment Status</span>
            <div>
              <PaymentStatusBadge status={record.status} />
            </div>
          </div>
          <div className="grid grid-cols-[160px_1fr] gap-2 text-sm">
            <span className="text-[#8a5a58] font-medium shrink-0">Payment Date</span>
            <span>{formatDate(record.paymentDate)}</span>
          </div>
          {record.receiptNumber && (
            <div className="grid grid-cols-[160px_1fr] gap-2 text-sm">
              <span className="text-[#8a5a58] font-medium shrink-0">Receipt / Ref No.</span>
              <span className="font-mono text-[#5a0000] bg-[#faf4f3] px-2 py-0.5 rounded border border-[#f0e6e5] w-fit">
                {record.receiptNumber}
              </span>
            </div>
          )}
          {record.notes && (
            <div className="grid grid-cols-[160px_1fr] gap-2 text-sm">
              <span className="text-[#8a5a58] font-medium shrink-0">Officer Remarks</span>
              <span className="text-[#555] bg-[#fcf8f7] p-2.5 rounded border border-[#f0e6e5] text-xs leading-relaxed">
                {record.notes}
              </span>
            </div>
          )}
          <div className="grid grid-cols-[160px_1fr] gap-2 text-xs text-[#8a5a58] pt-2 border-t border-[#f0e6e5]">
            <span>Last Updated</span>
            <span>{formatDate(record.updatedAt)}</span>
          </div>
        </div>

        {/* Modal Footer */}
        <div className="px-6 py-4 border-t border-[#f0e6e5] flex items-center justify-between bg-[#fcf8f7] rounded-b-xl">
          {record.status === "unpaid" ? (
            <button
              type="button"
              onClick={() => {
                onClose();
                onRecordPayment(record);
              }}
              className="btn-hover-fx inline-flex items-center gap-1.5 rounded bg-[#800000] px-3.5 py-1.5 text-xs font-semibold text-white shadow-sm hover:bg-[#5a0000]"
            >
              <CreditCard className="h-4 w-4" strokeWidth={1.75} aria-hidden="true" /> Record Payment Now
            </button>
          ) : (
            <div />
          )}
          <button
            type="button"
            onClick={onClose}
            className="px-4 py-1.5 rounded border border-[#dcc6c4] bg-white text-xs font-semibold text-[#5a0000] hover:bg-[#f0e0df] transition-colors ml-auto"
          >
            Close
          </button>
        </div>
      </div>
    </div>
  );
}

// ─────────────────────────────────────────────────────────────────────────────
// File-Level Component: Record / Update Payment Drawer Inner Form
// ─────────────────────────────────────────────────────────────────────────────
interface PaymentDrawerFormData {
  businessId: string;
  registrationNumber: string;
  businessType: string;
  feeYear: number;
  amount: string;
  status: "paid" | "unpaid";
  paymentDate: string;
  receiptNumber: string;
  notes: string;
}

interface PaymentDrawerErrors {
  businessId?: string;
  feeYear?: string;
  amount?: string;
  status?: string;
  paymentDate?: string;
  duplicate?: string;
}

function RecordPaymentDrawerForm({
  editRecord,
  defaultYear,
  allBusinesses,
  existingRecords,
  onClose,
  onSave,
  onSwitchToEdit,
  onSubmittingChange,
}: {
  editRecord: PaymentRecord | null;
  defaultYear: number;
  allBusinesses: Business[];
  existingRecords: PaymentRecord[];
  onClose: () => void;
  onSave: (record: PaymentRecord, isUpdate: boolean) => Promise<boolean>;
  onSwitchToEdit: (record: PaymentRecord) => void;
  onSubmittingChange: (busy: boolean) => void;
}) {
  const isEditMode = editRecord !== null;

  // Initialize form state directly from props (re-mounts via key on record switch)
  const [form, setForm] = useState<PaymentDrawerFormData>(() => ({
    businessId: editRecord ? editRecord.businessId : "",
    registrationNumber: editRecord ? editRecord.registrationNumber : "",
    businessType: editRecord ? editRecord.businessType : "",
    feeYear: editRecord ? editRecord.feeYear : defaultYear,
    amount: editRecord ? String(editRecord.amount) : "",
    status: editRecord
      ? editRecord.status === "unpaid"
        ? "paid"
        : editRecord.status
      : "paid",
    paymentDate: editRecord?.paymentDate || getTodayISODate(),
    receiptNumber: editRecord?.receiptNumber || "",
    notes: editRecord?.notes || "",
  }));

  const [errors, setErrors] = useState<PaymentDrawerErrors>({});
  const [submitting, setSubmitting] = useState(false);
  const [submitted, setSubmitted] = useState(false);
  const [serverError, setServerError] = useState<string | null>(null);
  const [remoteCheck, setRemoteCheck] = useState<{
    key: string;
    record: PaymentRecord | null;
  }>({ key: "", record: null });

  const selectionKey =
    !isEditMode && form.businessId && form.feeYear
      ? `${form.businessId}:${form.feeYear}`
      : "";

  // Check the live backend for an existing active record for (businessId, feeYear)
  // so selecting a different year than the page filter still catches duplicates
  // and offers a one-click jump to update that existing record.
  useEffect(() => {
    if (!selectionKey) return;
    let active = true;
    fetchPayments({
      businessId: form.businessId,
      year: Number(form.feeYear),
      limit: 1,
    })
      .then((res) => {
        if (!active) return;
        const first = (res.payments ?? [])[0] as PaymentRecord | undefined;
        setRemoteCheck({ key: selectionKey, record: first ?? null });
      })
      .catch(() => {
        if (!active) return;
        setRemoteCheck({ key: selectionKey, record: null });
      });
    return () => {
      active = false;
    };
  }, [selectionKey, form.businessId, form.feeYear]);

  const localDuplicate = useMemo(() => {
    if (isEditMode || !form.businessId || !form.feeYear) return null;
    return (
      existingRecords.find(
        (r) => r.businessId === form.businessId && r.feeYear === Number(form.feeYear)
      ) ?? null
    );
  }, [isEditMode, existingRecords, form.businessId, form.feeYear]);

  const existingMatch =
    !isEditMode && selectionKey
      ? remoteCheck.key === selectionKey
        ? remoteCheck.record
        : localDuplicate
      : null;

  const setBusy = (busy: boolean) => {
    setSubmitting(busy);
    onSubmittingChange(busy);
  };

  // Close on Escape key
  useEffect(() => {
    function handler(e: KeyboardEvent) {
      if (e.key === "Escape" && !submitting) onClose();
    }
    document.addEventListener("keydown", handler);
    return () => document.removeEventListener("keydown", handler);
  }, [submitting, onClose]);

  // Handle business selection change (reads live business tariff price from DB)
  function handleBusinessChange(e: React.ChangeEvent<HTMLSelectElement>) {
    const selectedId = e.target.value;
    const selectedBiz = allBusinesses.find((b) => b.id === selectedId);

    if (selectedBiz) {
      const livePrice = typeof selectedBiz.price === "number" ? selectedBiz.price : 0;
      setForm((prev) => ({
        ...prev,
        businessId: selectedBiz.id,
        registrationNumber: selectedBiz.registrationNumber,
        businessType: selectedBiz.businessType,
        amount: livePrice > 0 ? String(livePrice) : "",
      }));
    } else {
      setForm((prev) => ({
        ...prev,
        businessId: "",
        registrationNumber: "",
        businessType: "",
        amount: "",
      }));
    }

    if (errors.businessId || errors.duplicate) {
      setErrors((prev) => ({ ...prev, businessId: undefined, duplicate: undefined }));
    }
    if (serverError) setServerError(null);
  }

  function handleInputChange(
    e: React.ChangeEvent<HTMLInputElement | HTMLSelectElement | HTMLTextAreaElement>
  ) {
    const { name, value } = e.target;
    setForm((prev) => ({ ...prev, [name]: value }));
    if (errors[name as keyof PaymentDrawerErrors] || errors.duplicate) {
      setErrors((prev) => ({
        ...prev,
        [name]: undefined,
        duplicate: undefined,
      }));
    }
    if (serverError) setServerError(null);
  }

  function handleStatusChange(e: React.ChangeEvent<HTMLSelectElement>) {
    const newStatus = e.target.value as "paid" | "unpaid";
    setForm((prev) => ({
      ...prev,
      status: newStatus,
      paymentDate: newStatus === "paid" ? prev.paymentDate || getTodayISODate() : "",
    }));
    if (errors.status || errors.paymentDate) {
      setErrors((prev) => ({ ...prev, status: undefined, paymentDate: undefined }));
    }
    if (serverError) setServerError(null);
  }

  function validate(): PaymentDrawerErrors {
    const errs: PaymentDrawerErrors = {};

    if (!form.businessId) {
      errs.businessId = "Please select a registered business.";
    }

    if (!form.feeYear || isNaN(Number(form.feeYear))) {
      errs.feeYear = "Please select a valid fee assessment year.";
    }

    const moneyCheck = isValidMoneyInput(form.amount, form.status === "unpaid");
    if (!moneyCheck.ok) {
      errs.amount = moneyCheck.error || "Enter a valid annual fee amount.";
    }

    if (form.status === "paid") {
      if (!form.paymentDate.trim()) {
        errs.paymentDate = "Payment date is required when status is Paid.";
      }
    }

    // Check against live backend match (falls back to loaded records if pending)
    if (!isEditMode && existingMatch) {
      errs.duplicate =
        existingMatch.status === "unpaid"
          ? `An unpaid fee record already exists for FY ${existingMatch.feeYear}. Use the button below to mark that record as Paid.`
          : `FY ${existingMatch.feeYear} is already marked Paid${existingMatch.receiptNumber ? ` (Receipt: ${existingMatch.receiptNumber})` : ""}.`;
    }

    return errs;
  }

  async function handleSubmit(e: React.FormEvent) {
    e.preventDefault();
    setSubmitted(true);
    setServerError(null);
    const errs = validate();

    if (Object.keys(errs).length > 0) {
      setErrors(errs);
      if (!errs.duplicate) {
        setServerError("Please fix the highlighted fields above before saving.");
      }
      return;
    }

    setBusy(true);

    const selectedBiz = allBusinesses.find((b) => b.id === form.businessId);
    const businessName = selectedBiz
      ? selectedBiz.businessName
      : editRecord?.businessName || "Unknown";

    const savedRecord: PaymentRecord = {
      id: editRecord ? editRecord.id : "",
      businessId: form.businessId,
      businessName,
      registrationNumber: form.registrationNumber,
      businessType: form.businessType,
      feeYear: Number(form.feeYear),
      amount: Number(form.amount),
      status: form.status,
      paymentDate: form.status === "paid" ? form.paymentDate : undefined,
      // Leave blank when not manually supplied so the server assigns an official sequential receipt number.
      receiptNumber:
        form.status === "paid" ? form.receiptNumber.trim() || undefined : undefined,
      notes: form.notes.trim() || undefined,
      updatedAt: getTodayISODate(),
    };

    try {
      await onSave(savedRecord, isEditMode);
    } catch (err) {
      setServerError(extractApiError(err, "Could not save payment record. Please try again."));
    } finally {
      setBusy(false);
    }
  }

  const inputCls = (err?: string) =>
    `w-full rounded border ${
      err
        ? "border-red-400 focus:ring-red-300"
        : "border-[#dcc6c4] focus:ring-[#800000]/30"
    } bg-white px-3 py-2 text-sm text-[#4a4a4a] shadow-xs focus:outline-none focus:ring-2 transition placeholder:text-[#c0a8a6]`;

  const readOnlyCls =
    "w-full rounded border border-[#e5d8d7] bg-[#faf4f3] px-3 py-2 text-sm text-[#5a0000] font-medium shadow-2xs cursor-not-allowed select-none";

  return (
    <>
      {/* Scrollable Form Body */}
      <form
        id="record-payment-form"
        onSubmit={handleSubmit}
        noValidate
        className="flex-1 overflow-y-auto px-6 py-5 space-y-6"
      >
        {/* ── Section 1: Business Information ──────────────────────────── */}
        <section>
          <h3 className="text-[11px] font-bold uppercase tracking-wider text-[#8a5a58] mb-4 pb-2 border-b border-[#f0e6e5]">
            Section 1: Business Information
          </h3>
          <div className="space-y-4">
            <FormField
              id="businessId"
              label="Select Business"
              required
              error={submitted ? errors.businessId : undefined}
            >
              {isEditMode ? (
                <input
                  type="text"
                  readOnly
                  value={`${editRecord?.businessName} (${editRecord?.registrationNumber})`}
                  className={readOnlyCls}
                  aria-label="Selected business"
                />
              ) : (
                <select
                  id="businessId"
                  name="businessId"
                  value={form.businessId}
                  onChange={handleBusinessChange}
                  className={inputCls(submitted ? errors.businessId : undefined)}
                  aria-required="true"
                  aria-describedby={
                    submitted && errors.businessId ? "businessId-error" : undefined
                  }
                >
                  <option value="" disabled>
                    Select a registered business…
                  </option>
                  {allBusinesses.map((b) => (
                    <option key={b.id} value={b.id}>
                      {b.businessName} — {b.registrationNumber} ({b.businessType})
                    </option>
                  ))}
                </select>
              )}
            </FormField>

            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3.5">
              <FormField
                id="registrationNumber"
                label="Business Registration Number"
              >
                <input
                  id="registrationNumber"
                  name="registrationNumber"
                  type="text"
                  readOnly
                  value={form.registrationNumber || "— Auto-filled upon selection —"}
                  className={readOnlyCls}
                  tabIndex={-1}
                  aria-label="Business registration number (read-only)"
                />
              </FormField>

              <FormField id="businessType" label="Business Type">
                <input
                  id="businessType"
                  name="businessType"
                  type="text"
                  readOnly
                  value={form.businessType || "— Auto-filled upon selection —"}
                  className={readOnlyCls}
                  tabIndex={-1}
                  aria-label="Business type (read-only)"
                />
              </FormField>
            </div>
          </div>
        </section>

        {/* ── Section 2: Payment Information ───────────────────────────── */}
        <section>
          <h3 className="text-[11px] font-bold uppercase tracking-wider text-[#8a5a58] mb-4 pb-2 border-b border-[#f0e6e5]">
            Section 2: Payment Information
          </h3>
          <div className="space-y-4">
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3.5">
              <FormField
                id="feeYear"
                label="Fee Year"
                required
                error={submitted ? errors.feeYear : undefined}
              >
                <select
                  id="feeYear"
                  name="feeYear"
                  value={form.feeYear}
                  onChange={handleInputChange}
                  className={inputCls(submitted ? errors.feeYear : undefined)}
                  aria-required="true"
                >
                  {AVAILABLE_PAYMENT_YEARS.map((y) => (
                    <option key={y} value={y}>
                      FY {y}
                    </option>
                  ))}
                </select>
              </FormField>

              <FormField
                id="amount"
                label="Annual Fee Amount (LKR)"
                required
                error={submitted ? errors.amount : undefined}
              >
                <div className="relative">
                  <span
                    className="absolute left-3 top-1/2 -translate-y-1/2 text-xs font-semibold text-[#8a5a58]"
                    aria-hidden="true"
                  >
                    LKR
                  </span>
                  <input
                    id="amount"
                    name="amount"
                    type="number"
                    min="1"
                    step="50"
                    value={form.amount}
                    onChange={handleInputChange}
                    placeholder="e.g. 2000"
                    className={`${inputCls(
                      submitted ? errors.amount : undefined
                    )} pl-11 font-medium`}
                    aria-required="true"
                  />
                </div>
              </FormField>
            </div>

            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3.5">
              <FormField
                id="status"
                label="Payment Status"
                required
                error={submitted ? errors.status : undefined}
              >
                <select
                  id="status"
                  name="status"
                  value={form.status}
                  onChange={handleStatusChange}
                  className={inputCls(submitted ? errors.status : undefined)}
                  aria-required="true"
                >
                  <option value="paid">Paid (Payment Completed)</option>
                  <option value="unpaid">Unpaid (Annual Fee Due)</option>
                </select>
              </FormField>

              <FormField
                id="paymentDate"
                label="Payment Date"
                required={form.status === "paid"}
                error={submitted ? errors.paymentDate : undefined}
              >
                <input
                  id="paymentDate"
                  name="paymentDate"
                  type="date"
                  disabled={form.status === "unpaid"}
                  value={form.paymentDate}
                  onChange={handleInputChange}
                  className={
                    form.status === "unpaid"
                      ? readOnlyCls
                      : inputCls(submitted ? errors.paymentDate : undefined)
                  }
                  aria-required={form.status === "paid"}
                />
                {form.status === "unpaid" && (
                  <p className="text-[10px] text-[#8a5a58]">
                    Date is not required for unpaid obligations.
                  </p>
                )}
              </FormField>
            </div>

            {form.status === "paid" && (
              <FormField id="receiptNumber" label="Receipt / Voucher Number (Optional)">
                <input
                  id="receiptNumber"
                  name="receiptNumber"
                  type="text"
                  value={form.receiptNumber}
                  onChange={handleInputChange}
                  maxLength={30}
                  placeholder={`e.g. REC-${form.feeYear}-0001 (auto-generated if blank)`}
                  className={inputCls()}
                />
              </FormField>
            )}

            <FormField id="notes" label="Officer Remarks / Notes (Optional)">
              <textarea
                id="notes"
                name="notes"
                rows={2}
                value={form.notes}
                onChange={handleInputChange}
                maxLength={250}
                placeholder="e.g. Paid in full via direct bank transfer / Counter cash payment."
                className={`${inputCls()} resize-none`}
              />
            </FormField>
          </div>
        </section>

        {/* Short receipt hint */}
        <p className="text-[11px] text-[#8a5a58]">
          Leave Receipt Number blank to auto-assign the next official sequential number.
        </p>
      </form>

      {/* Pinned Duplicate-Year Recovery Notice (Always Visible Above Footer) */}
      {!isEditMode && existingMatch && (
        <div
          id="existing-match-alert"
          role="alert"
          aria-live="assertive"
          className={`shrink-0 mx-6 mb-3 rounded-lg border p-3.5 text-xs leading-relaxed flex items-start gap-2.5 ${
            existingMatch.status === "unpaid"
              ? "border-amber-300 bg-amber-50 text-amber-950"
              : "border-red-300 bg-red-50 text-red-900"
          }`}
        >
          <AlertTriangle
            className={`h-4 w-4 shrink-0 mt-0.5 ${
              existingMatch.status === "unpaid" ? "text-amber-700" : "text-red-700"
            }`}
            strokeWidth={1.75}
            aria-hidden="true"
          />
          <div className="flex-1 space-y-2">
            <div>
              <p className="font-semibold">
                {existingMatch.status === "unpaid"
                  ? `FY ${existingMatch.feeYear} fee record already exists (Unpaid)`
                  : `FY ${existingMatch.feeYear} payment already recorded (Paid)`}
              </p>
              <p className="mt-0.5">
                {existingMatch.status === "unpaid"
                  ? `${existingMatch.businessName} already has an unpaid FY ${existingMatch.feeYear} assessment (${formatLKR(existingMatch.amount)}). Update that record instead of creating a duplicate.`
                  : `${existingMatch.businessName} is already marked Paid${existingMatch.receiptNumber ? ` (Receipt: ${existingMatch.receiptNumber})` : ""}${existingMatch.paymentDate ? ` on ${formatDate(existingMatch.paymentDate)}` : ""}.`}
              </p>
            </div>
            <button
              type="button"
              onClick={() => onSwitchToEdit(existingMatch)}
              className="inline-flex items-center gap-1.5 rounded border border-[#800000] bg-[#800000] px-3 py-1.5 text-[11.5px] font-semibold text-white hover:bg-[#5a0000] transition-colors cursor-pointer"
            >
              {existingMatch.status === "unpaid"
                ? `Mark Existing FY ${existingMatch.feeYear} as Paid`
                : `Open Existing FY ${existingMatch.feeYear} Record`}
            </button>
          </div>
        </div>
      )}

      {/* Pinned Inline Validation / Server Error Alert (Always Visible Above Footer) */}
      {serverError && (
        <div
          role="alert"
          aria-live="assertive"
          className="shrink-0 mx-6 mb-3 rounded-lg border border-red-300 bg-red-50 px-3.5 py-2.5 text-xs text-red-900 flex items-start gap-2.5"
        >
          <AlertTriangle className="h-4 w-4 text-red-700 shrink-0 mt-0.5" strokeWidth={1.75} aria-hidden="true" />
          <div className="flex-1 leading-relaxed">
            <p className="font-semibold text-red-900">Could not save payment</p>
            <p className="mt-0.5">{serverError}</p>
          </div>
          <button
            type="button"
            onClick={() => setServerError(null)}
            className="p-0.5 rounded text-red-700 hover:bg-red-100 transition-colors shrink-0"
            aria-label="Dismiss error"
          >
            <X className="h-3.5 w-3.5" strokeWidth={2} />
          </button>
        </div>
      )}

      {/* Drawer Footer */}
      <div className="shrink-0 px-6 py-4 border-t border-[#f0e6e5] bg-white flex items-center justify-end gap-3">
        <button
          type="button"
          onClick={() => !submitting && onClose()}
          disabled={submitting}
          className="px-4 py-2 rounded border border-[#dcc6c4] bg-white text-sm font-semibold text-[#5a0000] hover:bg-[#f0e0df] transition-colors disabled:opacity-50"
        >
          Cancel
        </button>
        <button
          type="submit"
          form="record-payment-form"
          disabled={submitting || (!isEditMode && Boolean(existingMatch))}
          aria-describedby={!isEditMode && existingMatch ? "existing-match-alert" : undefined}
          className="btn-hover-fx inline-flex items-center gap-2 px-5 py-2 rounded bg-[#800000] text-sm font-semibold text-white shadow-sm hover:bg-[#5a0000] transition-colors disabled:opacity-50 disabled:cursor-not-allowed"
        >
          {submitting ? (
            <>
              <span
                className="w-3.5 h-3.5 rounded-full border-2 border-white/40 border-t-white animate-spin shrink-0"
                aria-hidden="true"
              />
              Saving…
            </>
          ) : !isEditMode && existingMatch ? (
            "Use Existing Record Above"
          ) : (
            <>
              <Save className="h-4 w-4" strokeWidth={1.75} aria-hidden="true" />
              {isEditMode ? "Save Changes" : "Save Payment"}
            </>
          )}
        </button>
      </div>
    </>
  );
}

// ─────────────────────────────────────────────────────────────────────────────
// File-Level Component: Record / Update Payment Drawer Container
// ─────────────────────────────────────────────────────────────────────────────
function RecordPaymentDrawer({
  open,
  editRecord,
  defaultYear,
  allBusinesses,
  existingRecords,
  onClose,
  onSave,
  onSwitchToEdit,
}: {
  open: boolean;
  editRecord: PaymentRecord | null;
  defaultYear: number;
  allBusinesses: Business[];
  existingRecords: PaymentRecord[];
  onClose: () => void;
  onSave: (record: PaymentRecord, isUpdate: boolean) => Promise<boolean>;
  onSwitchToEdit: (record: PaymentRecord) => void;
}) {
  const isEditMode = editRecord !== null;
  const [drawerBusy, setDrawerBusy] = useState(false);

  return (
    <>
      {/* Backdrop */}
      <div
        className={`fixed inset-0 z-40 bg-[#1a0000]/40 backdrop-blur-sm transition-opacity duration-300 ${
          open ? "opacity-100 pointer-events-auto" : "opacity-0 pointer-events-none"
        }`}
        onClick={() => !drawerBusy && onClose()}
        aria-hidden="true"
      />

      {/* Sliding Drawer Container */}
      <div
        role="dialog"
        aria-modal="true"
        aria-label={isEditMode ? "Update Payment Record" : "Record Annual Fee Payment"}
        className={`fixed top-0 right-0 z-50 h-full w-full max-w-[540px] bg-white shadow-[0_0_40px_rgba(90,0,0,0.18)] flex flex-col transition-transform duration-300 ease-out ${
          open ? "translate-x-0" : "translate-x-full"
        }`}
      >
        {/* Drawer Header */}
        <div className="flex items-start justify-between px-6 py-4 border-b border-[#f0e6e5] bg-white shrink-0">
          <div>
            <h2 className="font-serif text-[18px] text-[#5a0000]">
              {isEditMode ? "Update Fee Payment Record" : "Record Annual Fee Payment"}
            </h2>
            <p className="text-[12px] text-[#8a5a58] mt-0.5 leading-snug max-w-[360px]">
              {isEditMode
                ? `Update payment receipt details or fee obligation for ${editRecord?.businessName}.`
                : "Enter the payment information for a registered business."}
            </p>
          </div>
          <button
            type="button"
            onClick={() => !drawerBusy && onClose()}
            disabled={drawerBusy}
            className="ml-3 mt-0.5 p-1.5 rounded hover:bg-[#f0e0df] text-[#8a5a58] hover:text-[#5a0000] transition-colors disabled:opacity-50 shrink-0"
            aria-label="Close drawer"
          >
            ✕
          </button>
        </div>

        {/* Scrollable form body rendered with key to re-mount on record change */}
        {open && (
          <RecordPaymentDrawerForm
            key={editRecord ? `edit-${editRecord.id}` : `create-${defaultYear}`}
            editRecord={editRecord}
            defaultYear={defaultYear}
            allBusinesses={allBusinesses}
            existingRecords={existingRecords}
            onClose={onClose}
            onSave={onSave}
            onSwitchToEdit={onSwitchToEdit}
            onSubmittingChange={setDrawerBusy}
          />
        )}
      </div>
    </>
  );
}

// ─────────────────────────────────────────────────────────────────────────────
// File-Level Component: Toast Notification
// ─────────────────────────────────────────────────────────────────────────────
function ToastNotification({
  message,
  onDismiss,
}: {
  message: string;
  onDismiss: () => void;
}) {
  useEffect(() => {
    const timer = setTimeout(onDismiss, 4500);
    return () => clearTimeout(timer);
  }, [onDismiss]);

  return (
    <div
      role="status"
      aria-live="polite"
      className="fixed bottom-6 right-6 z-50 flex items-center gap-3 rounded-lg border border-emerald-200 bg-white px-4 py-3 shadow-[0_4px_20px_rgba(0,0,0,0.12)] animate-in fade-in slide-in-from-bottom-2 duration-300"
    >
      <span className="text-emerald-600 text-lg" aria-hidden="true">
        ✓
      </span>
      <p className="text-sm font-medium text-emerald-800">{message}</p>
      <button
        type="button"
        onClick={onDismiss}
        className="ml-2 text-[#8a5a58] hover:text-[#5a0000] text-xs"
        aria-label="Dismiss toast"
      >
        ✕
      </button>
    </div>
  );
}

// ─────────────────────────────────────────────────────────────────────────────
// Main Page Component
// ─────────────────────────────────────────────────────────────────────────────
export default function PaymentManagementPage() {
  // ── State ─────────────────────────────────────────────────────────────────
  const [records, setRecords] = useState<PaymentRecord[]>([]);
  const [search, setSearch] = useState("");
  const [yearFilter, setYearFilter] = useState<number | "all">(CURRENT_COLOMBO_YEAR);
  const [statusFilter, setStatusFilter] = useState<"all" | "paid" | "unpaid">("all");
  const [typeFilter, setTypeFilter] = useState<string>("all");
  const [page, setPage] = useState(1);

  // Drawer & modal controls
  const { user } = useAuth();
  const [liveBusinesses, setLiveBusinesses] = useState<Business[]>([]);
  const [loading, setLoading] = useState(true);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);
  const [drawerOpen, setDrawerOpen] = useState(false);
  const [editingRecord, setEditingRecord] = useState<PaymentRecord | null>(null);
  const [viewingRecord, setViewingRecord] = useState<PaymentRecord | null>(null);
  const [toastMessage, setToastMessage] = useState<string | null>(null);

  // Sync strictly with live backend API
  useEffect(() => {
    let active = true;
    const year = yearFilter === "all" ? undefined : yearFilter;
    const tid = window.setTimeout(() => {
      setLoading(true);
      setErrorMsg(null);
      Promise.all([
        fetchPayments({ year, limit: 200 }),
        fetchBusinesses({ limit: 200 }),
      ])
        .then(([payRes, bizRes]) => {
          if (!active) return;
          setRecords((payRes.payments ?? []) as PaymentRecord[]);
          setLiveBusinesses((bizRes.businesses ?? []) as Business[]);
        })
        .catch((err) => {
          if (!active) return;
          setRecords([]);
          setLiveBusinesses([]);
          setErrorMsg(err instanceof Error ? err.message : "Failed to load payment records.");
        })
        .finally(() => {
          if (active) setLoading(false);
        });
    }, 0);
    return () => {
      active = false;
      window.clearTimeout(tid);
    };
  }, [yearFilter]);

  // ── Derived Statistics ────────────────────────────────────────────────────
  // Uses the currently selected fee year for consistent metrics
  const stats = useMemo(
    () => computePaymentStats(records, yearFilter),
    [records, yearFilter]
  );

  // ── Filtered & Paginated Records ──────────────────────────────────────────
  const filteredRecords = useMemo(() => {
    const q = search.trim().toLowerCase();
    return records.filter((r) => {
      const matchesSearch =
        !q ||
        r.businessName.toLowerCase().includes(q) ||
        r.registrationNumber.toLowerCase().includes(q) ||
        (r.receiptNumber && r.receiptNumber.toLowerCase().includes(q));

      const matchesYear =
        yearFilter === "all" || r.feeYear === Number(yearFilter);

      const matchesStatus =
        statusFilter === "all" || r.status === statusFilter;

      const matchesType =
        typeFilter === "all" || r.businessType === typeFilter;

      return matchesSearch && matchesYear && matchesStatus && matchesType;
    });
  }, [records, search, yearFilter, statusFilter, typeFilter]);

  const paginatedRecords = useMemo(() => {
    return filteredRecords.slice((page - 1) * PAGE_SIZE, page * PAGE_SIZE);
  }, [filteredRecords, page]);

  const hasActiveFilters =
    search.trim() !== "" ||
    yearFilter !== CURRENT_COLOMBO_YEAR ||
    statusFilter !== "all" ||
    typeFilter !== "all";

  // ── Event Handlers (Updating page without setState in useEffect) ─────────
  const handleSearchChange = (value: string) => {
    setSearch(value);
    setPage(1);
  };

  const handleYearChange = (value: string) => {
    setYearFilter(value === "all" ? "all" : Number(value));
    setPage(1);
  };

  const handleStatusChange = (value: "all" | "paid" | "unpaid") => {
    setStatusFilter(value);
    setPage(1);
  };

  const handleTypeChange = (value: string) => {
    setTypeFilter(value);
    setPage(1);
  };

  const handleResetFilters = () => {
    setSearch("");
    setYearFilter(CURRENT_COLOMBO_YEAR);
    setStatusFilter("all");
    setTypeFilter("all");
    setPage(1);
  };

  const handleOpenAddDrawer = () => {
    setEditingRecord(null);
    setDrawerOpen(true);
  };

  const handleOpenEditDrawer = (record: PaymentRecord) => {
    setEditingRecord(record);
    setDrawerOpen(true);
  };

  const handleSavePayment = async (
    savedRecord: PaymentRecord,
    isUpdate: boolean
  ): Promise<boolean> => {
    setErrorMsg(null);
    if (isUpdate) {
      if (editingRecord?.status === "paid" && savedRecord.status === "unpaid") {
        if (user?.role !== "ADMIN") {
          throw new Error("Only a System Administrator can reverse a settled receipt.");
        }
        const confirmed = window.confirm(
          `Reverse paid receipt ${editingRecord.receiptNumber || editingRecord.id}? The original receipt will stay in history marked as REVERSED.`
        );
        if (!confirmed) return false;
        const reason = window.prompt("Enter mandatory reversal reason (at least 5 characters):");
        if (!reason || reason.trim().length < 5) {
          throw new Error("A reversal reason of at least 5 characters is required.");
        }
        await reversePayment(savedRecord.id, reason.trim());
        setRecords((prev) => prev.filter((r) => r.id !== savedRecord.id));
        setToastMessage(`Payment receipt reversed for "${savedRecord.businessName}".`);
      } else {
        const updated = await updatePayment(savedRecord.id, {
          amount: savedRecord.amount,
          status: savedRecord.status,
          paymentDate: savedRecord.paymentDate,
          receiptNumber: user?.role === "ADMIN" ? savedRecord.receiptNumber : undefined,
          notes: savedRecord.notes,
        });
        setRecords((prev) =>
          prev.map((r) => (r.id === updated.id ? (updated as PaymentRecord) : r))
        );
        setToastMessage(
          `Payment record for "${updated.businessName}" (FY ${updated.feeYear}) updated successfully.`
        );
      }
    } else {
      const created = await recordPayment({
        businessId: savedRecord.businessId,
        feeYear: savedRecord.feeYear,
        amount: savedRecord.amount,
        status: savedRecord.status,
        paymentDate: savedRecord.paymentDate,
        receiptNumber: user?.role === "ADMIN" ? savedRecord.receiptNumber : undefined,
        notes: savedRecord.notes,
      });
      if (yearFilter !== "all" && yearFilter !== created.feeYear) {
        setYearFilter(created.feeYear);
      } else {
        setRecords((prev) => [created as PaymentRecord, ...prev]);
      }
      setToastMessage(
        created.receiptNumber
          ? `Payment recorded for "${created.businessName}" (FY ${created.feeYear}, Receipt: ${created.receiptNumber}).`
          : `Annual fee record saved for "${created.businessName}" (FY ${created.feeYear}).`
      );
    }
    setDrawerOpen(false);
    setEditingRecord(null);
    return true;
  };

  // ─────────────────────────────────────────────────────────────────────────
  return (
    <div className="space-y-6">
      {/* ──────────────────────────────────────────────────────────────────── */}
      {/* A. Page Header                                                       */}
      {/* ──────────────────────────────────────────────────────────────────── */}
      <div className="flex flex-wrap items-start justify-between gap-4">
        <div>
          <h2 className="font-serif text-[22px] text-[#5a0000] leading-tight">
            Payment Management
          </h2>
          <p className="text-[13px] text-[#8a5a58] mt-1 max-w-[520px]">
            Record and manage annual garbage collection fee payments for registered businesses.
          </p>
        </div>

        <button
          type="button"
          onClick={handleOpenAddDrawer}
          className="btn-hover-fx inline-flex items-center gap-1.5 rounded bg-[#800000] px-4 py-2 text-[13px] font-semibold text-white shadow-sm hover:bg-[#5a0000]"
          aria-label="Open payment recording drawer"
        >
          <span aria-hidden="true" className="text-[15px] leading-none">
            +
          </span>
          Record Payment
        </button>
      </div>

      {/* ──────────────────────────────────────────────────────────────────── */}
      {/* B. Payment Summary Cards                                             */}
      {/* ──────────────────────────────────────────────────────────────────── */}
      <section aria-label="Payment summary metrics">
        <div className="flex items-center justify-between mb-3">
          <p className="text-[11px] font-bold uppercase tracking-wider text-[#8a5a58]">
            Overview Metrics {yearFilter === "all" ? "(All Years)" : `(FY ${yearFilter})`}
          </p>
          <span className="text-[11px] text-[#8a5a58]">
            Calculated from {records.length} total municipal payment entries
          </span>
        </div>

        <div className="grid grid-cols-1 gap-5 sm:grid-cols-2 lg:grid-cols-4">
          <StatCard
            label="Total Businesses"
            value={stats.totalBusinesses}
            description={
              yearFilter === "all"
                ? "Total fee obligations across all years"
                : `Eligible registered businesses for FY ${yearFilter}`
            }
            icon={<Store className="h-5 w-5" strokeWidth={1.75} />}
            variant="default"
          />
          <StatCard
            label="Paid Businesses"
            value={stats.paidBusinesses}
            description={
              yearFilter === "all"
                ? "Total settled annual payments"
                : `Businesses that completed payments for ${yearFilter}`
            }
            icon={<CheckCircle2 className="h-5 w-5" strokeWidth={1.75} />}
            variant="success"
          />
          <StatCard
            label="Unpaid Businesses"
            value={stats.unpaidBusinesses}
            description={
              yearFilter === "all"
                ? "Total outstanding fee balances"
                : `Businesses with pending fees for ${yearFilter}`
            }
            icon={<Clock className="h-5 w-5" strokeWidth={1.75} />}
            variant="warning"
          />
          <StatCard
            label="Total Fee Collected"
            value={formatLKR(stats.totalCollected)}
            description={
              yearFilter === "all"
                ? "Cumulative garbage fee revenue collected"
                : `Total revenue collected in FY ${yearFilter}`
            }
            icon={<Coins className="h-5 w-5" strokeWidth={1.75} />}
            variant="revenue"
          />
        </div>
      </section>

      {/* ──────────────────────────────────────────────────────────────────── */}
      {/* C. Search and Filter Section                                         */}
      {/* ──────────────────────────────────────────────────────────────────── */}
      <section
        className="bg-white rounded-lg border border-[#f0e6e5] shadow-[0_2px_10px_rgba(90,0,0,0.06)] p-4"
        aria-label="Search and filter payment records"
      >
        <div className="flex flex-col gap-3 lg:flex-row lg:items-end lg:gap-4">
          {/* Search bar */}
          <div className="flex-1 min-w-0">
            <label
              htmlFor="payment-search"
              className="block text-[11px] font-semibold uppercase tracking-wider text-[#8a5a58] mb-1.5"
            >
              Search
            </label>
            <div className="relative">
              <Search
                className="absolute left-3 top-1/2 -translate-y-1/2 h-4 w-4 text-[#8a5a58] pointer-events-none"
                strokeWidth={1.75}
                aria-hidden="true"
              />
              <input
                id="payment-search"
                type="search"
                value={search}
                onChange={(e) => handleSearchChange(e.target.value)}
                placeholder="Search by business name, registration no., or receipt no...."
                className="w-full rounded border border-[#dcc6c4] bg-white pl-9 pr-8 py-2 text-sm text-[#4a4a4a] placeholder:text-[#c0a8a6] shadow-xs focus:outline-none focus:ring-2 focus:ring-[#800000]/30"
                aria-label="Search payment records"
              />
              {search && (
                <button
                  type="button"
                  onClick={() => handleSearchChange("")}
                  className="absolute right-2.5 top-1/2 -translate-y-1/2 text-[#8a5a58] hover:text-[#5a0000] p-0.5"
                  aria-label="Clear search"
                >
                  <X className="h-3.5 w-3.5" strokeWidth={2} />
                </button>
              )}
            </div>
          </div>

          {/* Payment Year Filter */}
          <div className="sm:min-w-[150px]">
            <label
              htmlFor="year-filter"
              className="block text-[11px] font-semibold uppercase tracking-wider text-[#8a5a58] mb-1.5"
            >
              Payment Year
            </label>
            <select
              id="year-filter"
              value={yearFilter}
              onChange={(e) => handleYearChange(e.target.value)}
              className="w-full rounded border border-[#dcc6c4] bg-white px-3 py-2 text-sm text-[#5a0000] shadow-xs focus:outline-none focus:ring-2 focus:ring-[#800000]/30 cursor-pointer font-medium"
              aria-label="Filter by payment year"
            >
              <option value="all">All Years</option>
              {AVAILABLE_PAYMENT_YEARS.map((y) => (
                <option key={y} value={y}>
                  FY {y}
                </option>
              ))}
            </select>
          </div>

          {/* Payment Status Filter */}
          <div className="sm:min-w-[150px]">
            <label
              htmlFor="payment-status-filter"
              className="block text-[11px] font-semibold uppercase tracking-wider text-[#8a5a58] mb-1.5"
            >
              Payment Status
            </label>
            <select
              id="payment-status-filter"
              value={statusFilter}
              onChange={(e) =>
                handleStatusChange(e.target.value as "all" | "paid" | "unpaid")
              }
              className="w-full rounded border border-[#dcc6c4] bg-white px-3 py-2 text-sm text-[#5a0000] shadow-xs focus:outline-none focus:ring-2 focus:ring-[#800000]/30 cursor-pointer font-medium"
              aria-label="Filter by payment status"
            >
              <option value="all">All Statuses</option>
              <option value="paid">Paid</option>
              <option value="unpaid">Unpaid</option>
            </select>
          </div>

          {/* Business Type Filter */}
          <div className="sm:min-w-[190px]">
            <label
              htmlFor="business-type-filter"
              className="block text-[11px] font-semibold uppercase tracking-wider text-[#8a5a58] mb-1.5"
            >
              Business Type
            </label>
            <select
              id="business-type-filter"
              value={typeFilter}
              onChange={(e) => handleTypeChange(e.target.value)}
              className="w-full rounded border border-[#dcc6c4] bg-white px-3 py-2 text-sm text-[#5a0000] shadow-xs focus:outline-none focus:ring-2 focus:ring-[#800000]/30 cursor-pointer font-medium"
              aria-label="Filter by business type"
            >
              <option value="all">All Types</option>
              {BUSINESS_TYPES.map((t) => (
                <option key={t} value={t}>
                  {t}
                </option>
              ))}
            </select>
          </div>

          {/* Reset Filters button */}
          {hasActiveFilters && (
            <div className="flex items-end">
              <button
                type="button"
                onClick={handleResetFilters}
                className="whitespace-nowrap rounded border border-[#dcc6c4] bg-white px-3 py-2 text-xs font-semibold text-[#5a0000] hover:bg-[#f0e0df] transition-colors"
                aria-label="Reset all search filters"
              >
                Reset Filters
              </button>
            </div>
          )}
        </div>
      </section>

      {/* ──────────────────────────────────────────────────────────────────── */}
      {/* D. Payment Records Table                                             */}
      {/* ──────────────────────────────────────────────────────────────────── */}
      <section
        className="bg-white rounded-lg border border-[#f0e6e5] shadow-[0_2px_10px_rgba(90,0,0,0.08)]"
        aria-label="Registered business payment records table"
      >
        {/* Table header bar */}
        <div className="flex items-center justify-between px-6 py-4 border-b border-[#f0e6e5]">
          <div>
            <h3 className="font-serif text-[15px] text-[#5a0000]">
              Annual Payment Records
            </h3>
            <p className="text-[11.5px] text-[#8a5a58] mt-0.5">
              {hasActiveFilters
                ? `Showing ${filteredRecords.length} matching payment record${
                    filteredRecords.length !== 1 ? "s" : ""
                  }`
                : `All registered payment records (${records.length} records total)`}
            </p>
          </div>
        </div>

        {/* Table Content */}
        {paginatedRecords.length === 0 ? (
          <EmptyState
            filtered={hasActiveFilters}
            onReset={handleResetFilters}
          />
        ) : (
          <div className="overflow-x-auto">
            <table
              className="min-w-full divide-y divide-[#f0e6e5] text-left text-sm"
              aria-label="Annual garbage collection fee payment records"
            >
              <thead className="bg-[#fcf8f7] text-[11px] uppercase font-semibold text-[#8a5a58]">
                <tr>
                  <th scope="col" className="px-3.5 py-3">
                    Business Name
                  </th>
                  <th scope="col" className="px-3.5 py-3 whitespace-nowrap">
                    Reg. No.
                  </th>
                  <th scope="col" className="px-3.5 py-3">
                    Business Type
                  </th>
                  <th scope="col" className="px-3 py-3 whitespace-nowrap">
                    Year
                  </th>
                  <th scope="col" className="px-3 py-3 whitespace-nowrap text-right">
                    Fee (LKR)
                  </th>
                  <th scope="col" className="px-3 py-3 whitespace-nowrap">
                    Status
                  </th>
                  <th scope="col" className="px-3 py-3 whitespace-nowrap">
                    Paid On
                  </th>
                  <th
                    scope="col"
                    className="sticky right-0 bg-[#fcf8f7] px-3.5 py-3 whitespace-nowrap text-right shadow-[-4px_0_8px_-4px_rgba(90,0,0,0.08)]"
                  >
                    Actions
                  </th>
                </tr>
              </thead>
              <tbody className="divide-y divide-[#f0e6e5] text-[#4a4a4a]">
                {paginatedRecords.map((record) => (
                  <tr
                    key={record.id}
                    className="group hover:bg-[#fcf8f7] transition-colors"
                  >
                    {/* Business Name */}
                    <td className="px-3.5 py-3 max-w-[175px]">
                      <span className="font-semibold text-[13px] text-[#5a0000] leading-snug whitespace-normal block">
                        {record.businessName}
                      </span>
                    </td>

                    {/* Registration No */}
                    <td className="px-3.5 py-3">
                      <span className="font-mono text-[11px] text-[#8a5a58] whitespace-nowrap">
                        {record.registrationNumber}
                      </span>
                    </td>

                    {/* Business Type */}
                    <td className="px-3.5 py-3 max-w-[180px]">
                      <span className="text-[12px] text-[#5a0000] font-medium leading-snug whitespace-normal block">
                        {record.businessType}
                      </span>
                    </td>

                    {/* Fee Year */}
                    <td className="px-3 py-3 text-[12.5px] whitespace-nowrap font-medium text-[#5a0000]">
                      FY {record.feeYear}
                    </td>

                    {/* Annual Fee Amount (LKR) */}
                    <td className="px-3 py-3 text-right font-medium text-[12.5px] tabular-nums whitespace-nowrap">
                      {formatLKR(record.amount)}
                    </td>

                    {/* Status Badge */}
                    <td className="px-3 py-3 whitespace-nowrap">
                      <PaymentStatusBadge status={record.status} />
                    </td>

                    {/* Payment Date */}
                    <td className="px-3 py-3 text-[12.5px] text-[#8a5a58] whitespace-nowrap">
                      {formatDate(record.paymentDate)}
                    </td>

                    {/* Actions Menu */}
                    <td className="sticky right-0 bg-white group-hover:bg-[#fcf8f7] px-3.5 py-3 text-right whitespace-nowrap shadow-[-4px_0_8px_-4px_rgba(90,0,0,0.08)]">
                      <ActionMenu
                        record={record}
                        onView={setViewingRecord}
                        onUpdatePayment={handleOpenEditDrawer}
                      />
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}

        {/* Pagination bar */}
        <Pagination
          total={filteredRecords.length}
          page={page}
          pageSize={PAGE_SIZE}
          onPage={setPage}
        />

        {/* Data Source Footnote */}
        <div className="px-6 py-3 border-t border-[#f0e6e5] bg-[#fcf8f7] rounded-b-lg">
          <p className="text-[10.5px] text-[#8a5a58]">
            {loading
              ? "Loading live payment records..."
              : errorMsg
              ? `Error: ${errorMsg}`
              : "Showing live payment records from Balangoda Urban Council database. Receipt numbers are generated automatically on the server."}
          </p>
        </div>
      </section>

      {/* ──────────────────────────────────────────────────────────────────── */}
      {/* E. Record / Update Payment Drawer                                    */}
      {/* ──────────────────────────────────────────────────────────────────── */}
      <RecordPaymentDrawer
        open={drawerOpen}
        editRecord={editingRecord}
        defaultYear={yearFilter === "all" ? CURRENT_COLOMBO_YEAR : yearFilter}
        allBusinesses={liveBusinesses}
        existingRecords={records}
        onClose={() => {
          setDrawerOpen(false);
          setEditingRecord(null);
        }}
        onSave={handleSavePayment}
        onSwitchToEdit={(existing) => {
          setEditingRecord(existing);
        }}
      />

      {/* ──────────────────────────────────────────────────────────────────── */}
      {/* F. View Payment Details Modal                                        */}
      {/* ──────────────────────────────────────────────────────────────────── */}
      {viewingRecord && (
        <ViewPaymentDetailsModal
          record={viewingRecord}
          onClose={() => setViewingRecord(null)}
          onRecordPayment={handleOpenEditDrawer}
        />
      )}

      {/* ──────────────────────────────────────────────────────────────────── */}
      {/* G. Success Toast Notification                                        */}
      {/* ──────────────────────────────────────────────────────────────────── */}
      {toastMessage && (
        <ToastNotification
          message={toastMessage}
          onDismiss={() => setToastMessage(null)}
        />
      )}
    </div>
  );
}
