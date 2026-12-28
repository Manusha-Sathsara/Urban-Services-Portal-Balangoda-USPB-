"use client";
import { useEffect, useState } from 'react';

/**
 * Represents an Environmental Clearance Certificate within the USPB system.
 * This interface strictly types the data returned from the Go backend
 * to ensure the X/Y print calibration receives exact string lengths.
 * 
 * @property {number} id - The unique database identifier.
 * @property {string} business_name - The registered name of the municipal business.
 * @property {string} owner_name - The legal owner receiving the clearance.
 * @property {string} inspection_date - ISO-8601 formatted date of the PHI visit.
 * @property {string} status - Current state (must be APPROVED for printing).
 */
export interface EnvironmentalCertificate {
  id: number;
  business_name: string;
  owner_name: string;
  inspection_date: string;
  status: 'PENDING' | 'APPROVED' | 'REJECTED';
  inspection_notes?: string;

  address?: string;
  registration_no?: string;
  issued_date?: string;
  expiry_date?: string;
}

export default function PrintEngine() {
  const [certs, setCerts] = useState<EnvironmentalCertificate[]>([]);
  const [showRef, setShowRef] = useState(true);
  const [showGrid, setShowGrid] = useState(false);
  const [showConditions, setShowConditions] = useState(false);

  useEffect(() => {
    // Fetch only the APPROVED certificates from your Go backend
    // These are queued for X/Y calibrated printing on official Gazette paper.
    fetch('http://localhost:8080/api/v1/environmental-certs/approved')
      .then(res => res.json())
      .then(data => {
        if (data.success && data.data) {
          setCerts(data.data);
        }
      })
      .catch(err => console.error("Error fetching approved certs:", err));
  }, []);

  const formatGazetteDate = (date: Date) => {
    const y = date.getFullYear();
    const m = String(date.getMonth() + 1).padStart(2, '0');
    const d = String(date.getDate()).padStart(2, '0');
    return `${y}.${m}.${d}`;
  };

  const getValidityDates = (cert: EnvironmentalCertificate) => {
    const baseRaw = cert.issued_date || cert.inspection_date;
    if (!baseRaw) return { start: 'N/A', end: 'N/A' };

    const startDate = new Date(baseRaw);
    if (Number.isNaN(startDate.getTime())) return { start: baseRaw.split('T')[0], end: 'N/A' };

    let endDate: Date;
    if (cert.expiry_date) {
      const parsedEnd = new Date(cert.expiry_date);
      endDate = Number.isNaN(parsedEnd.getTime())
        ? new Date(startDate.getFullYear() + 3, startDate.getMonth(), startDate.getDate())
        : parsedEnd;
    } else {
      endDate = new Date(startDate.getFullYear() + 3, startDate.getMonth(), startDate.getDate());
    }

    return {
      start: formatGazetteDate(startDate),
      end: formatGazetteDate(endDate),
    };
  };

  return (
    <div className="min-h-screen bg-[#faf4f3] p-8 print:p-0 print:bg-white">
      
      {/* Control Panel (Hidden during printing) */}
      <div className="mb-6 flex max-w-4xl mx-auto items-center justify-between print:hidden">
        <div>
          <h1 className="text-2xl font-bold text-[#800000]">Gazette Print Engine</h1>
          <p className="text-sm text-gray-600">Ensure official Gazette paper is loaded in the printer.</p>
        </div>
        {/* Replace just the Print button with this wrapper */}
        <div className="flex items-center gap-3">
          <button
            onClick={() => setShowRef((v) => !v)}
            className="rounded border border-[#800000] px-3 py-2 text-sm font-medium text-[#800000]"
          >
            {showRef ? 'Hide Scan Guide' : 'Show Scan Guide'}
          </button>
          <button
            onClick={() => setShowGrid((v) => !v)}
            className="rounded border border-gray-400 px-3 py-2 text-sm font-medium text-gray-700"
          >
            {showGrid ? 'Hide Grid' : 'Show 10mm Grid'}
          </button>
          <button
            onClick={() => setShowConditions((v) => !v)}
            className="rounded border border-gray-400 px-3 py-2 text-sm font-medium text-gray-700"
          >
            {showConditions ? 'Hide Conditions' : 'Show Conditions'}
          </button>
          <button
            onClick={() => window.print()}
            className="rounded bg-[#800000] px-6 py-2 font-bold text-white shadow hover:bg-[#5a0000]"
          >
            Print All Approved
          </button>
        </div>
      </div>

      {certs.length === 0 ? (
        <div className="max-w-4xl mx-auto rounded border bg-white p-8 text-center print:hidden">
          <p className="text-gray-500">No approved certificates found in the print queue.</p>
        </div>
      ) : (
        <div className="max-w-4xl mx-auto">
          {certs.map((cert) => {
           const validity = getValidityDates(cert);
           return (
            /* A4 Size Canvas: 210mm x 297mm */
            <div 
              key={cert.id} 
              className="relative mx-auto mb-8 h-[297mm] w-[210mm] overflow-hidden border border-gray-300 bg-white shadow-lg print:m-0 print:mb-0 print:border-none print:shadow-none print:break-after-page"
            >
              <style jsx>{`
                @media print {
                  @page { size: A4 portrait; margin: 0; }
                  body { -webkit-print-color-adjust: exact; print-color-adjust: exact; }
                }
              `}</style>

              {showRef && (
                <img
                  src="/images/gazette-ref.jpg"
                  alt="Scanned Gazette Reference"
                  className="pointer-events-none absolute inset-0 h-full w-full object-fill opacity-30 print:hidden"
                />
              )}

              {showGrid && (
                <div
                  className="pointer-events-none absolute inset-0 opacity-30 print:hidden"
                  style={{
                    backgroundImage:
                      'linear-gradient(to right, rgba(128,0,0,0.3) 1px, transparent 1px), linear-gradient(to bottom, rgba(128,0,0,0.3) 1px, transparent 1px)',
                    backgroundSize: '10mm 10mm',
                  }}
                />
              )}
              
              {/* X/Y Calibration using absolute positioning */}
              {/* Certificate ID / Reg No (after "No. CEA D") */}
              <div className="absolute left-[148mm] top-[31mm] font-mono text-xs text-black">
                {cert.registration_no || `CERT-${cert.id}`}
              </div>

              {/* Blank 1a: District (before "දිස්ත්‍රික්කයේ") */}
              <div className="absolute left-[30mm] top-[68mm] font-serif text-sm text-black">
                Ratnapura
              </div>

              {/* Blank 1b: Local Authority / Council (between "දිස්ත්‍රික්කයේ" and "ප්‍රාදේශීය සභා / නගර සභා") */}
              <div className="absolute left-[90mm] top-[68mm] font-serif text-sm text-black">
                Balangoda
              </div>

              {/* Blank 2: Address */}
              <div className="absolute left-[82mm] top-[75mm] font-serif text-sm text-black">
                {cert.address || "ADDRESS NOT SET"}
              </div>

              {/* Blank 3: Business Name (Owner Name) */}
              <div className="absolute left-[40mm] top-[81mm] font-serif text-sm font-bold text-black">
                {cert.business_name || "BUSINESS NAME NOT SET"}
                {cert.owner_name ? ` (${cert.owner_name})` : ""}
              </div>

              {/* Inspection Date / Approval Date (already aligned) */}
              <div className="absolute left-[35mm] top-[262mm] font-serif text-base text-black">
                {validity.start !== 'N/A' ? validity.start : 'N/A'}
              </div>

              {/* Validity Start Date (on "බලපත්‍රය" line) */}
              <div className="absolute left-[129mm] top-[142mm] font-serif text-sm text-black">
                {validity.start}
              </div>

              {/* Validity End Date (on "සිට ... දක්වා වලංගු වේ" line) */}
              <div className="absolute left-[43mm] top-[148mm] font-serif text-sm text-black">
                {validity.end}
              </div>

              {/* Print-only Gazette Conditions (if not pre-printed on stationery) */}
              <div
                style={{ display: showConditions ? 'block' : undefined }}
                className={`${showConditions ? '' : 'hidden '}print:!block absolute left-[18mm] top-[184mm] w-[175mm] font-serif text-[11px] leading-[1.35] text-black`}
              >
                <div className="flex gap-2">
                  <span>01.</span>
                  <div>
                    <div>1.1 මෙම කර්මාන්තයේ ක්‍රියාකාරීත්වය නිසා ජනිත වන ශබ්දය අදාළ ඉඩමේ මායිම් වල දී පෙ.ව. 6.00ත් ප.ව. 6.00ත් අතර සේවා කාලය තුළ ඩෙසිබල් 60 හෝ එයට අඩුවෙන් ද, ප.ව. 6.00ත් පෙ.ව. 6.00ත් අතර සේවා කාලය තුළ ඩෙසිබල් 50 හෝ එයට අඩුවෙන් ද පවත්වාගත යුතුය.</div>
                  </div>
                </div>

                <div className="mt-3 flex gap-2">
                  <span>02.</span>
                  <div>
                    <div>මෙම කර්මාන්තයේ ක්‍රියාකාරීත්වයෙන් සහ සේවක සේවිකාවන්ගේ පරිභෝජනයෙන් ජනිත වන සියලුම ඝන අපද්‍රව්‍ය :- (Solid Waste) :-</div>
                    <div className="mt-1 pl-4">2.1 කිසියම් ජල මාර්ගයකට හෝ ජලාශයකට හෝ ජල මාර්ගයකට/ජලාශයකට එකතුවන ස්ථානයකට බැහැර නොකළ යුතුය.</div>
                    <div className="mt-0.5 pl-4">2.2 කර්මාන්තය පිහිටි භූමියේ විවෘතව ගොඩගසා නොතැබිය යුතුය.</div>
                  </div>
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