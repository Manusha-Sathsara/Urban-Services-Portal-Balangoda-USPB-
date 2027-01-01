"use client";

import { Suspense, useEffect, useState, useSyncExternalStore } from "react";
import Link from "next/link";
import { useSearchParams } from "next/navigation";
import {
  AlertCircle,
  AlertTriangle,
  ArrowLeft,
  FileCheck2,
  Printer,
  RotateCcw,
  Trash2,
  Upload,
} from "lucide-react";
import {
  CleanGazetteCertificate,
  getAutoFitFontPt,
  getDisplayValues,
} from "@/components/envcert/CleanGazetteCertificate";
import { extractApiError } from "@/lib/garbageFeeUtils";
import { isMissingSinhalaPrintFields } from "@/lib/sinhalaUtils";
import {
  clearCertificateTemplate,
  loadSavedCertificateTemplate,
  saveCertificateTemplate,
} from "@/lib/templateStore";
import envCertService from "@/services/envCertService";
import { EnvironmentalCert } from "@/types";

type PrintMode = "full_clean" | "custom_scan" | "overlay_only";

const OFFSET_STORAGE_KEY = "uspb_envcert_print_offset_v1";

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

  // Default to printing the FULL clean official certificate (no missing background, no re-upload).
  const [printMode, setPrintMode] = useState<PrintMode>("full_clean");
  const [showConditions, setShowConditions] = useState(true);
  const [printBackgroundScan, setPrintBackgroundScan] = useState(true);
  const [printing, setPrinting] = useState(false);

  const offset = useSyncExternalStore(subscribeOffset, getOffsetSnapshot, () => DEFAULT_OFFSET);
  const [templateUrl, setTemplateUrl] = useState<string | null>(null);
  const [templateName, setTemplateName] = useState<string | null>(null);

  // Load any previously saved blank certificate scan automatically from IndexedDB.
  useEffect(() => {
    let active = true;
    let objectUrl: string | null = null;
    loadSavedCertificateTemplate().then((saved) => {
      if (!active || !saved) return;
      objectUrl = URL.createObjectURL(saved.blob);
      setTemplateUrl(objectUrl);
      setTemplateName(saved.name);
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
    if (templateUrl) URL.revokeObjectURL(templateUrl);
    setTemplateUrl(URL.createObjectURL(file));
    setTemplateName(file.name);
    setPrintMode("custom_scan");
  };

  const handleTemplateRemove = async () => {
    await clearCertificateTemplate();
    if (templateUrl) URL.revokeObjectURL(templateUrl);
    setTemplateUrl(null);
    setTemplateName(null);
    if (printMode === "custom_scan") setPrintMode("full_clean");
  };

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
              Certificate Print &amp; PDF Generator
            </h1>
            <p className="text-xs text-[#6f5a58]">
              {selectedId
                ? `Printing ${certs[0]?.registration_no || `#${selectedId}`} on A4 Portrait.`
                : `Approved print queue (showing ${certs.length} of ${totalApproved} active certificate(s)).`}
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
              ? "Print / Save as PDF"
              : "Print All / Save as PDF"}
          </button>
        </div>

        {/* Mode Selector & Controls */}
        <div className="rounded-xl border border-[#dcc6c4] bg-white p-4 space-y-3 shadow-2xs">
          <div className="flex flex-wrap items-center gap-2">
            <button
              type="button"
              onClick={() => setPrintMode("full_clean")}
              className={`rounded-lg px-3.5 py-2 text-xs font-semibold border transition-colors ${
                printMode === "full_clean"
                  ? "bg-[#800000] text-white border-[#800000]"
                  : "bg-[#fcf8f7] text-[#5a0000] border-[#dcc6c4] hover:bg-[#f0e0df]"
              }`}
            >
              Full Clean Certificate (Recommended)
            </button>
            <button
              type="button"
              onClick={() => setPrintMode("custom_scan")}
              className={`rounded-lg px-3.5 py-2 text-xs font-semibold border transition-colors ${
                printMode === "custom_scan"
                  ? "bg-[#800000] text-white border-[#800000]"
                  : "bg-[#fcf8f7] text-[#5a0000] border-[#dcc6c4] hover:bg-[#f0e0df]"
              }`}
            >
              Saved Blank Scan + Text
            </button>
            <button
              type="button"
              onClick={() => setPrintMode("overlay_only")}
              className={`rounded-lg px-3.5 py-2 text-xs font-semibold border transition-colors ${
                printMode === "overlay_only"
                  ? "bg-[#800000] text-white border-[#800000]"
                  : "bg-[#fcf8f7] text-[#5a0000] border-[#dcc6c4] hover:bg-[#f0e0df]"
              }`}
            >
              Text Only (Pre-Printed Paper)
            </button>
          </div>

          <div className="flex flex-wrap items-center justify-between gap-4 border-t border-[#f0e6e5] pt-3">
            <div className="flex flex-wrap items-center gap-4">
              <label className="inline-flex items-center gap-2 text-xs font-semibold text-[#5a0000] cursor-pointer">
                <input
                  type="checkbox"
                  checked={showConditions}
                  onChange={(e) => setShowConditions(e.target.checked)}
                  className="h-4 w-4 rounded border-[#dcc6c4] accent-[#800000]"
                />
                Include Clauses 01 &amp; 02
              </label>

              {printMode === "custom_scan" && (
                <label className="inline-flex items-center gap-2 text-xs font-semibold text-[#5a0000] cursor-pointer">
                  <input
                    type="checkbox"
                    checked={printBackgroundScan}
                    onChange={(e) => setPrintBackgroundScan(e.target.checked)}
                    className="h-4 w-4 rounded border-[#dcc6c4] accent-[#800000]"
                  />
                  Print background scan image
                </label>
              )}
            </div>

            {printMode !== "full_clean" && (
              <div className="flex flex-wrap items-center gap-3 text-xs text-[#5a0000]">
                <span className="font-semibold">Offset:</span>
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
            )}
          </div>

          {printMode === "custom_scan" && (
            <div className="flex flex-wrap items-center justify-between gap-3 border-t border-[#f0e6e5] pt-3 text-xs">
              <div className="flex flex-wrap items-center gap-2.5">
                <label className="inline-flex cursor-pointer items-center gap-1.5 rounded-lg border border-[#dcc6c4] bg-[#fcf8f7] px-3 py-1.5 font-semibold text-[#5a0000] hover:bg-[#f0e0df]">
                  <Upload className="h-3.5 w-3.5" />
                  {templateUrl ? "Change Blank Scan Image" : "Upload Blank Certificate Scan"}
                  <input
                    type="file"
                    accept="image/png,image/jpeg,image/webp"
                    className="sr-only"
                    onChange={(e) => void handleTemplateUpload(e)}
                  />
                </label>

                {templateUrl && (
                  <>
                    <span className="inline-flex items-center gap-1 text-emerald-700 font-medium">
                      <FileCheck2 className="h-3.5 w-3.5" />
                      Auto-saved: {templateName}
                    </span>
                    <button
                      type="button"
                      onClick={() => void handleTemplateRemove()}
                      className="inline-flex items-center gap-1 text-red-700 font-semibold hover:underline"
                    >
                      <Trash2 className="h-3.5 w-3.5" />
                      Remove
                    </button>
                  </>
                )}
              </div>
              <span className="text-[11px] text-[#8a5a58]">
                Saved in this browser so you only upload it once.
              </span>
            </div>
          )}

          <p className="rounded-lg bg-[#fcf8f7] border border-[#f0e6e5] px-3 py-2 text-[11px] text-[#5a3f3d]">
            <strong>Print Dialog:</strong> Paper: <strong>A4 Portrait</strong> • Scale: <strong>100%</strong> • Margins: <strong>None</strong> • Headers &amp; Footers: <strong>Off</strong>. Choose <strong>Save as PDF</strong> to download a crisp vector PDF directly.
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
              <strong>{missingDataWarnings.length} certificate(s)</strong> have missing Sinhala text or dates. Missing dates remain blank rather than printing &quot;N/A&quot;. Update via{" "}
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
            const { business, owner, address, issued, expiry } = getDisplayValues(cert);
            const partyText = owner ? `${business} (${owner})` : business;

            // Responsive point sizes prevent overflowing onto neighboring Gazette text in overlay mode.
            const addressPt = getAutoFitFontPt(address, 10, 7.5, 42);
            const partyPt = getAutoFitFontPt(partyText, 10, 7.5, 48);

            return (
              <div
                key={cert.id}
                className="envcert-print-sheet relative mx-auto h-[296.5mm] w-[210mm] overflow-hidden border border-[#dcc6c4] bg-white shadow-md"
              >
                {printMode === "full_clean" ? (
                  <CleanGazetteCertificate cert={cert} showConditions={showConditions} />
                ) : (
                  <>
                    {/* Optional auto-loaded blank scan background (prints when printBackgroundScan is checked!) */}
                    {printMode === "custom_scan" && templateUrl && (
                      // eslint-disable-next-line @next/next/no-img-element
                      <img
                        src={templateUrl}
                        alt="Saved blank certificate template"
                        className={`pointer-events-none absolute inset-0 h-full w-full object-fill ${
                          printBackgroundScan ? "" : "opacity-45 print:hidden"
                        }`}
                      />
                    )}

                    {/* Calibrated Overlay Layer (NO ENV-BAL number on top right!) */}
                    <div
                      className="relative h-full w-full"
                      style={{ transform: `translate(${offset.xMm}mm, ${offset.yMm}mm)` }}
                    >
                      {/* District (before "දිස්ත්‍රික්කයේ") */}
                      <div
                        className="envcert-print-font absolute left-[30mm] top-[69mm] max-w-[42mm] text-black leading-tight"
                        style={{ fontSize: "10pt" }}
                      >
                        රත්නපුර
                      </div>

                      {/* Local Authority (between "දිස්ත්‍රික්කයේ" and "ප්‍රාදේශීය සභා") */}
                      <div
                        className="envcert-print-font absolute left-[90mm] top-[69mm] max-w-[50mm] text-black leading-tight"
                        style={{ fontSize: "10pt" }}
                      >
                        බළන්ගොඩ
                      </div>

                      {/* Premises Address (auto-shrinks + wraps inside dotted line width) */}
                      <div
                        className="envcert-print-font absolute left-[82mm] top-[76mm] max-w-[106mm] break-words text-black leading-[1.15]"
                        style={{ fontSize: `${addressPt}pt` }}
                      >
                        {address}
                      </div>

                      {/* Business Name (Owner Name) (auto-shrinks + wraps) */}
                      <div
                        className="envcert-print-font absolute left-[40mm] top-[82mm] max-w-[148mm] break-words font-semibold text-black leading-[1.15]"
                        style={{ fontSize: `${partyPt}pt` }}
                      >
                        {partyText}
                      </div>

                      {/* Validity Start Date (on "මෙම බලපත්‍රය ......." line) */}
                      <div
                        className="absolute left-[131mm] top-[139mm] max-w-[44mm] font-serif tabular-nums text-black leading-none"
                        style={{ fontSize: "9.5pt" }}
                      >
                        {issued}
                      </div>

                      {/* Validity End Date (on "සිට ....... දක්වා වලංගු වේ" line) */}
                      <div
                        className="absolute left-[38mm] top-[146mm] max-w-[46mm] font-serif tabular-nums text-black leading-none"
                        style={{ fontSize: "9.5pt" }}
                      >
                        {expiry}
                      </div>

                      {/* Gazette Clauses 01 & 02 (+ optional 03) */}
                      {showConditions && (
                        <div
                          className="envcert-print-font absolute left-[18mm] top-[184mm] w-[174mm] leading-[1.35] text-black"
                          style={{ fontSize: "8.5pt" }}
                        >
                          <div className="flex gap-2">
                            <span>01.</span>
                            <div>
                              1.1 මෙම කර්මාන්තයේ ක්‍රියාකාරීත්වය නිසා ජනිත වන ශබ්දය අදාළ ඉඩමේ මායිම් වල දී පෙ.ව. 6.00ත් ප.ව. 6.00ත් අතර සේවා කාලය තුළ ඩෙසිබල් 60 හෝ එයට අඩුවෙන් ද, ප.ව. 6.00ත් පෙ.ව. 6.00ත් අතර සේවා කාලය තුළ ඩෙසිබල් 50 හෝ එයට අඩුවෙන් ද පවත්වාගත යුතුය.
                            </div>
                          </div>

                          <div className="mt-2.5 flex gap-2">
                            <span>02.</span>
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
                            <div className="mt-2.5 flex gap-2">
                              <span>03.</span>
                              <div className="whitespace-pre-line break-words">
                                {cert.special_conditions_si.trim()}
                              </div>
                            </div>
                          )}
                        </div>
                      )}

                      {/* Approval / Issue Date (bottom-left "දිනය") */}
                      <div
                        className="absolute left-[34mm] top-[259mm] max-w-[44mm] font-serif tabular-nums text-black leading-none"
                        style={{ fontSize: "9.5pt" }}
                      >
                        {issued}
                      </div>
                    </div>
                  </>
                )}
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
