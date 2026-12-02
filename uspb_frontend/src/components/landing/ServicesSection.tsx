"use client";

import Link from "next/link";
import { useLanguage } from "@/lib/i18n";

export function ServicesSection() {
  const { t } = useLanguage();

  return (
    <section id="services" className="py-[50px]">
      <div className="max-w-[1180px] mx-auto px-5">
        <h2 className="font-serif text-[#5a0000] text-[22px] mb-2">{t.services.heading}</h2>
        <p className="text-[13px] text-[#4a4a4a] max-w-[520px] mb-9">
          {t.services.subtitle}
        </p>

        <div className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 gap-6">
          {/* Service 1: Garbage Collection */}
          <div className="card-hover-fx bg-white rounded-lg p-[28px_18px_22px] shadow-[0_2px_10px_rgba(90,0,0,0.1)] border border-[#f0e6e5] relative flex flex-col h-full">
            <div className="w-[42px] h-[42px] rounded-lg bg-[#f0e0df] text-[#5a0000] grid place-items-center text-[18px] mb-[22px]">
              &#128202;
            </div>
            <h3 className="font-serif text-[15px] text-[#5a0000] mb-[10px] min-h-[44px]">
              {t.services.s1Title}
            </h3>
            <p className="text-[11.5px] text-[#8a5a58] mb-[14px] min-h-[36px]">
              {t.services.s1Desc}
            </p>
            <ul className="list-none mb-6 flex-1 space-y-2">
              <li className="text-[11px] flex items-center gap-2">
                <span className="w-[13px] h-[13px] rounded-full border-[1.5px] border-[#800000] text-[#800000] text-[8px] flex items-center justify-center shrink-0">
                  ✓
                </span>
                {t.services.s1B1}
              </li>
              <li className="text-[11px] flex items-center gap-2">
                <span className="w-[13px] h-[13px] rounded-full border-[1.5px] border-[#800000] text-[#800000] text-[8px] flex items-center justify-center shrink-0">
                  ✓
                </span>
                {t.services.s1B2}
              </li>
              <li className="text-[11px] flex items-center gap-2">
                <span className="w-[13px] h-[13px] rounded-full border-[1.5px] border-[#800000] text-[#800000] text-[8px] flex items-center justify-center shrink-0">
                  ✓
                </span>
                {t.services.s1B3}
              </li>
            </ul>
            <Link
              href="/garbage-fees/dashboard"
              className="btn-hover-fx block text-center rounded-[2px] text-[11px] font-semibold bg-[#800000] text-white py-2 hover:bg-[#5a0000] mt-auto shadow-xs hover:shadow"
            >
              {t.services.exploreCta}
            </Link>
          </div>

          {/* Service 2: Environmental Certificate */}
          <div className="card-hover-fx bg-white rounded-lg p-[28px_18px_22px] shadow-[0_2px_10px_rgba(90,0,0,0.1)] border border-[#f0e6e5] relative flex flex-col h-full">
            <span className="absolute top-[14px] right-0 bg-[#fbbf24] text-[#5a3a00] text-[9px] font-bold py-[3px] px-[10px] rounded-l-[3px]">
              {t.services.s2Badge}
            </span>
            <div className="w-[42px] h-[42px] rounded-lg bg-[#f0e0df] text-[#5a0000] grid place-items-center text-[18px] mb-[22px]">
              &#128737;
            </div>
            <h3 className="font-serif text-[15px] text-[#5a0000] mb-[10px] min-h-[44px]">
              {t.services.s2Title}
            </h3>
            <p className="text-[11.5px] text-[#8a5a58] mb-[14px] min-h-[36px]">
              {t.services.s2Desc}
            </p>
            <ul className="list-none mb-6 flex-1 space-y-2">
              <li className="text-[11px] flex items-center gap-2">
                <span className="w-[13px] h-[13px] rounded-full border-[1.5px] border-[#800000] text-[#800000] text-[8px] flex items-center justify-center shrink-0">
                  ✓
                </span>
                {t.services.s2B1}
              </li>
              <li className="text-[11px] flex items-center gap-2">
                <span className="w-[13px] h-[13px] rounded-full border-[1.5px] border-[#800000] text-[#800000] text-[8px] flex items-center justify-center shrink-0">
                  ✓
                </span>
                {t.services.s2B2}
              </li>
              <li className="text-[11px] flex items-center gap-2">
                <span className="w-[13px] h-[13px] rounded-full border-[1.5px] border-[#800000] text-[#800000] text-[8px] flex items-center justify-center shrink-0">
                  ✓
                </span>
                {t.services.s2B3}
              </li>
            </ul>
            <Link
              href="/environmental"
              className="btn-hover-fx block text-center rounded-[2px] text-[11px] font-semibold bg-[#800000] text-white py-2 hover:bg-[#5a0000] mt-auto shadow-xs hover:shadow"
            >
              {t.services.exploreCta}
            </Link>
          </div>

          {/* Service 3: School Waste & Rewards */}
          <div className="card-hover-fx bg-white rounded-lg p-[28px_18px_22px] shadow-[0_2px_10px_rgba(90,0,0,0.1)] border border-[#f0e6e5] relative flex flex-col h-full">
            <span className="absolute top-[14px] right-0 bg-[#fde8c8] text-[#5a3a00] text-[9px] font-bold py-[3px] px-[10px] rounded-l-[3px]">
              {t.services.s3Badge}
            </span>
            <div className="w-[42px] h-[42px] rounded-lg bg-[#f0e0df] text-[#5a0000] grid place-items-center text-[18px] mb-[22px]">
              &#127891;
            </div>
            <h3 className="font-serif text-[15px] text-[#5a0000] mb-[10px] min-h-[44px]">
              {t.services.s3Title}
            </h3>
            <p className="text-[11.5px] text-[#8a5a58] mb-[14px] min-h-[36px]">
              {t.services.s3Desc}
            </p>
            <ul className="list-none mb-6 flex-1 space-y-2">
              <li className="text-[11px] flex items-center gap-2">
                <span className="w-[13px] h-[13px] rounded-full border-[1.5px] border-[#800000] text-[#800000] text-[8px] flex items-center justify-center shrink-0">
                  ✓
                </span>
                {t.services.s3B1}
              </li>
              <li className="text-[11px] flex items-center gap-2">
                <span className="w-[13px] h-[13px] rounded-full border-[1.5px] border-[#800000] text-[#800000] text-[8px] flex items-center justify-center shrink-0">
                  ✓
                </span>
                {t.services.s3B2}
              </li>
              <li className="text-[11px] flex items-center gap-2">
                <span className="w-[13px] h-[13px] rounded-full border-[1.5px] border-[#800000] text-[#800000] text-[8px] flex items-center justify-center shrink-0">
                  ✓
                </span>
                {t.services.s3B3}
              </li>
            </ul>
            <Link
              href="/schools"
              className="btn-hover-fx block text-center rounded-[2px] text-[11px] font-semibold bg-[#800000] text-white py-2 hover:bg-[#5a0000] mt-auto shadow-xs hover:shadow"
            >
              {t.services.exploreCta}
            </Link>
          </div>
        </div>
      </div>
    </section>
  );
}
