import type { Metadata } from "next";
import { PublicPageShell } from "@/components/landing/PublicPageShell";

export const metadata: Metadata = {
  title: "Privacy Policy | Balangoda Urban Council Health Division",
  description:
    "How Balangoda Urban Council collects, stores, and protects municipal ratepayer, business, and school participant records.",
};

export default function PrivacyPolicyPage() {
  return (
    <PublicPageShell
      badge="Privacy Policy"
      title="Municipal Data Privacy & Protection Policy"
      subtitle="Balangoda Urban Council Health Division handles citizen, commercial ratepayer, and school participant information strictly for statutory municipal service delivery."
      lastUpdated="November 28, 2026"
    >
      <section>
        <h2 className="font-serif text-lg font-bold text-[#5a0000] mb-2">
          1. Information Collected
        </h2>
        <p>
          Depending on the municipal service used, the Health Division Information Management System (USPB) records:
        </p>
        <ul className="list-disc pl-6 mt-2 space-y-1.5">
          <li>
            <strong>Commercial Garbage Fee Management:</strong> Business name, proprietor contact details, assessment ward, collection tier, and fee payment receipts.
          </li>
          <li>
            <strong>Environmental Protection Certificates:</strong> Facility details, Public Health Inspector (PHI) inspection notes, compliance findings, and certificate validity dates.
          </li>
          <li>
            <strong>School Waste Rewards (3R Sampath Kendraya):</strong> School registration, class/grade assignment, student admission number and name, waste weight records, reward points, and cash redemption receipts.
          </li>
          <li>
            <strong>Authorized Staff &amp; Teacher Accounts:</strong> Official username, full name, role assignment, contact details, and immutable security audit logs.
          </li>
        </ul>
      </section>

      <section>
        <h2 className="font-serif text-lg font-bold text-[#5a0000] mb-2">
          2. Purpose &amp; Legal Basis
        </h2>
        <p>
          Personal and business records are processed solely to fulfill municipal public health duties under the Urban Councils Ordinance, environmental licensing directives, and Council-approved waste segregation programs. Data is never sold, rented, or shared for commercial marketing.
        </p>
      </section>

      <section>
        <h2 className="font-serif text-lg font-bold text-[#5a0000] mb-2">
          3. Security &amp; Access Isolation
        </h2>
        <ul className="list-disc pl-6 space-y-1.5">
          <li>
            <strong>Role-Based &amp; School-Level Isolation:</strong> Database Row-Level Security (RLS) and application-layer authorization restrict teachers to their assigned school and limit officers to their designated division.
          </li>
          <li>
            <strong>Session &amp; Cookie Protection:</strong> Authenticated sessions use HttpOnly cookies paired with CSRF protection and server-side session revocation.
          </li>
          <li>
            <strong>Immutable Audit Trail:</strong> Administrative actions, point ledger adjustments, and redemptions are logged with timestamps and actor identifiers for municipal audit review.
          </li>
        </ul>
      </section>

      <section>
        <h2 className="font-serif text-lg font-bold text-[#5a0000] mb-2">
          4. Data Retention &amp; Corrections
        </h2>
        <p>
          Financial receipts, environmental inspection records, and school reward ledgers are retained in accordance with Sri Lankan local government financial and archival regulations. Citizens, business owners, or guardians seeking correction of inaccurate records may contact the Health Division Office during public counter hours (Monday to Friday, 8:30 AM – 4:15 PM) or email{" "}
          <a href="mailto:health@balangodauc.gov.lk" className="text-[#800000] font-semibold hover:underline">
            health@balangodauc.gov.lk
          </a>.
        </p>
      </section>
    </PublicPageShell>
  );
}
