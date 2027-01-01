"use client";

import { useRef, useState } from "react";
import { AlertCircle, ChevronDown, Languages, Sparkles, Wand2 } from "lucide-react";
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
  isAdmin?: boolean;
  onClose: () => void;
  onSaved: (cert: EnvironmentalCert) => void;
}

function SinhalaHint({
  value,
  onApplyFix,
  showEnglishTip = false,
}: {
  value: string;
  onApplyFix: (fixed: string) => void;
  showEnglishTip?: boolean;
}) {
  const trimmed = value.trim();
  if (!trimmed) return null;

  const zwjCheck = detectBrokenSinhalaZwj(trimmed);
  const onlyLatin = showEnglishTip && !hasSinhalaCharacters(trimmed);

  return (
    <div className="mt-1 space-y-1">
      {zwjCheck.hasIssue && (
        <div className="flex flex-wrap items-center justify-between gap-2 rounded-md border border-amber-200 bg-amber-50 px-2.5 py-1.5 text-[11px] text-amber-900">
          <span>
            Possible broken Sinhala letters ({zwjCheck.labels.slice(0, 3).join(", ")}).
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
          Tip: Typed in English (allowed). Use Sinhala if you want Sinhala text printed on the certificate.
        </p>
      )}
    </div>
  );
}

/**
 * Single unified form for Environmental Certificates.
 * Officers enter Business Name, Owner Name, and Address ONCE (recommended in Sinhala;
 * English/mixed text is always allowed). An optional collapsed disclosure preserves or
 * edits separate English reference names on legacy bilingual records.
 */
export function EnvCertFormDrawer({
  mode,
  initial,
  isAdmin = false,
  onClose,
  onSaved,
}: EnvCertFormDrawerProps) {
  const isLockedLegalRecord =
    mode === "edit" &&
    !isAdmin &&
    (initial?.status === "APPROVED" || initial?.status === "EXPIRED");

  const hasDistinctEnglish = Boolean(
    initial &&
      ((initial.business_name_si && initial.business_name_si !== initial.business_name) ||
        (initial.owner_name_si && initial.owner_name_si !== initial.owner_name) ||
        (initial.address_si && initial.address_si !== initial.address))
  );

  // Primary single fields: prefer existing Sinhala print text so officers never fill two forms.
  const [businessName, setBusinessName] = useState(
    initial?.business_name_si?.trim() || initial?.business_name || ""
  );
  const [ownerName, setOwnerName] = useState(
    initial?.owner_name_si?.trim() || initial?.owner_name || ""
  );
  const [address, setAddress] = useState(
    initial?.address_si?.trim() || initial?.address || ""
  );

  // Optional separate English reference fields (only needed for legacy bilingual records).
  const [businessNameEn, setBusinessNameEn] = useState(
    hasDistinctEnglish ? initial?.business_name || "" : ""
  );
  const [ownerNameEn, setOwnerNameEn] = useState(
    hasDistinctEnglish ? initial?.owner_name || "" : ""
  );
  const [addressEn, setAddressEn] = useState(
    hasDistinctEnglish ? initial?.address || "" : ""
  );

  const [ownerNic, setOwnerNic] = useState(initial?.owner_nic || "");
  const [contactPhone, setContactPhone] = useState(initial?.contact_phone || "");
  const [contactEmail, setContactEmail] = useState(initial?.contact_email || "");
  const [wardNo, setWardNo] = useState(initial?.ward_no || "");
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
    if (preset) {
      setBusinessCategorySi(preset.si);
    } else if (hasSinhalaCharacters(nextCategory)) {
      setBusinessCategorySi(nextCategory);
    }
  };

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError(null);

    const bMain = businessName.trim();
    const oMain = ownerName.trim();
    const aMain = address.trim();
    const nic = ownerNic.trim().toUpperCase();
    const phone = contactPhone.trim();
    const cat = businessCategory.trim();

    if (!bMain) {
      setError("Enter the business name.");
      return;
    }
    if (!oMain) {
      setError("Enter the owner or applicant name.");
      return;
    }
    if (!isLockedLegalRecord && !/^(\d{9}[VX]|\d{12})$/.test(nic)) {
      setError("Owner NIC must be 9 digits followed by V/X (e.g. 875641234V) or 12 digits.");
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
    if (!aMain) {
      setError("Enter the business premises address.");
      return;
    }
    if (!isLockedLegalRecord && !cat) {
      setError("Select or enter a business category.");
      return;
    }

    // Keep base DB fields populated cleanly from the single form (preserving optional English aliases).
    const finalBusinessBase = businessNameEn.trim() || bMain;
    const finalOwnerBase = ownerNameEn.trim() || oMain;
    const finalAddressBase = addressEn.trim() || aMain;

    const bSiPayload = hasSinhalaCharacters(bMain) || hasDistinctEnglish ? bMain : undefined;
    const oSiPayload = hasSinhalaCharacters(oMain) || hasDistinctEnglish ? oMain : undefined;
    const aSiPayload = hasSinhalaCharacters(aMain) || hasDistinctEnglish ? aMain : undefined;

    setSubmitting(true);
    try {
      if (mode === "create") {
        if (idempotencyKeyRef.current == null) {
          idempotencyKeyRef.current = createIdempotencyKey("env-create");
        }
        const created = await envCertService.createEnvCert(
          {
            business_name: finalBusinessBase,
            business_name_si: bSiPayload,
            owner_name: finalOwnerBase,
            owner_name_si: oSiPayload,
            owner_nic: nic,
            contact_phone: phone,
            contact_email: contactEmail.trim() || undefined,
            ward_no: wardNo.trim() || undefined,
            address: finalAddressBase,
            address_si: aSiPayload,
            business_category: cat,
            business_category_si: businessCategorySi.trim() || undefined,
            special_conditions_si: specialConditionsSi.trim() || undefined,
            validity_years: validityYears,
          },
          idempotencyKeyRef.current
        );
        onSaved(created);
      } else if (initial) {
        if (isLockedLegalRecord) {
          // ENV_OFFICER updating issued/expired record: send only print typo fixes + contact info.
          const updated = await envCertService.updateEnvCertDetails(initial.id, {
            business_name_si: bMain,
            owner_name_si: oMain,
            address_si: aMain,
            business_category_si: businessCategorySi.trim(),
            contact_phone: phone,
            contact_email: contactEmail.trim(),
          });
          onSaved(updated);
        } else {
          const updated = await envCertService.updateEnvCertDetails(initial.id, {
            business_name: finalBusinessBase,
            business_name_si: bMain,
            owner_name: finalOwnerBase,
            owner_name_si: oMain,
            owner_nic: nic,
            contact_phone: phone,
            contact_email: contactEmail.trim(),
            ward_no: wardNo.trim(),
            address: finalAddressBase,
            address_si: aMain,
            business_category: cat,
            business_category_si: businessCategorySi.trim(),
            special_conditions_si: specialConditionsSi.trim(),
          });
          onSaved(updated);
        }
      }
    } catch (err) {
      setError(extractApiError(err, "Could not save certificate record. Please try again."));
    } finally {
      setSubmitting(false);
    }
  };

  const inputCls =
    "mt-1 w-full rounded-lg border border-[#dcc6c4] bg-white px-3 py-2 text-sm text-[#3d2b2a] placeholder:text-[#a8908e] focus:border-[#800000] focus:outline-none focus:ring-2 focus:ring-[#800000]/15 disabled:bg-[#faf4f3] disabled:text-[#8a5a58]";
  const labelCls = "block text-xs font-semibold text-[#5a0000]";

  return (
    <EnvCertDialog
      variant="drawer"
      locked={submitting}
      title={mode === "create" ? "New Certificate Application" : "Edit Certificate Details"}
      subtitle={
        mode === "create"
          ? "Fill once — automatically inserted into the printable A4 Sinhala certificate."
          : `Updating ${initial?.registration_no || ""}`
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
      <form id="env-cert-form" onSubmit={(e) => void handleSubmit(e)} className="space-y-4">
        {error && (
          <div
            role="alert"
            className="flex items-start gap-2.5 rounded-lg border border-red-200 bg-red-50 px-3.5 py-2.5 text-sm text-red-800"
          >
            <AlertCircle className="h-4 w-4 mt-0.5 shrink-0" />
            <span>{error}</span>
          </div>
        )}

        {/* Concise Non-Blocking Sinhala Guidance Banner */}
        <div className="flex items-start gap-2.5 rounded-xl border border-[#e7d4d2] bg-[#fcf8f7] px-3.5 py-3">
          <div className="flex h-7 w-7 shrink-0 items-center justify-center rounded-lg bg-[#800000] text-white mt-0.5">
            <Languages className="h-4 w-4" />
          </div>
          <div className="space-y-0.5 text-xs">
            <p className="text-[#4a3230]">
              <strong>Type in Sinhala where possible</strong> — the official certificate is printed in Sinhala. English or mixed text (brand names, numbers) is allowed.
            </p>
            <p className="text-[#6f5250]" lang="si">
              නිල සහතිකය සිංහලෙන් මුද්‍රණය වන බැවින් සිංහලෙන් ඇතුළත් කිරීම නිර්දේශ කෙරේ. ඉංග්‍රීසි/මිශ්‍ර පෙළ ද අවහිර නොකෙරේ.
            </p>
          </div>
        </div>

        {isLockedLegalRecord && (
          <div className="rounded-lg border border-amber-200 bg-amber-50 px-3.5 py-2.5 text-xs text-amber-900">
            This certificate is already issued. You can update the printed Sinhala wording and contact details; changing NIC, category, ward, or special conditions requires a System Administrator.
          </div>
        )}

        {/* Single Unified Form Fields */}
        <div className="grid gap-3.5 sm:grid-cols-2">
          <div>
            <label htmlFor="env-bname" className={labelCls}>
              Business Name (ව්‍යාපාරයේ නම) <span className="text-red-600">*</span>
            </label>
            <input
              id="env-bname"
              type="text"
              required
              lang="si"
              maxLength={255}
              value={businessName}
              onChange={(e) => setBusinessName(e.target.value)}
              placeholder="උදා: සමනල මුද්‍රණාලය"
              className={inputCls}
            />
            <SinhalaHint value={businessName} onApplyFix={setBusinessName} showEnglishTip />
          </div>

          <div>
            <label htmlFor="env-oname" className={labelCls}>
              Owner / Applicant Name (හිමිකරුගේ නම) <span className="text-red-600">*</span>
            </label>
            <input
              id="env-oname"
              type="text"
              required
              lang="si"
              maxLength={255}
              value={ownerName}
              onChange={(e) => setOwnerName(e.target.value)}
              placeholder="උදා: නිමල් පෙරේරා"
              className={inputCls}
            />
            <SinhalaHint value={ownerName} onApplyFix={setOwnerName} showEnglishTip />
          </div>
        </div>

        <div>
          <label htmlFor="env-addr" className={labelCls}>
            Premises Address (ස්ථානයේ ලිපිනය) <span className="text-red-600">*</span>
          </label>
          <textarea
            id="env-addr"
            rows={2}
            required
            lang="si"
            maxLength={1000}
            value={address}
            onChange={(e) => setAddress(e.target.value)}
            placeholder="උදා: අංක 42, ප්‍රධාන වීදිය, බළන්ගොඩ"
            className={inputCls}
          />
          <SinhalaHint value={address} onApplyFix={setAddress} showEnglishTip />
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
              disabled={isLockedLegalRecord}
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
              Business Category (කර්මාන්ත වර්ගය) <span className="text-red-600">*</span>
            </label>
            <input
              id="env-cat"
              list="env-cert-categories-list"
              required
              disabled={isLockedLegalRecord}
              maxLength={100}
              value={businessCategory}
              onChange={(e) => handleCategoryChange(e.target.value)}
              className={inputCls}
            />
            <datalist id="env-cert-categories-list">
              {ENV_CERT_CATEGORIES.map((c) => (
                <option key={c.en} value={c.en}>
                  {c.si}
                </option>
              ))}
            </datalist>
            {businessCategorySi && (
              <p className="mt-1 text-[11px] text-[#8a5a58] envcert-print-font">
                {businessCategorySi}
              </p>
            )}
          </div>

          <div>
            <label htmlFor="env-ward" className={labelCls}>
              Council Ward (Optional)
            </label>
            <select
              id="env-ward"
              disabled={isLockedLegalRecord}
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

        <div className="grid gap-3.5 sm:grid-cols-2">
          <div>
            <label htmlFor="env-special-cond" className={labelCls}>
              Extra Certificate Conditions (Optional / විශේෂ කොන්දේසි)
            </label>
            <textarea
              id="env-special-cond"
              rows={2}
              lang="si"
              disabled={isLockedLegalRecord}
              maxLength={4000}
              value={specialConditionsSi}
              onChange={(e) => setSpecialConditionsSi(e.target.value)}
              placeholder="Printed as Clause 03 below standard Gazette rules."
              className={inputCls}
            />
            <SinhalaHint value={specialConditionsSi} onApplyFix={setSpecialConditionsSi} />
          </div>

          {mode === "create" && (
            <div>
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
        </div>

        {/* Live Certificate Preview */}
        {(businessName.trim() || address.trim()) && (
          <div className="rounded-lg border border-dashed border-[#dcc6c4] bg-[#fcf8f7] px-3.5 py-2.5">
            <div className="flex items-center gap-1.5 text-[11px] font-semibold text-[#8a5a58]">
              <Sparkles className="h-3.5 w-3.5" />
              <span>Printed Certificate Preview</span>
            </div>
            <p className="mt-1 text-xs font-bold text-black envcert-print-font break-words">
              {businessName.trim() || "—"}
              {ownerName.trim() ? ` (${ownerName.trim()})` : ""}
            </p>
            <p className="text-xs text-black envcert-print-font break-words">
              {address.trim() || "—"}
            </p>
          </div>
        )}

        {/* Collapsed Optional English Reference (only shown for older bilingual records or curious admins) */}
        {!isLockedLegalRecord && (
          <details className="rounded-lg border border-[#f0e6e5] bg-white px-3.5 py-2 text-xs" open={hasDistinctEnglish}>
            <summary className="flex cursor-pointer items-center gap-1.5 font-semibold text-[#8a5a58] hover:text-[#5a0000]">
              <ChevronDown className="h-3.5 w-3.5" />
              Optional English Reference (only if different from above)
            </summary>
            <div className="mt-3 grid gap-3 sm:grid-cols-2">
              <div>
                <label htmlFor="env-bname-en" className={labelCls}>
                  English Business Name
                </label>
                <input
                  id="env-bname-en"
                  type="text"
                  maxLength={255}
                  value={businessNameEn}
                  onChange={(e) => setBusinessNameEn(e.target.value)}
                  placeholder="Optional English name for search"
                  className={inputCls}
                />
              </div>
              <div>
                <label htmlFor="env-oname-en" className={labelCls}>
                  English Owner Name
                </label>
                <input
                  id="env-oname-en"
                  type="text"
                  maxLength={255}
                  value={ownerNameEn}
                  onChange={(e) => setOwnerNameEn(e.target.value)}
                  placeholder="Optional English name"
                  className={inputCls}
                />
              </div>
              <div className="sm:col-span-2">
                <label htmlFor="env-addr-en" className={labelCls}>
                  English Address
                </label>
                <input
                  id="env-addr-en"
                  type="text"
                  maxLength={1000}
                  value={addressEn}
                  onChange={(e) => setAddressEn(e.target.value)}
                  placeholder="Optional English address"
                  className={inputCls}
                />
              </div>
            </div>
          </details>
        )}
      </form>
    </EnvCertDialog>
  );
}
