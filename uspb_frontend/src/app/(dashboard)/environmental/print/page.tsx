"use client";

import { Suspense, useEffect, useState, useSyncExternalStore } from "react";
import Link from "next/link";
import { useSearchParams } from "next/navigation";
import {
  AlertCircle,
  AlertTriangle,
  ArrowLeft,
  Eye,
  EyeOff,
  FileCheck2,
  Printer,
  RotateCcw,
  Upload,
} from "lucide-react";
import { extractApiError } from "@/lib/garbageFeeUtils";
import { formatGazetteDate, isMissingSinhalaPrintFields } from "@/lib/sinhalaUtils";
import {
  clearCertificateTemplate,
  loadSavedCertificateTemplate,
  saveCertificateTemplate,
} from "@/lib/templateStore";
import envCertService from "@/services/envCertService";
import { EnvironmentalCert } from "@/types";

const DEFAULT_TEMPLATE_URL = "/images/env-cert-template.jpg";
const OFFSET_STORAGE_KEY = "uspb_envcert_print_offset_v2";

interface PrintOffset {
  xMm: number;
  yMm: number;
}

const DEFAULT_OFFSET: PrintOffset = { xMm: 0, yMm: 0 };
let cachedOffsetRaw: string | null = null;
let cachedOffsetVal: PrintOffset = DEFAULT_OFFSET;
const offsetListeners = new Set<() => void>();

function subscribeOffset(cb: () => void): () => void {
  offsetListeners.add(cb);
  const onStorage = (e: StorageEvent) => {
    if (e.key === OFFSET_STORAGE_KEY) cb();
  };
  if (typeof window !== "undefined") window.addEventListener("storage", onStorage);
  return () => {
    offsetListeners.delete(cb);
    if (typeof window !== "undefined") window.removeEventListener("storage", onStorage);
  };
}

function getOffsetSnapshot(): PrintOffset {
  if (typeof window === "undefined") return DEFAULT_OFFSET;
  try {
    const raw = window.localStorage.getItem(OFFSET_STORAGE_KEY);
    if (raw === cachedOffsetRaw) return cachedOffsetVal;
    cachedOffsetRaw = raw;
    if (!raw) {
      cachedOffsetVal = DEFAULT_OFFSET;
      return cachedOffsetVal;
    }
    const parsed = JSON.parse(raw) as Partial<PrintOffset>;
    const x = Number(parsed.xMm);
    const y = Number(parsed.yMm);
    cachedOffsetVal = {
      xMm: Number.isFinite(x) ? Math.max(-15, Math.min(15, x)) : 0,
      yMm: Number.isFinite(y) ? Math.max(-15, Math.min(15, y)) : 0,
    };
    return cachedOffsetVal;
  } catch {
    return DEFAULT_OFFSET;
  }
}

function writeOffset(next: PrintOffset): void {
  const clamped: PrintOffset = {
    xMm: Math.max(-15, Math.min(15, next.xMm)),
    yMm: Math.max(-15, Math.min(15, next.yMm)),
  };
  try {
    const serialized = JSON.stringify(clamped);
    window.localStorage.setItem(OFFSET_STORAGE_KEY, serialized);
    cachedOffsetRaw = serialized;
    cachedOffsetVal = clamped;
  } catch {
    cachedOffsetVal = clamped;
  }
  offsetListeners.forEach((cb) => cb());
}

/**
 * Scales overlay font size down smoothly for long Sinhala strings so text fits
 * cleanly inside the pre-printed dotted blanks without colliding with printed labels.
 */
function getAutoFitFontPt(
  text: string,
  basePt: number,
  minPt: number,
  softMaxChars: number
): number {
  const len = text.trim().length;
  if (len <= softMaxChars) return basePt;
  const ratio = softMaxChars / len;
  return Math.max(minPt, Number((basePt * Math.max(ratio, 0.72)).toFixed(2)));
}

function parsePositiveId(raw: string | null): number | null {
  if (!raw) return null;
  if (!/^\d+$/.test(raw.trim())) return null;
  const n = Number(raw.trim());
  return Number.isSafeInteger(n) && n > 0 ? n : null;
}

function PrintEngineContent() {
  const searchParams = useSearchParams();
  const rawId = searchParams.get("id");
  const selectedId = parsePositiveId(rawId);
  const invalidIdParam = Boolean(rawId && !selectedId);

  const [certs, setCerts] = useState<EnvironmentalCert[]>([]);
  const [totalApproved, setTotalApproved] = useState(0);
  const [page, setPage] = useState(1);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  const [showPreviewBg, setShowPreviewBg] = useState(true);
  const [showConditions, setShowConditions] = useState(true);
  const [printing, setPrinting] = useState(false);

  const offset = useSyncExternalStore(subscribeOffset, getOffsetSnapshot, () => DEFAULT_OFFSET);
  const [customTemplateUrl, setCustomTemplateUrl] = useState<string | null>(null);
  const [customTemplateName, setCustomTemplateName] = useState<string | null>(null);

  // Automatically load any custom uploaded scan from IndexedDB; otherwise fall back to
  // the bundled official blank letter preview image (/images/env-cert-template.jpg).
  useEffect(() => {
    let active = true;
    let objectUrl: string | null = null;
    loadSavedCertificateTemplate().then((saved) => {
      if (!active || !saved) return;
      objectUrl = URL.createObjectURL(saved.blob);
      setCustomTemplateUrl(objectUrl);
      setCustomTemplateName(saved.name);
    });
    return () => {
      active = false;
      if (objectUrl) URL.revokeObjectURL(objectUrl);
    };
  }, []);

  useEffect(() => {
    let active = true;
    const load = async () => {
      if (invalidIdParam) {
        setError("Invalid certificate ID in URL.");
        setCerts([]);
        setLoading(false);
        return;
      }
      setLoading(true);
      setError(null);
      try {
        if (selectedId) {
          const single = await envCertService.getEnvCertById(selectedId);
          if (!active) return;
          if (single.status !== "APPROVED" || single.is_expired) {
            setError(
              single.is_expired
                ? `${single.registration_no} has expired and cannot be printed until renewed.`
                : `Only APPROVED certificates can be printed. ${single.registration_no} is currently ${single.status.replace(/_/g, " ")}.`
            );
            setCerts([]);
            setTotalApproved(0);
          } else {
            setCerts([single]);
            setTotalApproved(1);
          }
        } else {
          const res = await envCertService.listApprovedEnvCerts(page, 25);
          if (!active) return;
          setCerts(res.records || []);
          setTotalApproved(res.total || 0);
        }
      } catch (err) {
        if (active) {
          setError(extractApiError(err, "Unable to load approved certificates for printing."));
          setCerts([]);
          setTotalApproved(0);
        }
      } finally {
        if (active) setLoading(false);
      }
    };
    void load();
    return () => {
      active = false;
    };
  }, [selectedId, invalidIdParam, page]);

  const handlePrint = async () => {
    setPrinting(true);
    try {
      if (typeof document !== "undefined" && "fonts" in document) {
        await Promise.race([
          document.fonts.ready,
          new Promise((resolve) => setTimeout(resolve, 2500)),
        ]);
      }
      window.print();
    } finally {
      setPrinting(false);
    }
  };

  const handleTemplateUpload = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    e.target.value = "";
    if (!file) return;
    if (!["image/png", "image/jpeg", "image/webp"].includes(file.type)) {
      setError("Choose a PNG, JPG, or WebP blank certificate scan image.");
      return;
    }
    setError(null);
    await saveCertificateTemplate(file);
    if (customTemplateUrl) URL.revokeObjectURL(customTemplateUrl);
    setCustomTemplateUrl(URL.createObjectURL(file));
    setCustomTemplateName(file.name);
    setShowPreviewBg(true);
  };

  const handleTemplateReset = async () => {
    await clearCertificateTemplate();
    if (customTemplateUrl) URL.revokeObjectURL(customTemplateUrl);
    setCustomTemplateUrl(null);
    setCustomTemplateName(null);
  };

  const activePreviewUrl = customTemplateUrl || DEFAULT_TEMPLATE_URL;
  const missingDataWarnings = certs.filter(
    (c) => !c.issued_date || !c.expiry_date || isMissingSinhalaPrintFields(c)
  );

  return (
    <div className="space-y-5 print:space-y-0">
      {/* Screen-Only Toolbar */}
      <div className="mx-auto max-w-[210mm] space-y-4 print:hidden">
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div>
            <Link
              href="/environmental?tab=overview"
              className="inline-flex items-center gap-1.5 text-xs font-semibold text-[#800000] hover:underline"
            >
              <ArrowLeft className="h-3.5 w-3.5" />
              Back to Environmental Certificates
            </Link>
            <h1 className="mt-1 text-2xl font-bold text-[#5a0000]">
              Certificate Print Overlay
            </h1>
            <p className="text-xs text-[#6f5a58]">
              {selectedId
                ? `Previewing ${certs[0]?.registration_no || `#${selectedId}`} on the official blank letter. Only the filled fields and extra lines print.`
                : `Approved print queue (showing ${certs.length} of ${totalApproved} active certificate(s)). Only filled fields and extra lines print.`}
            </p>
          </div>

          <button
            type="button"
            disabled={certs.length === 0 || printing || loading}
            onClick={() => void handlePrint()}
            className="inline-flex items-center gap-2 rounded-lg bg-[#800000] px-5 py-2.5 text-sm font-semibold text-white shadow-sm hover:bg-[#5a0000] disabled:opacity-50"
          >
            <Printer className="h-4 w-4" />
            {printing
              ? "Preparing Sinhala Fonts..."
              : selectedId
              ? "Print Fields & Clauses"
              : "Print All Fields & Clauses"}
          </button>
        </div>

        {/* Controls Panel */}
        <div className="rounded-xl border border-[#dcc6c4] bg-white p-4 space-y-3 shadow-2xs">
          <div className="flex flex-wrap items-center justify-between gap-4">
            <div className="flex flex-wrap items-center gap-4">
              <label className="inline-flex items-center gap-2 text-xs font-semibold text-[#5a0000] cursor-pointer">
                <input
                  type="checkbox"
                  checked={showConditions}
                  onChange={(e) => setShowConditions(e.target.checked)}
                  className="h-4 w-4 rounded border-[#dcc6c4] accent-[#800000]"
                />
                Print Extra Clauses (01 &amp; 02)
              </label>

              <button
                type="button"
                onClick={() => setShowPreviewBg((v) => !v)}
                className="inline-flex items-center gap-1.5 rounded-md border border-[#dcc6c4] bg-[#fcf8f7] px-2.5 py-1 text-xs font-semibold text-[#5a0000] hover:bg-[#f0e0df]"
              >
                {showPreviewBg ? (
                  <>
                    <EyeOff className="h-3.5 w-3.5" /> Hide Preview Letter
                  </>
                ) : (
                  <>
                    <Eye className="h-3.5 w-3.5" /> Show Preview Letter
                  </>
                )}
              </button>
            </div>

            <div className="flex flex-wrap items-center gap-3 text-xs text-[#5a0000]">
              <span className="font-semibold">Printer Offset:</span>
              <label className="inline-flex items-center gap-1">
                X (mm)
                <input
                  type="number"
                  step="0.5"
                  min={-15}
                  max={15}
                  value={offset.xMm}
                  onChange={(e) =>
                    writeOffset({ ...offset, xMm: Number(e.target.value) || 0 })
                  }
                  className="w-16 rounded border border-[#dcc6c4] px-1.5 py-1 text-center font-mono text-xs"
                />
              </label>
              <label className="inline-flex items-center gap-1">
                Y (mm)
                <input
                  type="number"
                  step="0.5"
                  min={-15}
                  max={15}
                  value={offset.yMm}
                  onChange={(e) =>
                    writeOffset({ ...offset, yMm: Number(e.target.value) || 0 })
                  }
                  className="w-16 rounded border border-[#dcc6c4] px-1.5 py-1 text-center font-mono text-xs"
                />
              </label>
              <button
                type="button"
                onClick={() => writeOffset(DEFAULT_OFFSET)}
                className="inline-flex items-center gap-1 rounded border border-[#dcc6c4] px-2 py-1 text-[11px] font-semibold hover:bg-[#f0e0df]"
              >
                <RotateCcw className="h-3 w-3" />
                Reset
              </button>
            </div>
          </div>

          <div className="flex flex-wrap items-center justify-between gap-3 border-t border-[#f0e6e5] pt-3 text-xs">
            <div className="flex flex-wrap items-center gap-2.5">
              <label className="inline-flex cursor-pointer items-center gap-1.5 rounded-lg border border-[#dcc6c4] bg-[#fcf8f7] px-3 py-1.5 font-semibold text-[#5a0000] hover:bg-[#f0e0df]">
                <Upload className="h-3.5 w-3.5" />
                Change Preview Image
                <input
                  type="file"
                  accept="image/png,image/jpeg,image/webp"
                  className="sr-only"
                  onChange={(e) => void handleTemplateUpload(e)}
                />
              </label>

              {customTemplateUrl ? (
                <>
                  <span className="inline-flex items-center gap-1 text-emerald-700 font-medium">
                    <FileCheck2 className="h-3.5 w-3.5" />
                    Custom preview saved: {customTemplateName}
                  </span>
                  <button
                    type="button"
                    onClick={() => void handleTemplateReset()}
                    className="font-semibold text-[#800000] underline"
                  >
                    Use Default Letter
                  </button>
                </>
              ) : (
                <span className="inline-flex items-center gap-1 text-[#6f5a58]">
                  <FileCheck2 className="h-3.5 w-3.5 text-emerald-700" />
                  Official blank letter loaded automatically (preview only — never prints)
                </span>
              )}
            </div>
          </div>

          <p className="rounded-lg bg-[#fcf8f7] border border-[#f0e6e5] px-3 py-2 text-[11px] text-[#5a3f3d]">
            <strong>How printing works:</strong> Insert the pre-printed official letter into the printer. When you click <strong>Print</strong>, the background letter is automatically hidden and <strong>only the filled fields and extra Clauses 01 &amp; 02</strong> are printed onto the paper. Print dialog: <strong>A4 Portrait • Scale 100% • Margins None • Headers/Footers Off</strong>.
          </p>

          {!selectedId && totalApproved > 25 && (
            <div className="flex items-center justify-between border-t border-[#f0e6e5] pt-3 text-xs text-[#5a3f3d]">
              <span>
                Batch Page {page} of {Math.max(1, Math.ceil(totalApproved / 25))} ({totalApproved} active total)
              </span>
              <div className="flex gap-2">
                <button
                  type="button"
                  disabled={page <= 1}
                  onClick={() => setPage((p) => Math.max(1, p - 1))}
                  className="rounded border border-[#dcc6c4] bg-white px-2.5 py-1 font-semibold text-[#5a0000] hover:bg-[#f0e0df] disabled:opacity-40"
                >
                  Previous Batch
                </button>
                <button
                  type="button"
                  disabled={page >= Math.ceil(totalApproved / 25)}
                  onClick={() => setPage((p) => p + 1)}
                  className="rounded border border-[#dcc6c4] bg-white px-2.5 py-1 font-semibold text-[#5a0000] hover:bg-[#f0e0df] disabled:opacity-40"
                >
                  Next Batch
                </button>
              </div>
            </div>
          )}
        </div>

        {/* Non-blocking Warnings */}
        {missingDataWarnings.length > 0 && (
          <div className="flex items-start gap-2.5 rounded-xl border border-amber-200 bg-amber-50 px-4 py-3 text-xs text-amber-900">
            <AlertTriangle className="h-4 w-4 shrink-0 mt-0.5 text-amber-600" />
            <p>
              <strong>{missingDataWarnings.length} certificate(s)</strong> have missing Sinhala text or dates. Missing dates stay blank rather than printing &quot;N/A&quot;. Update via{" "}
              <Link href="/environmental?tab=applications" className="font-semibold underline">
                Applications &amp; Intake
              </Link>
              .
            </p>
          </div>
        )}
      </div>

      {/* Loading / Error / Empty */}
      {loading ? (
        <div className="mx-auto max-w-[210mm] rounded-xl border border-[#f0e6e5] bg-white p-10 text-center text-sm text-[#8a5a58] print:hidden">
          Loading approved certificates...
        </div>
      ) : error ? (
        <div
          role="alert"
          className="mx-auto max-w-[210mm] flex items-center gap-2.5 rounded-xl border border-red-200 bg-red-50 p-5 text-sm text-red-800 print:hidden"
        >
          <AlertCircle className="h-5 w-5 shrink-0" />
          <span>{error}</span>
        </div>
      ) : certs.length === 0 ? (
        <div className="mx-auto max-w-[210mm] rounded-xl border border-[#f0e6e5] bg-white p-10 text-center text-sm text-[#6f5a58] print:hidden">
          No active approved certificates are waiting in the print queue.
        </div>
      ) : (
        <div className="mx-auto max-w-[210mm] space-y-8 print:max-w-none print:space-y-0">
          {certs.map((cert) => {
            const displayAddress = cert.address_si?.trim() || cert.address;
            const displayBusiness = cert.business_name_si?.trim() || cert.business_name;
            const displayOwner = cert.owner_name_si?.trim() || cert.owner_name;
            const partyText = displayOwner ? `${displayBusiness} (${displayOwner})` : displayBusiness;
            const issued = formatGazetteDate(cert.issued_date);
            const expiry = formatGazetteDate(cert.expiry_date);

            // Auto-shrink long text smoothly so it fits cleanly inside the dotted blanks.
            const addressPt = getAutoFitFontPt(displayAddress, 9.5, 7, 36);
            const partyPt = getAutoFitFontPt(partyText, 9.5, 7, 46);

            return (
              <div
                key={cert.id}
                className="envcert-print-sheet relative mx-auto h-[296.5mm] w-[210mm] overflow-hidden border border-[#dcc6c4] bg-white shadow-md"
              >
                {/* Preview-ONLY official blank letter (ALWAYS hidden when printing!) */}
                {showPreviewBg && (
                  // eslint-disable-next-line @next/next/no-img-element
                  <img
                    src={activePreviewUrl}
                    alt="Official blank Environmental Protection License preview"
                    className="pointer-events-none absolute inset-0 h-full w-full object-fill print:hidden"
                  />
                )}

                {/* Print Layer: ONLY input field texts and extra Clauses 01 & 02 (+ optional 03).
                    Top-right ENV-BAL reference number is intentionally NOT printed. */}
                <div
                  className="relative h-full w-full"
                  style={{ transform: `translate(${offset.xMm}mm, ${offset.yMm}mm)` }}
                >
                  {/* District (blank dotted line before "දිස්ත්‍රික්කයේ") */}
                  <div
                    className="envcert-print-font absolute left-[44mm] top-[84.5mm] max-w-[30mm] text-black leading-none"
                    style={{ fontSize: "9.5pt" }}
                  >
                    රත්නපුර
                  </div>

                  {/* Local Authority (blank dotted line before "ප්‍රාදේශීය සභා") */}
                  <div
                    className="envcert-print-font absolute left-[103mm] top-[84.5mm] max-w-[30mm] text-black leading-none"
                    style={{ fontSize: "9.5pt" }}
                  >
                    බළන්ගොඩ
                  </div>

                  {/* Premises Address (blank dotted line after "බල ප්‍රදේශය තුළ") */}
                  <div
                    className="envcert-print-font absolute left-[91mm] top-[91mm] max-w-[86mm] break-words text-black leading-[1.15]"
                    style={{ fontSize: `${addressPt}pt` }}
                  >
                    {displayAddress}
                  </div>

                  {/* Business Name (Owner Name) (blank dotted line between "පිහිටි" and "වෙත") */}
                  <div
                    className="envcert-print-font absolute left-[45mm] top-[96.5mm] max-w-[123mm] break-words font-semibold text-black leading-[1.15]"
                    style={{ fontSize: `${partyPt}pt` }}
                  >
                    {partyText}
                  </div>

                  {/* Validity Start Date (blank dotted line after "මෙම බලපත්‍රය") */}
                  <div
                    className="absolute left-[148mm] top-[142.3mm] max-w-[34mm] font-serif tabular-nums text-black leading-none"
                    style={{ fontSize: "9.5pt" }}
                  >
                    {issued}
                  </div>

                  {/* Validity End Date (blank dotted line between "සිට" and "දක්වා වලංගු වේ") */}
                  <div
                    className="absolute left-[48mm] top-[148.9mm] max-w-[30mm] font-serif tabular-nums text-black leading-none"
                    style={{ fontSize: "9.5pt" }}
                  >
                    {expiry}
                  </div>

                  {/* Extra Lines (not present on pre-printed blank letter): aligned to printed left/right margins */}
                  {showConditions && (
                    <div
                      className="envcert-print-font absolute left-[35mm] top-[186mm] w-[146mm] leading-[1.42] text-black"
                      style={{ fontSize: "8.5pt" }}
                    >
                      <div className="flex gap-2.5">
                        <span className="shrink-0">01.</span>
                        <div>
                          1.1 මෙම කර්මාන්තයේ ක්‍රියාකාරීත්වය නිසා ජනිත වන ශබ්දය අදාළ ඉඩමේ මායිම් වල දී පෙ.ව. 6.00ත් ප.ව. 6.00ත් අතර සේවා කාලය තුළ ඩෙසිබල් 60 හෝ එයට අඩුවෙන් ද, ප.ව. 6.00ත් පෙ.ව. 6.00ත් අතර සේවා කාලය තුළ ඩෙසිබල් 50 හෝ එයට අඩුවෙන් ද පවත්වාගත යුතුය.
                        </div>
                      </div>

                      <div className="mt-3 flex gap-2.5">
                        <span className="shrink-0">02.</span>
                        <div>
                          <div>
                            මෙම කර්මාන්තයේ ක්‍රියාකාරීත්වයෙන් සහ සේවක සේවිකාවන්ගේ පරිභෝජනයෙන් ජනිත වන සියලුම ඝන අපද්‍රව්‍ය :- (Solid Waste) :-
                          </div>
                          <div className="mt-1 pl-4">
                            2.1 කිසියම් ජල මාර්ගයකට හෝ ජලාශයකට හෝ ජල මාර්ගයකට/ජලාශයකට එකතුවන ස්ථානයකට බැහැර නොකළ යුතුය.
                          </div>
                          <div className="mt-0.5 pl-4">
                            2.2 කර්මාන්තය පිහිටි භූමියේ විවෘතව ගොඩගසා නොතැබිය යුතුය.
                          </div>
                        </div>
                      </div>

                      {cert.special_conditions_si?.trim() && (
                        <div className="mt-3 flex gap-2.5">
                          <span className="shrink-0">03.</span>
                          <div className="whitespace-pre-line break-words">
                            {cert.special_conditions_si.trim()}
                          </div>
                        </div>
                      )}
                    </div>
                  )}

                  {/* Approval / Issue Date (blank dotted line after "දිනය :") */}
                  <div
                    className="absolute left-[48mm] top-[260.4mm] max-w-[35mm] font-serif tabular-nums text-black leading-none"
                    style={{ fontSize: "9.5pt" }}
                  >
                    {issued}
                  </div>
                </div>
              </div>
            );
          })}
        </div>
      )}
    </div>
  );
}

export default function EnvironmentalPrintPage() {
  return (
    <Suspense
      fallback={
        <div className="p-10 text-center text-sm text-[#8a5a58] print:hidden">
          Preparing print layout...
        </div>
      }
    >
      <PrintEngineContent />
    </Suspense>
  );
}
