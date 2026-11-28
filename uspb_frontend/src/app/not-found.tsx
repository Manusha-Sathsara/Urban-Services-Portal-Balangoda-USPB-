"use client";

import Link from "next/link";
import { LandingNavbar } from "@/components/landing/LandingNavbar";
import { LandingFooter } from "@/components/landing/LandingFooter";
import { dashboardByRole, useAuth } from "@/lib/auth";

export default function NotFound() {
  const { user } = useAuth();
  const dashboardHref = user ? dashboardByRole[user.role] : "/login";

  return (
    <div className="landing-serif min-h-screen flex flex-col bg-[#fcf8f7] text-[#4a4a4a]">
      <LandingNavbar />

      <main className="flex-1 flex items-center justify-center px-5 py-16">
        <div className="w-full max-w-xl rounded-xl border border-[#f0e6e5] bg-white p-8 sm:p-10 text-center shadow-[0_4px_18px_rgba(90,0,0,0.08)]">
          <span className="inline-block rounded bg-[#f0e0df] px-3 py-1 font-sans text-[11px] font-bold uppercase tracking-[0.08em] text-[#800000]">
            Error 404 &bull; Page Not Found
          </span>

          <h1 className="mt-4 font-serif text-3xl sm:text-4xl font-bold text-[#5a0000]">
            Requested Resource Unavailable
          </h1>

          <p className="mt-3 font-sans text-sm text-[#5a413d] leading-relaxed">
            The municipal service page or document you are looking for may have been moved,
            renamed, or is no longer active on the Balangoda Urban Council Health Division Portal.
          </p>

          <div className="mt-7 flex flex-wrap justify-center gap-3 font-sans">
            <Link
              href="/"
              className="btn-hover-fx rounded-lg bg-[#800000] px-5 py-2.5 text-sm font-semibold text-white hover:bg-[#5a0000]"
            >
              Return to Public Portal
            </Link>
            <Link
              href={dashboardHref}
              className="btn-hover-fx rounded-lg border border-[#dcc6c4] bg-[#fcf8f7] px-5 py-2.5 text-sm font-semibold text-[#5a0000] hover:bg-[#f0e0df]"
            >
              {user ? "Go to My Dashboard" : "Staff & Teacher Login"}
            </Link>
          </div>

          <div className="mt-8 border-t border-[#f0e6e5] pt-5 font-sans text-xs text-[#7a5a58]">
            <p className="font-semibold text-[#5a0000] mb-2">Helpful Public Links</p>
            <div className="flex flex-wrap justify-center gap-x-5 gap-y-2">
              <Link href="/faq" className="hover:text-[#800000] underline-offset-2 hover:underline">
                Ratepayer FAQ
              </Link>
              <Link href="/rti" className="hover:text-[#800000] underline-offset-2 hover:underline">
                RTI &amp; Citizen Charter
              </Link>
              <Link href="/privacy-policy" className="hover:text-[#800000] underline-offset-2 hover:underline">
                Privacy Policy
              </Link>
              <Link href="/#help" className="hover:text-[#800000] underline-offset-2 hover:underline">
                Health Division Helpdesk
              </Link>
            </div>
          </div>
        </div>
      </main>

      <LandingFooter />
    </div>
  );
}
