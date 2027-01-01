"use client";

import { formatGazetteDate } from "@/lib/sinhalaUtils";
import { EnvironmentalCert } from "@/types";

/**
 * Computes a responsive point size for fixed-space overlay lines so long Sinhala
 * business names or addresses fit cleanly without spilling onto pre-printed labels.
 */
export function getAutoFitFontPt(
  text: string,
  basePt: number,
  minPt: number,
  softMaxChars: number
): number {
  const len = text.trim().length;
  if (len <= softMaxChars) return basePt;
  const ratio = softMaxChars / len;
  return Math.max(minPt, Number((basePt * Math.max(ratio, 0.65)).toFixed(2)));
}

export function getDisplayValues(cert: EnvironmentalCert) {
  return {
    business: cert.business_name_si?.trim() || cert.business_name,
    owner: cert.owner_name_si?.trim() || cert.owner_name,
    address: cert.address_si?.trim() || cert.address,
    issued: formatGazetteDate(cert.issued_date),
    expiry: formatGazetteDate(cert.expiry_date),
  };
}

/**
 * Clean, crisp vector A4 replica of the Balangoda Urban Council / CEA Environmental
 * Protection License (1980 Act No. 47, Section 23 "A").
 * - No old filled details, no old signatures, no scan watermarks, and no overlapping ENV-BAL number.
 * - Inline flowing text wraps naturally for long business names and addresses.
 */
export function CleanGazetteCertificate({
  cert,
  showConditions,
}: {
  cert: EnvironmentalCert;
  showConditions: boolean;
}) {
  const { business, owner, address, issued, expiry } = getDisplayValues(cert);
  const partyText = owner ? `${business} (${owner})` : business;

  return (
    <div className="envcert-print-font flex h-full w-full flex-col justify-between bg-white px-[19mm] py-[16mm] text-black">
      <div>
        {/* Top Row: License No box (blank), CEA title spacer, No. CEA D (no ENV-BAL overlay) */}
        <div className="flex items-start justify-between gap-4">
          <div className="border border-neutral-500 px-3 py-1.5 text-[9pt] leading-tight min-w-[54mm]">
            <span className="text-neutral-700">බලපත්‍ර අංකය :- </span>
            <span className="inline-block min-w-[24mm] border-b border-dotted border-neutral-500">&nbsp;</span>
          </div>

          <div className="flex-1 text-center" aria-hidden="true">
            <div className="mx-auto h-[13mm]" />
          </div>

          <div className="text-right min-w-[48mm] pt-1">
            <div className="text-[11pt] font-semibold tracking-wide text-neutral-800">
              No. CEA D{" "}
              <span className="inline-block min-w-[22mm] border-b border-dotted border-neutral-600 align-baseline">
                &nbsp;
              </span>
            </div>
          </div>
        </div>

        {/* Official Title */}
        <div className="mt-[6mm] text-center">
          <h2 className="text-[13.5pt] font-bold leading-snug tracking-normal text-black envcert-print-font">
            1980 අංක 47 දරණ ජාතික පාරිසරික පනත
          </h2>
          <p className="mt-1.5 text-[10.5pt] font-bold leading-snug text-black">
            23 &ldquo;ආ&rdquo; වගන්තිය යටතේ නිකුත් කරන ලද අපද්‍රව්‍ය මෝචනය / බැහැරලීම
            <br />
            සඳහා පාරිසරික ආරක්ෂණ බලපත්‍රය
          </p>
        </div>

        {/* Statutory Body Paragraph with Inline Wrapping Fields */}
        <p className="mt-[10mm] text-justify text-[10pt] leading-[2.05] text-black">
          <span className="inline-block min-w-[28mm] border-b border-dotted border-neutral-700 px-1.5 text-center font-semibold leading-tight">
            රත්නපුර
          </span>{" "}
          දිස්ත්‍රික්කයේ{" "}
          <span className="inline-block min-w-[30mm] border-b border-dotted border-neutral-700 px-1.5 text-center font-semibold leading-tight">
            බළන්ගොඩ
          </span>{" "}
          ප්‍රාදේශීය සභා / නගර සභා / මහ නගර සභා බල ප්‍රදේශය තුළ{" "}
          <span className="border-b border-dotted border-neutral-700 px-1 font-semibold break-words">
            {address}
          </span>{" "}
          පිහිටි{" "}
          <span className="border-b border-dotted border-neutral-700 px-1 font-bold break-words">
            {partyText}
          </span>{" "}
          වෙත අංක 2264/17 හා 2022.01.27 දිනැති ගැසට් නිවේදනය මගින් සංශෝධිත, අංක 1534/18 සහ 2008 පෙබරවාරි මස 01 වැනි දිනැති ගැසට් නිවේදනයේ නියම කර ඇති, 2008 අංක 01 දරණ ජාතික පාරිසරික (ආරක්ෂණ සහ තත්ත්ව) නියෝග, අංක 924/12 හා 1996 මැයි මස 23 වැනි දින දරණ ගැසට් නිවේදනයේ නියමකර ඇති 1996 අංක 01 දරණ ජාතික පාරිසරික (ශබ්ද පාලන) නියෝග සහ අංක 2126/36 හා 2019.06.05 දරණ ගැසට් නිවේදනයේ නියම කර ඇති 2019 අංක 01 දරණ ජාතික පාරිසරික (ස්ථානීය ප්‍රභව විමෝචන පාලන) නියෝග මගින් නියමිත ප්‍රමිති හා උපමාන වලට අනුකූලව, එකී කර්මාන්තයේ / ක්‍රියාමාර්ගයේ / පැවැත්මේ ප්‍රතිඵලයක් වශයෙන් ඇතිවන එකී අපද්‍රව්‍ය මුදාහැරීම / තැන්පත් කිරීම සහ හෝ වායු මෝචනයන් / කම්පනයන් / ශබ්දය පිටකිරීම සඳහා මෙයින් බලය පවරමි / පවරමු.
        </p>

        {/* Validity Clause */}
        <p className="mt-[8mm] text-[10pt] leading-[2] text-black">
          මීට ප්‍රථමයෙන් ප්‍රතික්ෂේප කිරීමක් අත්හිටුවීමක් නොවී නම්, මෙම බලපත්‍රය{" "}
          <span className="inline-block min-w-[28mm] border-b border-dotted border-neutral-700 px-1.5 text-center font-serif text-[10pt] font-semibold tabular-nums leading-tight">
            {issued || "\u00a0"}
          </span>{" "}
          සිට{" "}
          <span className="inline-block min-w-[28mm] border-b border-dotted border-neutral-700 px-1.5 text-center font-serif text-[10pt] font-semibold tabular-nums leading-tight">
            {expiry || "\u00a0"}
          </span>{" "}
          දක්වා වලංගු වේ.
        </p>

        {/* Conditions Intro */}
        <p className="mt-[6mm] text-[9.5pt] leading-[1.7] text-black">
          මෙම බලපත්‍රය පසුපිටෙහි සඳහන් පොදු නියම හා කොන්දේසි වලට සහ විශේෂයෙන් පහත සඳහන් කර ඇති අමතර නියම හා කොන්දේසි වලට යටත් වන්නේය.
        </p>

        {/* Gazette Conditions */}
        {showConditions && (
          <div className="mt-[7mm] space-y-3 text-[9pt] leading-[1.5] text-black">
            <div className="flex gap-2.5">
              <span className="shrink-0 font-semibold">01.</span>
              <div>
                1.1 මෙම කර්මාන්තයේ ක්‍රියාකාරීත්වය නිසා ජනිත වන ශබ්දය අදාළ ඉඩමේ මායිම් වල දී පෙ.ව. 6.00ත් ප.ව. 6.00ත් අතර සේවා කාලය තුළ ඩෙසිබල් 60 හෝ එයට අඩුවෙන් ද, ප.ව. 6.00ත් පෙ.ව. 6.00ත් අතර සේවා කාලය තුළ ඩෙසිබල් 50 හෝ එයට අඩුවෙන් ද පවත්වාගත යුතුය.
              </div>
            </div>

            <div className="flex gap-2.5">
              <span className="shrink-0 font-semibold">02.</span>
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
              <div className="flex gap-2.5">
                <span className="shrink-0 font-semibold">03.</span>
                <div className="whitespace-pre-line break-words">
                  {cert.special_conditions_si.trim()}
                </div>
              </div>
            )}
          </div>
        )}
      </div>

      {/* Bottom Date & Signature Block */}
      <div className="mt-[10mm] flex items-end justify-between gap-8 pt-[6mm]">
        <div className="text-[10pt] text-black">
          <span>දිනය : </span>
          <span className="inline-block min-w-[30mm] border-b border-dotted border-neutral-700 px-1.5 text-center font-serif text-[10pt] font-semibold tabular-nums leading-tight">
            {issued || "\u00a0"}
          </span>
        </div>

        <div className="w-[72mm] text-center text-[9.5pt] leading-snug text-black">
          <div className="mb-1.5 border-b border-dotted border-neutral-700 h-[10mm]" />
          <p className="font-semibold">සභාපති / අධ්‍යක්ෂ ජනරාල් / බලයලත් නිලධාරි,</p>
          <p>මධ්‍යම පරිසර අධිකාරිය</p>
        </div>
      </div>
    </div>
  );
}
