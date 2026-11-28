"use client";

import Link from "next/link";
import { useLanguage } from "@/lib/i18n";

export function SupportSection() {
  const { t } = useLanguage();

  return (
    <section className="bg-[#f6f0ef] py-[50px]" id="help">
      <div className="max-w-[1180px] mx-auto px-5 grid grid-cols-1 lg:grid-cols-[1.2fr_1fr] gap-[30px]">
        <div>
          <div className="text-[11px] font-bold tracking-[0.08em] uppercase text-[#5a0000] mb-[6px]">
            {t.support.eyebrow}
          </div>
          <h2 className="font-serif text-[#5a0000] text-[24px] mb-[14px]">
            {t.support.heading}
          </h2>
          <p className="text-[13px] text-[#4a4a4a]">{t.support.subtitle}</p>

          <div className="grid grid-cols-1 sm:grid-cols-2 gap-[14px] mt-[22px]">
            <div className="card-hover-fx bg-white p-[14px_16px] rounded text-[10.5px] text-[#7a5a58] border border-[#f0e6e5]">
              <b className="block font-serif text-[#5a0000] text-[11px] mb-[3px]">
                {t.support.hqTitle}
              </b>
              Health Division, Balangoda Urban Council, Barnes Ratwatte Mawatha, Balangoda 70190
            </div>

            <div className="card-hover-fx bg-white p-[14px_16px] rounded text-[10.5px] text-[#7a5a58] border border-[#f0e6e5]">
              <b className="block font-serif text-[#5a0000] text-[11px] mb-[3px]">
                {t.support.telTitle}
              </b>
              +94 (0) 45 228 7275 / Ext 14
              <br />
              +94 (0) 45 228 7322
            </div>

            <div className="card-hover-fx bg-white p-[14px_16px] rounded text-[10.5px] text-[#7a5a58] border border-[#f0e6e5]">
              <b className="block font-serif text-[#5a0000] text-[11px] mb-[3px]">
                {t.support.emailTitle}
              </b>
              health@balangodauc.gov.lk
              <br />
              support@balangodauc.gov.lk
            </div>

            <div className="card-hover-fx bg-white p-[14px_16px] rounded text-[10.5px] text-[#7a5a58] border border-[#f0e6e5]">
              <b className="block font-serif text-[#5a0000] text-[11px] mb-[3px]">
                {t.support.hoursTitle}
              </b>
              {t.support.hoursText}
            </div>
          </div>
        </div>

        <div className="card-hover-fx bg-white border-t-4 border-[#800000] rounded-[6px] p-[22px] shadow-[0_4px_14px_rgba(0,0,0,0.08)]">
          <span className="inline-block bg-[#eee] text-[#555] font-serif text-[9px] font-bold py-1 px-[10px] rounded-[3px]">
            {t.support.cardBadge}
          </span>
          <h3 className="font-serif text-[17px] text-[#5a0000] mt-[18px] mb-3">
            {t.support.cardTitle}
          </h3>
          <p className="text-[11px] text-[#4a4a4a] mb-[14px]">{t.support.cardDesc}</p>

          <div className="bg-[#f6eeed] p-[10px_12px] text-[10.5px] mb-[18px] text-[#7a5a58] rounded">
            <div className="flex justify-between py-[3px]">
              <span>{t.support.metric1}</span>
              <b className="text-[#2e7d32]">{t.support.metric1Val}</b>
            </div>
            <div className="flex justify-between py-[3px]">
              <span>{t.support.metric2}</span>
              <b className="text-[#2e7d32]">{t.support.metric2Val}</b>
            </div>
          </div>

          <Link
            href="tel:+94452287275"
            className="btn-hover-fx block text-center rounded-[3px] text-[13px] font-semibold bg-[#800000] text-white py-3 mb-[10px] hover:bg-[#5a0000] shadow-xs hover:shadow"
          >
            &#9743; {t.support.callBtn}
          </Link>
          <Link
            href="/faq"
            className="btn-hover-fx block text-center rounded-[3px] text-[10.5px] font-semibold bg-[#eee] text-[#444] py-3 hover:bg-[#ddd]"
          >
            {t.support.faqBtn}
          </Link>
        </div>
      </div>
    </section>
  );
}
