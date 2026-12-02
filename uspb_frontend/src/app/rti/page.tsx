import type { Metadata } from "next";
import { PublicPageShell } from "@/components/landing/PublicPageShell";

export const metadata: Metadata = {
  title: "RTI & Citizen Charter | Balangoda Urban Council Health Division",
  description:
    "Right to Information (RTI) Act No. 12 of 2016 details and Citizen Charter service standards for Balangoda Urban Council.",
};

export default function RtiAndCharterPage() {
  return (
    <PublicPageShell
      badge="RTI & Citizen Charter"
      title="Right to Information (RTI) & Citizen Charter"
      subtitle="Statutory transparency disclosures and service turnaround commitments of the Balangoda Urban Council Health Division."
      lastUpdated="November 28, 2026"
    >
      <section>
        <h2 className="font-serif text-lg font-bold text-[#5a0000] mb-2">
          1. Right to Information Act No. 12 of 2016
        </h2>
        <p>
          In accordance with the Right to Information Act No. 12 of 2016, citizens may request official municipal records, fee schedules, environmental inspection summaries, and council directives through the Council&apos;s RTI desk.
        </p>
        <div className="mt-4 grid grid-cols-1 md:grid-cols-2 gap-4">
          <div className="rounded-lg border border-[#f0e6e5] bg-[#fcf8f7] p-4">
            <h3 className="font-serif text-sm font-bold text-[#5a0000] mb-1">
              Information Officer
            </h3>
            <p className="text-[12.5px] text-[#5a413d]">
              Public Health &amp; Administrative Desk, Balangoda Urban Council
              <br />
              Barnes Ratwatte Mawatha, Balangoda 70100
              <br />
              Tel: +94 (0) 45 228 7275 &bull; Email: health@balangodauc.gov.lk
            </p>
          </div>
          <div className="rounded-lg border border-[#f0e6e5] bg-[#fcf8f7] p-4">
            <h3 className="font-serif text-sm font-bold text-[#5a0000] mb-1">
              Designated Officer (Appeals)
            </h3>
            <p className="text-[12.5px] text-[#5a413d]">
              Secretary, Balangoda Urban Council
              <br />
              Urban Council Complex, Balangoda 70100
              <br />
              Appeals may be submitted within 14 days of an Information Officer decision.
            </p>
          </div>
        </div>
      </section>

      <section>
        <h2 className="font-serif text-lg font-bold text-[#5a0000] mb-2">
          2. Health Division Service Standards (Citizen Charter)
        </h2>
        <div className="overflow-x-auto">
          <table className="w-full border-collapse text-left text-[13px] border border-[#f0e6e5]">
            <thead>
              <tr className="bg-[#f6eeed] text-[#5a0000]">
                <th className="p-3 border-b border-[#f0e6e5] font-semibold">Municipal Service</th>
                <th className="p-3 border-b border-[#f0e6e5] font-semibold">Standard Turnaround</th>
                <th className="p-3 border-b border-[#f0e6e5] font-semibold">Required Documents / Prerequisites</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-[#f0e6e5]">
              <tr>
                <td className="p-3 font-medium text-[#5a0000]">Commercial Garbage Fee Receipt</td>
                <td className="p-3">Same working day at counter</td>
                <td className="p-3">Business registration &amp; municipal assessment number</td>
              </tr>
              <tr>
                <td className="p-3 font-medium text-[#5a0000]">Environmental Certificate Inspection</td>
                <td className="p-3">PHI visit within 7 working days</td>
                <td className="p-3">Completed application &amp; site safety compliance</td>
              </tr>
              <tr>
                <td className="p-3 font-medium text-[#5a0000]">3R School Waste Point Recording</td>
                <td className="p-3">Immediate ledger credit upon entry</td>
                <td className="p-3">Registered student &amp; weighed segregated recyclables</td>
              </tr>
              <tr>
                <td className="p-3 font-medium text-[#5a0000]">School Reward Cash Redemption</td>
                <td className="p-3">Verified on payout issuance</td>
                <td className="p-3">Minimum 1,000 available points (Rs. 1,000 per block)</td>
              </tr>
            </tbody>
          </table>
        </div>
      </section>
    </PublicPageShell>
  );
}
