"use client";

import { useEffect, useRef, useState } from "react";
import Link from "next/link";
import {
  AlertCircle,
  AlertTriangle,
  Calendar,
  CheckCircle2,
  ClipboardCheck,
  Edit3,
  History,
  Printer,
  RefreshCw,
  RotateCcw,
  XCircle,
} from "lucide-react";
import { EnvCertDialog, EnvCertStatusBadge } from "@/components/envcert/EnvCertBadges";
import envCertService, { createIdempotencyKey } from "@/services/envCertService";
import { extractApiError, formatColomboDate } from "@/lib/garbageFeeUtils";
import { isMissingSinhalaPrintFields } from "@/lib/sinhalaUtils";
import { EnvCertRenewal, EnvCertStatus, EnvironmentalCert } from "@/types";

export function EnvCertDetailDrawer({
  cert,
  isAdmin,
  onClose,
  onEdit,
  onStartAction,
  onRenew,
}: {
  cert: EnvironmentalCert;
  isAdmin: boolean;
  onClose: () => void;
  onEdit: (c: EnvironmentalCert) => void;
  onStartAction: (c: EnvironmentalCert, target: EnvCertStatus) => void;
  onRenew: (c: EnvironmentalCert) => void;
}) {
  const [renewals, setRenewals] = useState<EnvCertRenewal[]>([]);
  const [loadingRenewals, setLoadingRenewals] = useState(true);
  const missingSinhala = isMissingSinhalaPrintFields(cert);

  useEffect(() => {
    let active = true;
    envCertService
      .listEnvCertRenewals(cert.id, 1, 20)
      .then((res) => {
        if (active) setRenewals(res.records || []);
      })
      .catch(() => {
        if (active) setRenewals([]);
      })
      .finally(() => {
        if (active) setLoadingRenewals(false);
      });
    return () => {
      active = false;
    };
  }, [cert.id]);

  const isEffectivelyExpired = cert.status === "EXPIRED" || Boolean(cert.is_expired);
  const canRenew =
    isEffectivelyExpired || (cert.status === "APPROVED" && cert.is_renewal_due);
  const canPrint = cert.status === "APPROVED" && !isEffectivelyExpired;

  return (
    <EnvCertDialog
      variant="drawer"
      title={cert.business_name}
      subtitle={`${cert.registration_no} • ${cert.business_category}`}
      onClose={onClose}
      footer={
        <>
          <button
            type="button"
            onClick={() => onEdit(cert)}
            className="inline-flex items-center gap-1.5 rounded-lg border border-[#dcc6c4] bg-white px-3.5 py-2 text-xs font-semibold text-[#5a0000] hover:bg-[#f0e0df]"
          >
            <Edit3 className="h-3.5 w-3.5" />
            Edit / Sinhala
          </button>

          {cert.status === "PENDING" && (
            <>
              <button
                type="button"
                onClick={() => onStartAction(cert, "UNDER_INSPECTION")}
                className="inline-flex items-center gap-1.5 rounded-lg bg-blue-700 px-3.5 py-2 text-xs font-semibold text-white hover:bg-blue-800"
              >
                <ClipboardCheck className="h-3.5 w-3.5" />
                Start Inspection
              </button>
              <button
                type="button"
                onClick={() => onStartAction(cert, "REJECTED")}
                className="inline-flex items-center gap-1.5 rounded-lg border border-red-300 bg-white px-3.5 py-2 text-xs font-semibold text-red-700 hover:bg-red-50"
              >
                <XCircle className="h-3.5 w-3.5" />
                Reject
              </button>
            </>
          )}

          {cert.status === "UNDER_INSPECTION" && (
            <>
              <button
                type="button"
                onClick={() => onStartAction(cert, "APPROVED")}
                className="inline-flex items-center gap-1.5 rounded-lg bg-emerald-700 px-3.5 py-2 text-xs font-semibold text-white hover:bg-emerald-800"
              >
                <CheckCircle2 className="h-3.5 w-3.5" />
                Approve Certificate
              </button>
              <button
                type="button"
                onClick={() => onStartAction(cert, "REJECTED")}
                className="inline-flex items-center gap-1.5 rounded-lg border border-red-300 bg-white px-3.5 py-2 text-xs font-semibold text-red-700 hover:bg-red-50"
              >
                <XCircle className="h-3.5 w-3.5" />
                Reject
              </button>
            </>
          )}

          {canRenew && (
            <button
              type="button"
              onClick={() => onRenew(cert)}
              className="inline-flex items-center gap-1.5 rounded-lg bg-amber-600 px-3.5 py-2 text-xs font-semibold text-white hover:bg-amber-700"
            >
              <RefreshCw className="h-3.5 w-3.5" />
              Renew Certificate
            </button>
          )}

          {cert.status === "REJECTED" && isAdmin && (
            <button
              type="button"
              onClick={() => onStartAction(cert, "PENDING")}
              className="inline-flex items-center gap-1.5 rounded-lg border border-[#dcc6c4] bg-white px-3.5 py-2 text-xs font-semibold text-[#5a0000] hover:bg-[#f0e0df]"
            >
              <RotateCcw className="h-3.5 w-3.5" />
              Reopen (Admin)
            </button>
          )}

          {canPrint && (
            <Link
              href={`/environmental/print?id=${cert.id}`}
              className="inline-flex items-center gap-1.5 rounded-lg bg-[#800000] px-4 py-2 text-xs font-semibold text-white hover:bg-[#5a0000]"
            >
              <Printer className="h-3.5 w-3.5" />
              Print / Save PDF
            </Link>
          )}
        </>
      }
    >
      <div className="space-y-5">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <EnvCertStatusBadge
            status={cert.status}
            isRenewalDue={cert.is_renewal_due}
            isExpired={isEffectivelyExpired}
          />
          <span className="text-xs text-[#8a5a58]">
            Validity: {cert.validity_years} {cert.validity_years === 1 ? "year" : "years"} • Renewals: {cert.renewal_count}
          </span>
        </div>

        {missingSinhala && (
          <div className="flex items-start gap-2.5 rounded-lg border border-amber-200 bg-amber-50 px-3.5 py-2.5 text-xs text-amber-900">
            <AlertTriangle className="h-4 w-4 shrink-0 mt-0.5 text-amber-600" />
            <div>
              <p className="font-semibold">Sinhala print fields are incomplete</p>
              <p className="mt-0.5">
                The printed certificate uses Sinhala. Add Sinhala business name, owner name, and address via <strong>Edit / Sinhala</strong> before printing (English fallback will be used otherwise).
              </p>
            </div>
          </div>
        )}

        <div className="rounded-xl border border-[#e7d4d2] bg-[#fcf8f7] p-4 space-y-2">
          <h3 className="text-xs font-bold text-[#8a5a58]">Sinhala Print Fields (A4 Gazette)</h3>
          <dl className="grid gap-2 text-sm">
            <div>
              <dt className="text-[11px] text-[#8a5a58]">Business Name (සිංහල)</dt>
              <dd className="font-semibold text-black envcert-print-font">
                {cert.business_name_si || <span className="text-[#a8908e] italic font-sans">Not provided — will print English</span>}
              </dd>
            </div>
            <div>
              <dt className="text-[11px] text-[#8a5a58]">Owner Name (සිංහල)</dt>
              <dd className="text-black envcert-print-font">
                {cert.owner_name_si || <span className="text-[#a8908e] italic font-sans">Not provided — will print English</span>}
              </dd>
            </div>
            <div>
              <dt className="text-[11px] text-[#8a5a58]">Address (සිංහල)</dt>
              <dd className="text-black envcert-print-font">
                {cert.address_si || <span className="text-[#a8908e] italic font-sans">Not provided — will print English</span>}
              </dd>
            </div>
            {cert.special_conditions_si && (
              <div>
                <dt className="text-[11px] text-[#8a5a58]">Extra Conditions (විශේෂ කොන්දේසි)</dt>
                <dd className="whitespace-pre-line text-xs text-black envcert-print-font">
                  {cert.special_conditions_si}
                </dd>
              </div>
            )}
          </dl>
        </div>

        <dl className="grid gap-3 sm:grid-cols-2 text-sm">
          <div>
            <dt className="text-xs text-[#8a5a58]">Owner / Applicant</dt>
            <dd className="font-semibold text-[#3d2b2a]">{cert.owner_name}</dd>
          </div>
          <div>
            <dt className="text-xs text-[#8a5a58]">Owner NIC</dt>
            <dd className="font-mono text-[#3d2b2a]">{cert.owner_nic}</dd>
          </div>
          <div>
            <dt className="text-xs text-[#8a5a58]">Contact Phone</dt>
            <dd className="text-[#3d2b2a]">{cert.contact_phone}</dd>
          </div>
          <div>
            <dt className="text-xs text-[#8a5a58]">Contact Email</dt>
            <dd className="text-[#3d2b2a]">{cert.contact_email || "—"}</dd>
          </div>
          <div>
            <dt className="text-xs text-[#8a5a58]">Ward</dt>
            <dd className="text-[#3d2b2a]">{cert.ward_no || "—"}</dd>
          </div>
          <div>
            <dt className="text-xs text-[#8a5a58]">Registered Address</dt>
            <dd className="text-[#3d2b2a]">{cert.address}</dd>
          </div>
          <div>
            <dt className="text-xs text-[#8a5a58] flex items-center gap-1">
              <Calendar className="h-3.5 w-3.5" /> Issued Date
            </dt>
            <dd className="font-semibold text-[#3d2b2a]">{formatColomboDate(cert.issued_date)}</dd>
          </div>
          <div>
            <dt className="text-xs text-[#8a5a58] flex items-center gap-1">
              <Calendar className="h-3.5 w-3.5" /> Expiry Date
            </dt>
            <dd className="font-semibold text-[#3d2b2a]">{formatColomboDate(cert.expiry_date)}</dd>
          </div>
        </dl>

        {(cert.inspection_notes || cert.rejection_reason || cert.inspection_date) && (
          <div className="rounded-xl border border-[#f0e6e5] bg-white p-4 space-y-2 text-sm">
            <h3 className="text-xs font-bold text-[#5a0000]">Inspection &amp; Review Notes</h3>
            {cert.inspection_date && (
              <p className="text-xs text-[#8a5a58]">
                Last inspection date: {formatColomboDate(cert.inspection_date)}
              </p>
            )}
            {cert.inspection_notes && <p className="text-[#3d2b2a] whitespace-pre-line">{cert.inspection_notes}</p>}
            {cert.rejection_reason && (
              <p className="rounded-lg border border-red-200 bg-red-50 px-3 py-2 text-xs text-red-800">
                <strong>Rejection reason:</strong> {cert.rejection_reason}
              </p>
            )}
          </div>
        )}

        <div className="rounded-xl border border-[#f0e6e5] bg-white p-4 space-y-3">
          <div className="flex items-center gap-2">
            <History className="h-4 w-4 text-[#800000]" />
            <h3 className="text-xs font-bold text-[#5a0000]">Renewal History (Append-Only Audit Log)</h3>
          </div>
          {loadingRenewals ? (
            <p className="text-xs text-[#8a5a58]">Loading renewal history...</p>
          ) : renewals.length === 0 ? (
            <p className="text-xs text-[#8a5a58]">No renewals recorded yet.</p>
          ) : (
            <ul className="divide-y divide-[#f0e6e5] text-xs">
              {renewals.map((r) => (
                <li key={r.id} className="py-2.5 space-y-0.5">
                  <div className="flex items-center justify-between gap-2">
                    <span className="font-semibold text-[#5a0000]">
                      {formatColomboDate(r.new_issued_date)} → {formatColomboDate(r.new_expiry_date)} ({r.validity_years}y)
                    </span>
                    <span className="font-mono text-[11px] text-[#8a5a58]">{r.certificate_no}</span>
                  </div>
                  {r.previous_expiry_date && (
                    <p className="text-[#8a5a58]">
                      Previous expiry: {formatColomboDate(r.previous_expiry_date)}
                    </p>
                  )}
                  {r.notes && <p className="text-[#4a4a4a]">{r.notes}</p>}
                </li>
              ))}
            </ul>
          )}
        </div>
      </div>
    </EnvCertDialog>
  );
}

export function StatusActionModal({
  cert,
  targetStatus,
  onClose,
  onDone,
}: {
  cert: EnvironmentalCert;
  targetStatus: EnvCertStatus;
  onClose: () => void;
  onDone: (updated: EnvironmentalCert) => void;
}) {
  const [notes, setNotes] = useState("");
  const [validityYears, setValidityYears] = useState(cert.validity_years || 1);
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const meta = {
    UNDER_INSPECTION: {
      title: "Start Site Inspection",
      desc: `Move ${cert.business_name} (${cert.registration_no}) to Under Inspection.`,
      cta: "Move to Inspection",
      ctaClass: "bg-blue-700 hover:bg-blue-800",
      requireNotes: false,
      label: "Inspection Schedule / Notes (Optional)",
    },
    APPROVED: {
      title: "Approve Environmental Certificate",
      desc: `Issue an active certificate for ${cert.business_name} starting today (Sri Lanka time).`,
      cta: "Approve & Issue",
      ctaClass: "bg-emerald-700 hover:bg-emerald-800",
      requireNotes: false,
      label: "Final Inspection Notes (Optional)",
    },
    REJECTED: {
      title: "Reject Application",
      desc: `Record the reason for rejecting ${cert.business_name}.`,
      cta: "Confirm Rejection",
      ctaClass: "bg-red-700 hover:bg-red-800",
      requireNotes: true,
      label: "Rejection Reason (Required)",
    },
    PENDING: {
      title: "Reopen Rejected Application (Admin)",
      desc: `Return ${cert.business_name} to Pending for fresh review.`,
      cta: "Reopen to Pending",
      ctaClass: "bg-[#800000] hover:bg-[#5a0000]",
      requireNotes: true,
      label: "Reason for Reopening (Required)",
    },
    EXPIRED: {
      title: "Update Status",
      desc: "",
      cta: "Confirm",
      ctaClass: "bg-[#800000]",
      requireNotes: false,
      label: "Notes",
    },
  }[targetStatus];

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError(null);
    if (meta.requireNotes && !notes.trim()) {
      setError("Please enter a reason before continuing.");
      return;
    }
    setSubmitting(true);
    try {
      const updated = await envCertService.updateEnvCertStatus(cert.id, {
        status: targetStatus,
        inspection_notes: targetStatus !== "REJECTED" ? notes.trim() || undefined : undefined,
        rejection_reason: targetStatus === "REJECTED" ? notes.trim() : undefined,
        validity_years: targetStatus === "APPROVED" ? validityYears : undefined,
      });
      onDone(updated);
    } catch (err) {
      setError(extractApiError(err, "Failed to update certificate status."));
    } finally {
      setSubmitting(false);
    }
  };

  const missingSinhala = targetStatus === "APPROVED" && isMissingSinhalaPrintFields(cert);

  return (
    <EnvCertDialog
      title={meta.title}
      subtitle={meta.desc}
      onClose={onClose}
      locked={submitting}
      footer={
        <>
          <button
            type="button"
            onClick={onClose}
            disabled={submitting}
            className="rounded-lg border border-[#dcc6c4] bg-white px-4 py-2 text-sm font-semibold text-[#5a0000] hover:bg-[#f0e0df] disabled:opacity-50"
          >
            Cancel
          </button>
          <button
            type="submit"
            form="status-action-form"
            disabled={submitting}
            className={`rounded-lg px-5 py-2 text-sm font-semibold text-white disabled:opacity-50 ${meta.ctaClass}`}
          >
            {submitting ? "Updating..." : meta.cta}
          </button>
        </>
      }
    >
      <form id="status-action-form" onSubmit={(e) => void handleSubmit(e)} className="space-y-4">
        {error && (
          <div
            role="alert"
            className="flex items-start gap-2 rounded-lg border border-red-200 bg-red-50 px-3 py-2 text-sm text-red-800"
          >
            <AlertCircle className="h-4 w-4 mt-0.5 shrink-0" />
            <span>{error}</span>
          </div>
        )}

        {missingSinhala && (
          <div className="flex items-start gap-2 rounded-lg border border-amber-200 bg-amber-50 px-3 py-2 text-xs text-amber-900">
            <AlertTriangle className="h-4 w-4 mt-0.5 shrink-0 text-amber-600" />
            <span>
              Tip: Sinhala print fields are blank for this business. You can still approve now and fill them via <strong>Edit / Sinhala</strong> before printing the official certificate.
            </span>
          </div>
        )}

        {targetStatus === "APPROVED" && (
          <div>
            <label htmlFor="approve-validity" className="block text-xs font-semibold text-[#5a0000]">
              Certificate Validity Period
            </label>
            <select
              id="approve-validity"
              value={validityYears}
              onChange={(e) => setValidityYears(Number(e.target.value))}
              className="mt-1 w-full rounded-lg border border-[#dcc6c4] bg-white px-3 py-2 text-sm focus:border-[#800000] focus:outline-none"
            >
              <option value={1}>1 Year (Annual)</option>
              <option value={2}>2 Years</option>
              <option value={3}>3 Years (Gazette Category)</option>
            </select>
          </div>
        )}

        <div>
          <label htmlFor="status-notes" className="block text-xs font-semibold text-[#5a0000]">
            {meta.label}
          </label>
          <textarea
            id="status-notes"
            rows={3}
            required={meta.requireNotes}
            maxLength={2000}
            value={notes}
            onChange={(e) => setNotes(e.target.value)}
            placeholder={
              meta.requireNotes
                ? "Explain clearly for the audit log..."
                : "Site observations, noise/waste compliance notes..."
            }
            className="mt-1 w-full rounded-lg border border-[#dcc6c4] bg-white px-3 py-2 text-sm focus:border-[#800000] focus:outline-none"
          />
        </div>
      </form>
    </EnvCertDialog>
  );
}

export function RenewCertModal({
  cert,
  onClose,
  onDone,
}: {
  cert: EnvironmentalCert;
  onClose: () => void;
  onDone: (updated: EnvironmentalCert) => void;
}) {
  const [validityYears, setValidityYears] = useState(cert.validity_years || 1);
  const [notes, setNotes] = useState("");
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const idempotencyKeyRef = useRef<string | null>(null);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError(null);
    setSubmitting(true);
    try {
      if (idempotencyKeyRef.current == null) {
        idempotencyKeyRef.current = createIdempotencyKey("env-renew");
      }
      const updated = await envCertService.renewEnvCert(
        cert.id,
        {
          validity_years: validityYears,
          notes: notes.trim() || undefined,
        },
        idempotencyKeyRef.current
      );
      onDone(updated);
    } catch (err) {
      setError(extractApiError(err, "Renewal failed. Check eligibility and try again."));
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <EnvCertDialog
      title="Renew Environmental Certificate"
      subtitle={`${cert.business_name} (${cert.registration_no})`}
      onClose={onClose}
      locked={submitting}
      footer={
        <>
          <button
            type="button"
            onClick={onClose}
            disabled={submitting}
            className="rounded-lg border border-[#dcc6c4] bg-white px-4 py-2 text-sm font-semibold text-[#5a0000] hover:bg-[#f0e0df] disabled:opacity-50"
          >
            Cancel
          </button>
          <button
            type="submit"
            form="renew-cert-form"
            disabled={submitting}
            className="rounded-lg bg-amber-600 px-5 py-2 text-sm font-semibold text-white hover:bg-amber-700 disabled:opacity-50"
          >
            {submitting ? "Renewing..." : "Confirm Renewal"}
          </button>
        </>
      }
    >
      <form id="renew-cert-form" onSubmit={(e) => void handleSubmit(e)} className="space-y-4">
        {error && (
          <div
            role="alert"
            className="flex items-start gap-2 rounded-lg border border-red-200 bg-red-50 px-3 py-2 text-sm text-red-800"
          >
            <AlertCircle className="h-4 w-4 mt-0.5 shrink-0" />
            <span>{error}</span>
          </div>
        )}

        <div className="rounded-lg border border-[#f0e6e5] bg-[#fcf8f7] p-3 text-xs text-[#5a3f3d]">
          Previous expiry: <strong>{formatColomboDate(cert.expiry_date)}</strong>. The previous validity period will be preserved in the immutable renewal audit log.
          {cert.status === "APPROVED" && " Remaining unexpired days are carried forward automatically."}
        </div>

        <div>
          <label htmlFor="renew-years" className="block text-xs font-semibold text-[#5a0000]">
            Renewal Period
          </label>
          <select
            id="renew-years"
            value={validityYears}
            onChange={(e) => setValidityYears(Number(e.target.value))}
            className="mt-1 w-full rounded-lg border border-[#dcc6c4] bg-white px-3 py-2 text-sm focus:border-[#800000] focus:outline-none"
          >
            <option value={1}>1 Year (Annual Renewal)</option>
            <option value={2}>2 Years</option>
            <option value={3}>3 Years</option>
          </select>
        </div>

        <div>
          <label htmlFor="renew-notes" className="block text-xs font-semibold text-[#5a0000]">
            Renewal Inspection Notes (Optional)
          </label>
          <textarea
            id="renew-notes"
            rows={3}
            maxLength={2000}
            value={notes}
            onChange={(e) => setNotes(e.target.value)}
            placeholder="Fee receipt reference or follow-up site check notes..."
            className="mt-1 w-full rounded-lg border border-[#dcc6c4] bg-white px-3 py-2 text-sm focus:border-[#800000] focus:outline-none"
          />
        </div>
      </form>
    </EnvCertDialog>
  );
}
