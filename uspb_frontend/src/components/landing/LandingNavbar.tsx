"use client";

import Link from "next/link";
import Image from "next/image";
import { dashboardByRole, useAuth } from "@/lib/auth";
import { useLanguage } from "@/lib/i18n";

export function LandingNavbar() {
  const { user, isLoading } = useAuth();
  const { lang, setLang, t } = useLanguage();
  const dashboardHref = user ? dashboardByRole[user.role] : "/login";

  return (
    <header className="bg-[#5a0000] text-white">
      {/* Slim Government Trilingual Utility Strip */}
      <div className="bg-[#430000] border-b border-white/10">
        <div className="max-w-[1180px] mx-auto px-5 py-1 flex items-center justify-end gap-2 font-sans text-[11px] text-[#f0d8d8]">
          <button
            type="button"
            onClick={() => setLang("en")}
            className={`px-1.5 py-0.5 rounded transition-colors ${
              lang === "en"
                ? "text-[#fbbf24] font-semibold underline underline-offset-2"
                : "hover:text-white"
            }`}
          >
            {t.nav.langEn}
          </button>
          <span className="text-white/30">|</span>
          <button
            type="button"
            onClick={() => setLang("si")}
            className={`px-1.5 py-0.5 rounded transition-colors ${
              lang === "si"
                ? "text-[#fbbf24] font-semibold underline underline-offset-2"
                : "hover:text-white"
            }`}
          >
            {t.nav.langSi}
          </button>
          <span className="text-white/30">|</span>
          <button
            type="button"
            disabled
            title={t.nav.tamilSoon}
            aria-label={t.nav.tamilSoon}
            className="px-1.5 py-0.5 text-white/45 cursor-not-allowed"
          >
            {t.nav.langTa}
          </button>
        </div>
      </div>

      <div className="max-w-[1180px] mx-auto px-5 py-[14px] flex items-center justify-between">
        <Link href="/" className="flex items-center gap-[14px] group">
          <div className="relative w-10 h-10 shrink-0">
            <Image
              src="/images/gov_logo.png"
              alt="Government / Council Logo"
              fill
              className="object-contain"
              priority
            />
          </div>
          <div>
            <b className="font-serif text-[15px] leading-tight block group-hover:text-[#fbbf24] transition-colors">
              {t.nav.brandTitle}
            </b>
            <small className="text-[#fbbf24] text-[11px] block">
              {t.nav.brandSub}
            </small>
          </div>
        </Link>

        <nav className="flex items-center gap-[26px] font-serif text-[13px] font-bold">
          <Link href="/" className="hidden md:inline-block hover:text-[#fbbf24] transition-colors">
            {t.nav.home}
          </Link>
          <Link href="/#services" className="hidden md:inline-block hover:text-[#fbbf24] transition-colors">
            {t.nav.services}
          </Link>
          <Link href="/#about" className="hidden md:inline-block hover:text-[#fbbf24] transition-colors">
            {t.nav.about}
          </Link>
          <Link href="/#help" className="hidden md:inline-block hover:text-[#fbbf24] transition-colors">
            {t.nav.contact}
          </Link>

          {!isLoading && user ? (
            <Link
              href={dashboardHref}
              className="btn-hover-fx bg-[#fbbf24] text-[#4a1a00] px-5 py-[10px] rounded font-sans font-bold hover:bg-[#f59e0b] shadow-sm hover:shadow"
            >
              {t.nav.myDashboard}
            </Link>
          ) : (
            <Link
              href="/login"
              className="btn-hover-fx bg-[#fbbf24] text-[#4a1a00] px-6 py-[11px] rounded font-sans font-bold hover:bg-[#f59e0b] shadow-sm hover:shadow"
            >
              {t.nav.login}
            </Link>
          )}
        </nav>
      </div>
    </header>
  );
}
