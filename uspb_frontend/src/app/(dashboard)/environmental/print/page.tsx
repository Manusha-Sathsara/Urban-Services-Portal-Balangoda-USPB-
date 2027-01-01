"use client";

import { Suspense, useEffect, useState, useSyncExternalStore } from "react";
import Link from "next/link";
import { useSearchParams } from "next/navigation";
import {
  AlertCircle,
  AlertTriangle,
  ArrowLeft,
  Eye,
  Printer,
  RotateCcw,
  Upload,
} from "lucide-react";
import { extractApiError } from "@/lib/garbageFeeUtils";
import {
  formatGazetteDate,
  isMissingSinhalaPrintFields,
} from "@/lib/sinhalaUtils";
import envCertService from "@/services/envCertService";
import { EnvironmentalCert } from "@/types";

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
  const [showConditions, setShowConditions] = useState(true);
  const [printing, setPrinting] = useState(false);
  const offset = useSyncExternalStore(subscribeOffset, getOffsetSnapshot, () => DEFAULT_OFFSET);
  const [guideUrl, setGuideUrl] = useState<string | null>(null);

  useEffect(() => {
    return () => {
      if (guideUrl) URL.revokeObjectURL(guideUrl);
    };
  }, [guideUrl]);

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

  const handleGuideUpload = (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    e.target.value = "";
    if (!file) return;
    if (!["image/png", "image/jpeg", "image/webp"].includes(file.type)) {
      setError("Choose a PNG, JPG, or WebP scan image for on-screen alignment preview.");
      return;
    }
    setGuideUrl(URL.createObjectURL(file));
  };

  const missingDataWarnings = certs.filter(
    (c) =>
      !c.registration_no ||
      !c.issued_date ||
      !c.expiry_date ||
      isMissingSinhalaPrintFields(c)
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
                ? "Single certificate A4 overlay calibrated for Balangoda Urban Council Gazette stationery."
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

        {/* Settings & Calibration Panel */}
        <div className="rounded-xl border border-[#dcc6c4] bg-white p-4 space-y-3 shadow-2xs">
          <div className="flex flex-wrap items-center justify-between gap-4">
            <label className="inline-flex items-center gap-2 text-xs font-semibold text-[#5a0000] cursor-pointer">
              <input
                type="checkbox"
                checked={showConditions}
                onChange={(e) => setShowConditions(e.target.checked)}
                className="h-4 w-4 rounded border-[#dcc6c4] accent-[#800000]"
              />
              Include Gazette Clauses 01 &amp; 02 (turn off if pre-printed on paper)
            </label>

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
                    writeOffset({
                      ...offset,
                      xMm: Number(e.target.value) || 0,
                    })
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
                    writeOffset({
                      ...offset,
                      yMm: Number(e.target.value) || 0,
                    })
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
            <div className="flex flex-wrap items-center gap-2">
              <label className="inline-flex cursor-pointer items-center gap-1.5 rounded-lg border border-[#dcc6c4] bg-[#fcf8f7] px-3 py-1.5 font-semibold text-[#5a0000] hover:bg-[#f0e0df]">
                <Upload className="h-3.5 w-3.5" />
                {guideUrl ? "Change Scan Alignment Image" : "Load Scan Image Guide (Preview Only)"}
                <input
                  type="file"
                  accept="image/png,image/jpeg,image/webp"
                  className="sr-only"
                  onChange={handleGuideUpload}
                />
              </label>
              {guideUrl && (
                <button
                  type="button"
                  onClick={() => setGuideUrl(null)}
                  className="text-xs font-semibold text-red-700 underline"
                >
                  Remove guide
                </button>
              )}
              <span className="text-[11px] text-[#8a5a58] inline-flex items-center gap-1">
                <Eye className="h-3 w-3" /> Never uploaded or printed — stays in this browser to align text.
              </span>
            </div>
          </div>

          <p className="rounded-lg bg-[#fcf8f7] border border-[#f0e6e5] px-3 py-2 text-[11px] text-[#5a3f3d]">
            <strong>Print Dialog Settings:</strong> Paper: <strong>A4 Portrait</strong> • Scale: <strong>100% (Actual Size)</strong> • Margins: <strong>None</strong> • Headers &amp; Footers: <strong>Off</strong>. To download a direct PDF, choose <strong>Save as PDF</strong> as the destination.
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
            <div>
              <p className="font-semibold">
                {missingDataWarnings.length} certificate(s) have incomplete Sinhala print fields or dates.
              </p>
              <p className="mt-0.5">
                Blank Sinhala fields fall back to English text. Missing dates stay blank rather than printing &quot;N/A&quot;. Edit the record in{" "}
                <Link href="/environmental?tab=applications" className="font-semibold underline">
                  Applications &amp; Intake
                </Link>{" "}
                if needed.
              </p>
            </div>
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
            const issuedFormatted = formatGazetteDate(cert.issued_date);
            const expiryFormatted = formatGazetteDate(cert.expiry_date);

            return (
              <div
                key={cert.id}
                className="envcert-print-sheet relative mx-auto h-[296.5mm] w-[210mm] overflow-hidden border border-[#dcc6c4] bg-white shadow-md"
              >
                {/* Optional screen-only blank scan alignment background */}
                {guideUrl && (
                  // eslint-disable-next-line @next/next/no-img-element
                  <img
                    src={guideUrl}
                    alt="Scan alignment guide"
                    className="pointer-events-none absolute inset-0 h-full w-full object-fill opacity-40 print:hidden"
                  />
                )}

                {/* Offset wrapper for fine printer alignment */}
                <div
                  className="relative h-full w-full"
                  style={{ transform: `translate(${offset.xMm}mm, ${offset.yMm}mm)` }}
                >
                  {/* Certificate / Registration No (after "No. CEA D") */}
                  <div className="absolute left-[148mm] top-[31mm] max-w-[56mm] break-all font-mono text-[11px] leading-tight text-black">
                    {cert.registration_no}
                  </div>

                  {/* Blank 1a: District (before "දිස්ත්‍රික්කයේ") */}
                  <div className="envcert-print-font absolute left-[30mm] top-[68mm] max-w-[45mm] text-sm text-black">
                    රත්නපුර
                  </div>

                  {/* Blank 1b: Local Authority (between "දිස්ත්‍රික්කයේ" and "නගර සභා") */}
                  <div className="envcert-print-font absolute left-[90mm] top-[68mm] max-w-[55mm] text-sm text-black">
                    බළන්ගොඩ
                  </div>

                  {/* Blank 2: Premises Address */}
                  <div className="envcert-print-font absolute left-[82mm] top-[75mm] max-w-[112mm] break-words text-sm leading-tight text-black">
                    {displayAddress}
                  </div>

                  {/* Blank 3: Business Name (Owner Name) */}
                  <div className="envcert-print-font absolute left-[40mm] top-[81mm] max-w-[155mm] break-words text-sm font-bold leading-tight text-black">
                    {displayBusiness}
                    {displayOwner ? ` (${displayOwner})` : ""}
                  </div>

                  {/* Validity Start Date (on "බලපත්‍රය" line) */}
                  <div className="absolute left-[129mm] top-[142mm] max-w-[45mm] font-serif text-sm text-black">
                    {issuedFormatted}
                  </div>

                  {/* Validity End Date (on "සිට ... දක්වා වලංගු වේ" line) */}
                  <div className="absolute left-[43mm] top-[148mm] max-w-[45mm] font-serif text-sm text-black">
                    {expiryFormatted}
                  </div>

                  {/* Gazette Conditions (toggleable for pre-printed stationery) */}
                  {showConditions && (
                    <div className="envcert-print-font absolute left-[18mm] top-[184mm] w-[175mm] text-[11px] leading-[1.35] text-black">
                      <div className="flex gap-2">
                        <span>01.</span>
                        <div>
                          <div>
                            1.1 මෙම කර්මාන්තයේ ක්‍රියාකාරීත්වය නිසා ජනිත වන ශබ්දය අදාළ ඉඩමේ මායිම් වල දී පෙ.ව. 6.00ත් ප.ව. 6.00ත් අතර සේවා කාලය තුළ ඩෙසිබල් 60 හෝ එයට අඩුවෙන් ද, ප.ව. 6.00ත් පෙ.ව. 6.00ත් අතර සේවා කාලය තුළ ඩෙසිබල් 50 හෝ එයට අඩුවෙන් ද පවත්වාගත යුතුය.
                          </div>
                        </div>
                      </div>

                      <div className="mt-3 flex gap-2">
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
                        <div className="mt-3 flex gap-2">
                          <span>03.</span>
                          <div className="whitespace-pre-line break-words">
                            {cert.special_conditions_si.trim()}
                          </div>
                        </div>
                      )}
                    </div>
                  )}

                  {/* Approval / Issue Date (bottom-left signature date line) */}
                  <div className="absolute left-[35mm] top-[262mm] max-w-[45mm] font-serif text-base text-black">
                    {issuedFormatted}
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
