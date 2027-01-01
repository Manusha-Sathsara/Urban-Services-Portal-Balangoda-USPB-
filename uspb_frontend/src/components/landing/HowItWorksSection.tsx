"use client";

import { useLanguage } from "@/lib/i18n";

export function HowItWorksSection() {
  const { t } = useLanguage();

  return (
    <section className="py-[50px] pb-10">
      <div className="max-w-[1180px] mx-auto px-5 text-center">
        <div className="text-[11px] font-bold tracking-[0.08em] uppercase text-[#5a0000] mb-[6px]">
          {t.how.eyebrow}
        </div>
        <h2 className="font-serif text-[#5a0000] text-[22px] mb-2">
          {t.how.heading}
        </h2>
        <p className="text-[13px] text-[#4a4a4a] max-w-[520px] mx-auto mb-9">
          {t.how.subtitle}
        </p>

        <div className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 gap-6 text-left">
          <div className="card-hover-fx bg-[#f0e0df] rounded-lg p-[28px_18px_22px] border border-[#ead5d3]">
            <div className="flex justify-between items-center mb-[18px] text-[10px] text-[#8a6e6c]">
              <span className="w-9 h-9 rounded-lg bg-[#800000] text-white font-serif grid place-items-center font-bold text-sm">
                1
              </span>
              <span>{t.how.s1Phase}</span>
            </div>
            <h3 className="font-serif text-[15px] text-[#5a0000] mb-[10px]">
              {t.how.s1Title}
            </h3>
            <p className="text-[11.5px] text-[#8a5a58] mb-[14px]">{t.how.s1Desc}</p>
            <small className="text-[10px] font-bold text-[#5a0000] block">
              &#127380; {t.how.s1Tag}
            </small>
          </div>

          <div className="card-hover-fx bg-[#dcc7c5] rounded-lg p-[28px_18px_22px] border border-[#ead5d3]">
            <div className="flex justify-between items-center mb-[18px] text-[10px] text-[#8a6e6c]">
              <span className="w-9 h-9 rounded-lg bg-[#800000] text-white font-serif grid place-items-center font-bold text-sm">
                2
              </span>
              <span>{t.how.s2Phase}</span>
            </div>
            <h3 className="font-serif text-[15px] text-[#5a0000] mb-[10px]">
              {t.how.s2Title}
            </h3>
            <p className="text-[11.5px] text-[#8a5a58] mb-[14px]">{t.how.s2Desc}</p>
            <small className="text-[10px] font-bold text-[#5a0000] block">
              &#9881; {t.how.s2Tag}
            </small>
          </div>

          <div className="card-hover-fx bg-[#dcc7c5] rounded-lg p-[28px_18px_22px] border border-[#ead5d3]">
            <div className="flex justify-between items-center mb-[18px] text-[10px] text-[#8a6e6c]">
              <span className="w-9 h-9 rounded-lg bg-[#800000] text-white font-serif grid place-items-center font-bold text-sm">
                3
              </span>
              <span>{t.how.s3Phase}</span>
            </div>
            <h3 className="font-serif text-[15px] text-[#5a0000] mb-[10px]">
              {t.how.s3Title}
            </h3>
            <p className="text-[11.5px] text-[#8a5a58] mb-[14px]">{t.how.s3Desc}</p>
            <small className="text-[10px] font-bold text-[#5a0000] block">
              &#9638; {t.how.s3Tag}
            </small>
          </div>
        </div>
      </div>
    </section>
  );
}
