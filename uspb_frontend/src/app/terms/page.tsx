import type { Metadata } from "next";
import { PublicPageShell } from "@/components/landing/PublicPageShell";

export const metadata: Metadata = {
  title: "Terms of Public Service | Balangoda Urban Council Health Division",
  description:
    "Terms governing use of the Balangoda Urban Council Health Division Information Management System.",
};

export default function TermsOfServicePage() {
  return (
    <PublicPageShell
      badge="Terms of Public Service"
      title="Terms of Public Service"
      subtitle="Conditions governing public access, authorized staff usage, fee schedules, and municipal record accuracy on the Balangoda Urban Council portal."
      lastUpdated="November 28, 2026"
    >
      <section>
        <h2 className="font-serif text-lg font-bold text-[#5a0000] mb-2">
          1. Authorized Portal Access
        </h2>
        <p>
          Public informational pages are open to all residents, ratepayers, and school communities. Internal operational dashboards (Garbage Fee Billing, Environmental Certificates, School Waste Rewards, and System Administration) are restricted to authorized Balangoda Urban Council officers and designated school teachers. Sharing login credentials or attempting unauthorized access is prohibited and logged for administrative action.
        </p>
      </section>

      <section>
        <h2 className="font-serif text-lg font-bold text-[#5a0000] mb-2">
          2. Accuracy of Submissions &amp; Official Rates
        </h2>
        <ul className="list-disc pl-6 space-y-1.5">
          <li>
            Commercial garbage collection fees and environmental certificate fees follow official Balangoda Urban Council schedules and approved annual budgets.
          </li>
          <li>
            School Waste Rewards (3R Sampath Kendraya) points are calculated strictly from verified recyclable material weights using Council-approved category rates. Cash redemptions are issued in blocks of 1,000 points (Rs. 1,000 per block) with remaining points preserved in the student&apos;s balance.
          </li>
        </ul>
      </section>

      <section>
        <h2 className="font-serif text-lg font-bold text-[#5a0000] mb-2">
          3. Service Availability &amp; Maintenance
        </h2>
        <p>
          While the Council strives to keep digital services available 24/7, scheduled maintenance or network interruptions may temporarily affect online access. Urgent municipal health inquiries, fee payments, or certificate renewals can always be completed in person at the Balangoda Urban Council Health Division counter during weekday working hours.
        </p>
      </section>

      <section>
        <h2 className="font-serif text-lg font-bold text-[#5a0000] mb-2">
          4. Governing Law
        </h2>
        <p>
          Use of this portal is governed by the laws of the Democratic Socialist Republic of Sri Lanka and applicable by-laws of the Balangoda Urban Council.
        </p>
      </section>
    </PublicPageShell>
  );
}
