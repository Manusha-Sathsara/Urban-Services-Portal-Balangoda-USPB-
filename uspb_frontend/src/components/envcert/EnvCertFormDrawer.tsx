"use client";

import { useRef, useState } from "react";
import { AlertCircle, Info, Languages, Sparkles, Wand2 } from "lucide-react";
import { EnvCertDialog } from "@/components/envcert/EnvCertBadges";
import envCertService, { createIdempotencyKey } from "@/services/envCertService";
import { extractApiError, isValidPhoneNumber } from "@/lib/garbageFeeUtils";
import {
  BALANGODA_WARDS,
  ENV_CERT_CATEGORIES,
  detectBrokenSinhalaZwj,
  hasSinhalaCharacters,
} from "@/lib/sinhalaUtils";
import { EnvironmentalCert } from "@/types";

interface EnvCertFormDrawerProps {
  mode: "create" | "edit";
  initial?: EnvironmentalCert | null;
  onClose: () => void;
  onSaved: (cert: EnvironmentalCert) => void;
}

function SinhalaHint({
  value,
  onApplyFix,
}: {
  value: string;
  onApplyFix: (fixed: string) => void;
}) {
  const trimmed = value.trim();
  if (!trimmed) return null;

  const zwjCheck = detectBrokenSinhalaZwj(trimmed);
  const onlyLatin = !hasSinhalaCharacters(trimmed);

  return (
    <div className="mt-1.5 space-y-1">
      {zwjCheck.hasIssue && (
        <div className="flex flex-wrap items-center justify-between gap-2 rounded-md border border-amber-200 bg-amber-50 px-2.5 py-1.5 text-[11px] text-amber-900">
          <span>
            Possible broken Sinhala letters detected ({zwjCheck.labels.slice(0, 3).join(", ")}).
          </span>
          <button
            type="button"
            onClick={() => onApplyFix(zwjCheck.fixed)}
            className="inline-flex items-center gap-1 rounded bg-amber-600 px-2 py-0.5 text-[11px] font-semibold text-white hover:bg-amber-700"
          >
            <Wand2 className="h-3 w-3" />
            Fix Sinhala Text
          </button>
        </div>
      )}
      {onlyLatin && (
        <p className="text-[11px] text-amber-700">
          Tip: No Sinhala characters detected. You can still save English/mixed text, or type in Sinhala for the printed certificate.
        </p>
      )}
    </div>
  );
}

export function EnvCertFormDrawer({
  mode,
  initial,
  onClose,
  onSaved,
}: EnvCertFormDrawerProps) {
  const [businessName, setBusinessName] = useState(initial?.business_name || "");
  const [businessNameSi, setBusinessNameSi] = useState(initial?.business_name_si || "");
  const [ownerName, setOwnerName] = useState(initial?.owner_name || "");
  const [ownerNameSi, setOwnerNameSi] = useState(initial?.owner_name_si || "");
  const [ownerNic, setOwnerNic] = useState(initial?.owner_nic || "");
  const [contactPhone, setContactPhone] = useState(initial?.contact_phone || "");
  const [contactEmail, setContactEmail] = useState(initial?.contact_email || "");
  const [wardNo, setWardNo] = useState(initial?.ward_no || "");
  const [address, setAddress] = useState(initial?.address || "");
  const [addressSi, setAddressSi] = useState(initial?.address_si || "");
  const [businessCategory, setBusinessCategory] = useState(
    initial?.business_category || ENV_CERT_CATEGORIES[0].en
  );
  const [businessCategorySi, setBusinessCategorySi] = useState(
    initial?.business_category_si || (mode === "create" ? ENV_CERT_CATEGORIES[0].si : "")
  );
  const [specialConditionsSi, setSpecialConditionsSi] = useState(
    initial?.special_conditions_si || ""
  );
  const [validityYears, setValidityYears] = useState(initial?.validity_years || 1);
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const idempotencyKeyRef = useRef<string | null>(null);

  const handleCategoryChange = (nextCategory: string) => {
    setBusinessCategory(nextCategory);
    const preset = ENV_CERT_CATEGORIES.find((c) => c.en === nextCategory);
    if (preset && (!businessCategorySi.trim() || ENV_CERT_CATEGORIES.some((c) => c.si === businessCategorySi))) {
      setBusinessCategorySi(preset.si);
    }
  };

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError(null);

    const bName = businessName.trim();
    const oName = ownerName.trim();
    const nic = ownerNic.trim().toUpperCase();
    const phone = contactPhone.trim();
    const addr = address.trim();
    const cat = businessCategory.trim();

    if (!bName) {
      setError("Enter the business name.");
      return;
    }
    if (!oName) {
      setError("Enter the owner or applicant name.");
      return;
    }
    if (!/^(\d{9}[VX]|\d{12})$/.test(nic)) {
      setError("Owner NIC must be 9 digits followed by V/X (e.g. 875641234V) or 12 digits (e.g. 198512345678).");
      return;
    }
    if (!isValidPhoneNumber(phone)) {
      setError("Contact phone must contain 9 to 15 digits (e.g. 0771234567).");
      return;
    }
    if (contactEmail.trim() && !/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(contactEmail.trim())) {
      setError("Enter a valid email address or leave email blank.");
      return;
    }
    if (!addr) {
      setError("Enter the business premises address.");
      return;
    }
    if (!cat) {
      setError("Select or enter a business category.");
      return;
    }

    setSubmitting(true);
    try {
      if (mode === "create") {
        if (idempotencyKeyRef.current == null) {
          idempotencyKeyRef.current = createIdempotencyKey("env-create");
        }
        const created = await envCertService.createEnvCert(
          {
            business_name: bName,
            business_name_si: businessNameSi.trim() || undefined,
            owner_name: oName,
            owner_name_si: ownerNameSi.trim() || undefined,
            owner_nic: nic,
            contact_phone: phone,
            contact_email: contactEmail.trim() || undefined,
            ward_no: wardNo.trim() || undefined,
            address: addr,
            address_si: addressSi.trim() || undefined,
            business_category: cat,
            business_category_si: businessCategorySi.trim() || undefined,
            special_conditions_si: specialConditionsSi.trim() || undefined,
            validity_years: validityYears,
          },
          idempotencyKeyRef.current
        );
        onSaved(created);
      } else if (initial) {
        const updated = await envCertService.updateEnvCertDetails(initial.id, {
          business_name: bName,
          business_name_si: businessNameSi.trim(),
          owner_name: oName,
          owner_name_si: ownerNameSi.trim(),
          owner_nic: nic,
          contact_phone: phone,
          contact_email: contactEmail.trim(),
          ward_no: wardNo.trim(),
          address: addr,
          address_si: addressSi.trim(),
          business_category: cat,
          business_category_si: businessCategorySi.trim(),
          special_conditions_si: specialConditionsSi.trim(),
        });
        onSaved(updated);
      }
    } catch (err) {
      setError(extractApiError(err, "Could not save certificate record. Please try again."));
    } finally {
      setSubmitting(false);
    }
  };

  const previewName = businessNameSi.trim() || businessName.trim();
  const previewOwner = ownerNameSi.trim() || ownerName.trim();
  const previewAddr = addressSi.trim() || address.trim();

  const inputCls =
    "mt-1 w-full rounded-lg border border-[#dcc6c4] bg-white px-3 py-2 text-sm text-[#3d2b2a] placeholder:text-[#a8908e] focus:border-[#800000] focus:outline-none focus:ring-2 focus:ring-[#800000]/15";
  const labelCls = "block text-xs font-semibold text-[#5a0000]";

  return (
    <EnvCertDialog
      variant="drawer"
      locked={submitting}
      title={mode === "create" ? "New Certificate Application" : "Edit & Sinhala Print Details"}
      subtitle={
        mode === "create"
          ? "Reference number (ENV-BAL-YYYY-NNNN) is assigned automatically. Status starts as Pending."
          : `Updating ${initial?.registration_no || ""} — status and validity dates stay unchanged.`
      }
      onClose={onClose}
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
            form="env-cert-form"
            disabled={submitting}
            className="rounded-lg bg-[#800000] px-5 py-2 text-sm font-semibold text-white hover:bg-[#5a0000] disabled:opacity-50"
          >
            {submitting
              ? "Saving..."
              : mode === "create"
              ? "Submit Application"
              : "Save Changes"}
          </button>
        </>
      }
    >
      <form id="env-cert-form" onSubmit={(e) => void handleSubmit(e)} className="space-y-6">
        {error && (
          <div
            role="alert"
            className="flex items-start gap-2.5 rounded-lg border border-red-200 bg-red-50 px-3.5 py-2.5 text-sm text-red-800"
          >
            <AlertCircle className="h-4 w-4 mt-0.5 shrink-0" />
            <span>{error}</span>
          </div>
        )}

        {/* Section 1: Sinhala Print Details (Recommended First for Printed Certificate) */}
        <section className="rounded-xl border border-[#e7d4d2] bg-[#fcf8f7] p-4 space-y-4">
          <div className="flex items-start gap-2.5">
            <div className="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg bg-[#800000] text-white">
              <Languages className="h-4 w-4" />
            </div>
            <div className="space-y-1">
              <h3 className="text-sm font-bold text-[#5a0000]">
                Certificate Print Details (Sinhala / සිංහල)
              </h3>
              <p className="text-xs text-[#5a3f3d] leading-relaxed">
                <strong>Recommended:</strong> Please enter these fields in{" "}
                <strong>Sinhala</strong>, because the official Balangoda Urban Council
                certificate is printed in Sinhala. English or mixed text (brand names,
                numbers, abbreviations) is still allowed and never blocked.
              </p>
              <p className="text-xs text-[#6f5250] leading-relaxed" lang="si">
                නිල පරිසර සහතිකය සිංහලෙන් මුද්‍රණය වන බැවින්, මෙම විස්තර සිංහලෙන් ඇතුළත් කිරීම
                නිර්දේශ කෙරේ. අවශ්‍ය නම් ඉංග්‍රීසි/මිශ්‍ර පෙළ ද ඇතුළත් කළ හැක.
              </p>
            </div>
          </div>

          <div className="grid gap-3.5 sm:grid-cols-2">
            <div>
              <label htmlFor="env-bname-si" className={labelCls}>
                Business Name (Sinhala / ව්‍යාපාරයේ නම)
              </label>
              <input
                id="env-bname-si"
                type="text"
                lang="si"
                maxLength={255}
                value={businessNameSi}
                onChange={(e) => setBusinessNameSi(e.target.value)}
                placeholder="උදා: සමනල මුද්‍රණාලය"
                className={inputCls}
              />
              <SinhalaHint value={businessNameSi} onApplyFix={setBusinessNameSi} />
            </div>

            <div>
              <label htmlFor="env-oname-si" className={labelCls}>
                Owner Name (Sinhala / හිමිකරුගේ නම)
              </label>
              <input
                id="env-oname-si"
                type="text"
                lang="si"
                maxLength={255}
                value={ownerNameSi}
                onChange={(e) => setOwnerNameSi(e.target.value)}
                placeholder="උදා: නිමල් පෙරේරා"
                className={inputCls}
              />
              <SinhalaHint value={ownerNameSi} onApplyFix={setOwnerNameSi} />
            </div>
          </div>

          <div>
            <label htmlFor="env-addr-si" className={labelCls}>
              Premises Address (Sinhala / ස්ථානයේ ලිපිනය)
            </label>
            <textarea
              id="env-addr-si"
              rows={2}
              lang="si"
              maxLength={1000}
              value={addressSi}
              onChange={(e) => setAddressSi(e.target.value)}
              placeholder="උදා: අංක 42, ප්‍රධාන වීදිය, බළන්ගොඩ"
              className={inputCls}
            />
            <SinhalaHint value={addressSi} onApplyFix={setAddressSi} />
          </div>

          <div className="grid gap-3.5 sm:grid-cols-2">
            <div>
              <label htmlFor="env-cat-si" className={labelCls}>
                Category in Sinhala (Optional / කර්මාන්ත වර්ගය)
              </label>
              <input
                id="env-cat-si"
                type="text"
                lang="si"
                maxLength={150}
                value={businessCategorySi}
                onChange={(e) => setBusinessCategorySi(e.target.value)}
                placeholder="උදා: මුද්‍රණ කටයුතු"
                className={inputCls}
              />
              <SinhalaHint value={businessCategorySi} onApplyFix={setBusinessCategorySi} />
            </div>

            <div>
              <label htmlFor="env-special-cond" className={labelCls}>
                Extra Certificate Conditions (Optional / විශේෂ කොන්දේසි)
              </label>
              <textarea
                id="env-special-cond"
                rows={2}
                lang="si"
                maxLength={4000}
                value={specialConditionsSi}
                onChange={(e) => setSpecialConditionsSi(e.target.value)}
                placeholder="Printed below standard Gazette clauses if added."
                className={inputCls}
              />
              <SinhalaHint value={specialConditionsSi} onApplyFix={setSpecialConditionsSi} />
            </div>
          </div>

          {(previewName || previewAddr) && (
            <div className="rounded-lg border border-dashed border-[#dcc6c4] bg-white px-3.5 py-2.5">
              <div className="flex items-center gap-1.5 text-[11px] font-semibold text-[#8a5a58]">
                <Sparkles className="h-3.5 w-3.5" />
                <span>Live Print Preview (how it appears on the A4 certificate)</span>
              </div>
              <p className="mt-1.5 text-sm font-bold text-black envcert-print-font">
                {previewName || "—"}
                {previewOwner ? ` (${previewOwner})` : ""}
              </p>
              <p className="text-xs text-black envcert-print-font">
                {previewAddr || "—"}
              </p>
            </div>
          )}
        </section>

        {/* Section 2: General Registry & Contact Details */}
        <section className="space-y-4">
          <div className="flex items-center gap-2 border-b border-[#f0e6e5] pb-2">
            <Info className="h-4 w-4 text-[#800000]" />
            <h3 className="text-sm font-bold text-[#5a0000]">
              Application &amp; Contact Details
            </h3>
          </div>

          <div className="grid gap-3.5 sm:grid-cols-2">
            <div>
              <label htmlFor="env-bname" className={labelCls}>
                Business Name <span className="text-red-600">*</span>
              </label>
              <input
                id="env-bname"
                type="text"
                required
                maxLength={255}
                value={businessName}
                onChange={(e) => setBusinessName(e.target.value)}
                placeholder="e.g. Samanala Printing Press"
                className={inputCls}
              />
            </div>

            <div>
              <label htmlFor="env-oname" className={labelCls}>
                Owner / Applicant Name <span className="text-red-600">*</span>
              </label>
              <input
                id="env-oname"
                type="text"
                required
                maxLength={255}
                value={ownerName}
                onChange={(e) => setOwnerName(e.target.value)}
                placeholder="e.g. Nimal Perera"
                className={inputCls}
              />
            </div>
          </div>

          <div className="grid gap-3.5 sm:grid-cols-3">
            <div>
              <label htmlFor="env-nic" className={labelCls}>
                Owner NIC <span className="text-red-600">*</span>
              </label>
              <input
                id="env-nic"
                type="text"
                required
                maxLength={20}
                value={ownerNic}
                onChange={(e) => setOwnerNic(e.target.value)}
                placeholder="198512345678 / 851234567V"
                className={inputCls}
              />
            </div>

            <div>
              <label htmlFor="env-phone" className={labelCls}>
                Contact Phone <span className="text-red-600">*</span>
              </label>
              <input
                id="env-phone"
                type="tel"
                required
                maxLength={20}
                value={contactPhone}
                onChange={(e) => setContactPhone(e.target.value)}
                placeholder="0771234567"
                className={inputCls}
              />
            </div>

            <div>
              <label htmlFor="env-email" className={labelCls}>
                Email (Optional)
              </label>
              <input
                id="env-email"
                type="email"
                maxLength={255}
                value={contactEmail}
                onChange={(e) => setContactEmail(e.target.value)}
                placeholder="owner@example.lk"
                className={inputCls}
              />
            </div>
          </div>

          <div className="grid gap-3.5 sm:grid-cols-2">
            <div>
              <label htmlFor="env-cat" className={labelCls}>
                Business Category <span className="text-red-600">*</span>
              </label>
              <input
                id="env-cat"
                list="env-cert-categories-list"
                required
                maxLength={100}
                value={businessCategory}
                onChange={(e) => handleCategoryChange(e.target.value)}
                className={inputCls}
              />
              <datalist id="env-cert-categories-list">
                {ENV_CERT_CATEGORIES.map((c) => (
                  <option key={c.en} value={c.en} />
                ))}
              </datalist>
            </div>

            <div>
              <label htmlFor="env-ward" className={labelCls}>
                Council Ward (Optional)
              </label>
              <select
                id="env-ward"
                value={wardNo}
                onChange={(e) => setWardNo(e.target.value)}
                className={inputCls}
              >
                <option value="">Select Ward</option>
                {wardNo && !BALANGODA_WARDS.includes(wardNo) && (
                  <option value={wardNo}>{wardNo}</option>
                )}
                {BALANGODA_WARDS.map((w) => (
                  <option key={w} value={w}>
                    {w}
                  </option>
                ))}
              </select>
            </div>
          </div>

          <div>
            <label htmlFor="env-addr" className={labelCls}>
              Premises Address <span className="text-red-600">*</span>
            </label>
            <textarea
              id="env-addr"
              rows={2}
              required
              maxLength={1000}
              value={address}
              onChange={(e) => setAddress(e.target.value)}
              placeholder="No. 42, Main Street, Balangoda"
              className={inputCls}
            />
          </div>

          {mode === "create" && (
            <div className="max-w-xs">
              <label htmlFor="env-validity" className={labelCls}>
                Requested Validity Period
              </label>
              <select
                id="env-validity"
                value={validityYears}
                onChange={(e) => setValidityYears(Number(e.target.value))}
                className={inputCls}
              >
                <option value={1}>1 Year (Annual)</option>
                <option value={2}>2 Years</option>
                <option value={3}>3 Years (Gazette Category)</option>
              </select>
            </div>
          )}
        </section>
      </form>
    </EnvCertDialog>
  );
}
