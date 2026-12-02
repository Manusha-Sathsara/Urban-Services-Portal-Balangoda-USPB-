import Link from "next/link";
import { LandingNavbar } from "@/components/landing/LandingNavbar";
import { LandingFooter } from "@/components/landing/LandingFooter";

interface PublicPageShellProps {
  badge: string;
  title: string;
  subtitle: string;
  lastUpdated?: string;
  children: React.ReactNode;
}

export function PublicPageShell({
  badge,
  title,
  subtitle,
  lastUpdated,
  children,
}: PublicPageShellProps) {
  return (
    <div className="landing-serif min-h-screen flex flex-col bg-[#fcf8f7] text-[#4a4a4a]">
      <LandingNavbar />

      <section className="bg-[#5a0000] text-white border-t border-white/10 py-10">
        <div className="max-w-[1180px] mx-auto px-5">
          <div className="flex items-center gap-2 text-[11px] font-sans text-[#f0d8d8] mb-3">
            <Link href="/" className="hover:text-[#fbbf24] transition-colors">
              Home
            </Link>
            <span>/</span>
            <span className="text-[#fbbf24] font-semibold">{badge}</span>
          </div>
          <h1 className="font-serif text-[28px] sm:text-[34px] font-bold text-white leading-tight">
            {title}
          </h1>
          <p className="mt-2 max-w-2xl font-sans text-[13.5px] text-[#f3e5e5] leading-relaxed">
            {subtitle}
          </p>
          {lastUpdated && (
            <p className="mt-3 font-sans text-[11px] text-[#fbbf24]">
              Last Updated: {lastUpdated}
            </p>
          )}
        </div>
      </section>

      <main className="flex-1 py-10">
        <div className="max-w-[1180px] mx-auto px-5">
          <div className="bg-white border border-[#f0e6e5] rounded-lg p-6 sm:p-10 shadow-[0_2px_10px_rgba(90,0,0,0.06)] font-sans text-[13.5px] leading-relaxed text-[#4a4a4a] space-y-8">
            {children}
          </div>
        </div>
      </main>

      <LandingFooter />
    </div>
  );
}
