"use client";

import Link from "next/link";
import { useLanguage } from "@/lib/i18n";

export function UserRolesSection() {
  const { t } = useLanguage();

  return (
    <section className="bg-[#faf4f3] py-[50px]">
      <div className="max-w-[1180px] mx-auto px-5">
        <div className="text-[11px] font-bold tracking-[0.08em] uppercase text-[#5a0000] mb-[6px]">
          {t.roles.eyebrow}
        </div>
        <h2 className="font-serif text-[#5a0000] text-[22px] mb-2">{t.roles.heading}</h2>
        <p className="text-[13px] text-[#4a4a4a] max-w-[520px] mb-9">
          {t.roles.subtitle}
        </p>

        <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-6">
          <div className="card-hover-fx bg-white rounded-lg p-[28px_18px_22px] shadow-[0_2px_10px_rgba(90,0,0,0.1)] border border-[#f0e6e5]">
            <div className="w-[42px] h-[42px] rounded-lg bg-[#f0e0df] text-[#5a0000] grid place-items-center text-[18px] mb-[22px]">
              &#10010;
            </div>
            <h3 className="font-serif text-[15px] text-[#5a0000] mb-[10px]">{t.roles.r1Title}</h3>
            <p className="text-[11.5px] text-[#8a5a58] mb-[14px]">{t.roles.r1Desc}</p>
            <span className="inline-block bg-[#f8e9e8] text-[#5a0000] font-serif text-[9px] font-bold py-1 px-[10px] rounded-[3px]">
              {t.roles.r1Tag}
            </span>
          </div>

          <div className="card-hover-fx bg-white rounded-lg p-[28px_18px_22px] shadow-[0_2px_10px_rgba(90,0,0,0.1)] border border-[#f0e6e5]">
            <div className="w-[42px] h-[42px] rounded-lg bg-[#f0e0df] text-[#5a0000] grid place-items-center text-[18px] mb-[22px]">
              &#9745;
            </div>
            <h3 className="font-serif text-[15px] text-[#5a0000] mb-[10px]">{t.roles.r2Title}</h3>
            <p className="text-[11.5px] text-[#8a5a58] mb-[14px]">{t.roles.r2Desc}</p>
            <span className="inline-block bg-[#f8e9e8] text-[#5a0000] font-serif text-[9px] font-bold py-1 px-[10px] rounded-[3px]">
              {t.roles.r2Tag}
            </span>
          </div>

          <div className="card-hover-fx bg-white rounded-lg p-[28px_18px_22px] shadow-[0_2px_10px_rgba(90,0,0,0.1)] border border-[#f0e6e5]">
            <div className="w-[42px] h-[42px] rounded-lg bg-[#f0e0df] text-[#5a0000] grid place-items-center text-[18px] mb-[22px]">
              &#128100;
            </div>
            <h3 className="font-serif text-[15px] text-[#5a0000] mb-[10px]">{t.roles.r3Title}</h3>
            <p className="text-[11.5px] text-[#8a5a58] mb-[14px]">{t.roles.r3Desc}</p>
            <span className="inline-block bg-[#f8e9e8] text-[#5a0000] font-serif text-[9px] font-bold py-1 px-[10px] rounded-[3px]">
              {t.roles.r3Tag}
            </span>
          </div>

          <div className="card-hover-fx bg-white rounded-lg p-[28px_18px_22px] shadow-[0_2px_10px_rgba(90,0,0,0.1)] border border-[#f0e6e5]">
            <div className="w-[42px] h-[42px] rounded-lg bg-[#f0e0df] text-[#5a0000] grid place-items-center text-[18px] mb-[22px]">
              &#9881;
            </div>
            <h3 className="font-serif text-[15px] text-[#5a0000] mb-[10px]">{t.roles.r4Title}</h3>
            <p className="text-[11.5px] text-[#8a5a58] mb-[14px]">{t.roles.r4Desc}</p>
            <span className="inline-block bg-[#f8e9e8] text-[#5a0000] font-serif text-[9px] font-bold py-1 px-[10px] rounded-[3px]">
              {t.roles.r4Tag}
            </span>
          </div>
        </div>

        <div className="bg-white rounded-[6px] py-[14px] px-[18px] flex flex-wrap justify-between items-center gap-3 text-[11px] mt-7 border border-[#f0e6e5]">
          <span>&#128737; {t.roles.securityNote}</span>
          <Link href="/login" className="text-[#5a0000] font-serif font-bold hover:underline">
            {t.roles.loginLink}
          </Link>
        </div>
      </div>
    </section>
  );
}
