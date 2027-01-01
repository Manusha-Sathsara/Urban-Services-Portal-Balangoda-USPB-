/**
 * Non-blocking Sinhala Unicode helpers for Environmental Certificate print inputs.
 * Preserves U+200D (Zero-Width Joiner) required for rakaranshaya and yansaya conjuncts.
 */

export interface EnvCertCategoryPreset {
  en: string;
  si: string;
}

export const ENV_CERT_CATEGORIES: EnvCertCategoryPreset[] = [
  { en: "Printing Services", si: "මුද්‍රණ කටයුතු" },
  { en: "Food Production / Bakery", si: "ආහාර නිෂ්පාදන / බේකරි" },
  { en: "Restaurant / Hotel / Catering", si: "ආපනශාලා / හෝටල් / ආහාර සැපයුම්" },
  { en: "Vehicle Service Station", si: "වාහන සේවා මධ්‍යස්ථානය" },
  { en: "Tea Processing / Manufacturing", si: "තේ සැකසුම් කර්මාන්තය" },
  { en: "Rice Mill / Flour Mill", si: "සහල් මෝල / පිටි මෝල" },
  { en: "Timber / Carpentry Workshop", si: "ලී මෝල / වඩු වැඩමුළුව" },
  { en: "Metal / Welding Workshop", si: "ලෝහ / වෙල්ඩින් වැඩමුළුව" },
  { en: "Salon / Beauty Parlour", si: "සැලූන් / රූපලාවන්‍යාගාර" },
  { en: "Medical Clinic / Laboratory", si: "වෛද්‍ය සායනය / රසායනාගාරය" },
  { en: "Light Manufacturing", si: "සැහැල්ලු නිෂ්පාදන කටයුතු" },
  { en: "Warehouse / Storage Facility", si: "ගබඩා පහසුකම්" },
];

export const BALANGODA_WARDS: string[] = [
  "Ward 01 - Balangoda Town",
  "Ward 02 - Kirimetitenna",
  "Ward 03 - Pettigala",
  "Ward 04 - Meddekanda",
  "Ward 05 - Thumbagoda",
  "Ward 06 - Olugantota",
  "Ward 07 - Barnes Ratwatte Mawatha",
  "Ward 08 - Massenna",
  "Ward 09 - Kaltota Road",
  "Ward 10 - Weligepola Road",
];

// Common broken Sinhala words/clusters where copy-paste or legacy IMEs drop U+200D (ZWJ).
const BROKEN_ZWJ_PATTERNS: Array<{ broken: string; fixed: string; label: string }> = [
  { broken: "මිශ්ර", fixed: "මිශ්‍ර", label: "මිශ්ර → මිශ්‍ර" },
  { broken: "මුද්රණ", fixed: "මුද්‍රණ", label: "මුද්රණ → මුද්‍රණ" },
  { broken: "රූපලාවන්යාගාර", fixed: "රූපලාවන්‍යාගාර", label: "රූපලාවන්යාගාර → රූපලාවන්‍යාගාර" },
  { broken: "සාමාන්ය", fixed: "සාමාන්‍ය", label: "සාමාන්ය → සාමාන්‍ය" },
  { broken: "ව්යාපාර", fixed: "ව්‍යාපාර", label: "ව්යාපාර → ව්‍යාපාර" },
  { broken: "ද්රව්ය", fixed: "ද්‍රව්‍ය", label: "ද්රව්ය → ද්‍රව්‍ය" },
  { broken: "වෛද්ය", fixed: "වෛද්‍ය", label: "වෛද්ය → වෛද්‍ය" },
  { broken: "මධ්යස්ථානය", fixed: "මධ්‍යස්ථානය", label: "මධ්යස්ථානය → මධ්‍යස්ථානය" },
  { broken: "ශ්රී", fixed: "ශ්‍රී", label: "ශ්රී → ශ්‍රී" },
  { broken: "ප්රධාන", fixed: "ප්‍රධාන", label: "ප්රධාන → ප්‍රධාන" },
  { broken: "ක්ර", fixed: "ක්‍ර", label: "ක්ර → ක්‍ර" },
  { broken: "ප්ර", fixed: "ප්‍ර", label: "ප්ර → ප්‍ර" },
  { broken: "ත්ර", fixed: "ත්‍ර", label: "ත්ර → ත්‍ර" },
  { broken: "ද්ර", fixed: "ද්‍ර", label: "ද්ර → ද්‍ර" },
  { broken: "ග්ර", fixed: "ග්‍ර", label: "ග්ර → ග්‍ර" },
  { broken: "බ්ර", fixed: "බ්‍ර", label: "බ්ර → බ්‍ර" },
  { broken: "ශ්ර", fixed: "ශ්‍ර", label: "ශ්ර → ශ්‍ර" },
  { broken: "ස්ර", fixed: "ස්‍ර", label: "ස්ර → ස්‍ර" },
  { broken: "ව්ය", fixed: "ව්‍ය", label: "ව්ය → ව්‍ය" },
  { broken: "න්ය", fixed: "න්‍ය", label: "න්ය → න්‍ය" },
  { broken: "ධ්ය", fixed: "ධ්‍ය", label: "ධ්ය → ධ්‍ය" },
  { broken: "ද්ය", fixed: "ද්‍ය", label: "ද්ය → ද්‍ය" },
].filter((p) => p.broken !== p.fixed);

export function detectBrokenSinhalaZwj(text: string): {
  hasIssue: boolean;
  fixed: string;
  labels: string[];
} {
  if (!text) return { hasIssue: false, fixed: text, labels: [] };
  let fixed = text;
  const labels: string[] = [];
  for (const rule of BROKEN_ZWJ_PATTERNS) {
    if (fixed.includes(rule.broken)) {
      fixed = fixed.split(rule.broken).join(rule.fixed);
      labels.push(rule.label);
    }
  }
  return { hasIssue: fixed !== text, fixed, labels };
}

export function hasSinhalaCharacters(text?: string | null): boolean {
  if (!text) return false;
  return /[\u0D80-\u0DFF]/.test(text);
}

export function isMissingSinhalaPrintFields(cert: {
  business_name_si?: string | null;
  owner_name_si?: string | null;
  address_si?: string | null;
}): boolean {
  return (
    !cert.business_name_si?.trim() ||
    !cert.owner_name_si?.trim() ||
    !cert.address_si?.trim()
  );
}

export function maskNicForList(nic?: string | null): string {
  if (!nic) return "—";
  const t = nic.trim();
  if (t.length <= 5) return t;
  return `••••••${t.slice(-4)}`;
}

export function formatGazetteDate(iso?: string | null): string {
  if (!iso) return "";
  const match = /^(\d{4})-(\d{2})-(\d{2})/.exec(iso.trim());
  if (!match) return "";
  return `${match[1]}.${match[2]}.${match[3]}`;
}
