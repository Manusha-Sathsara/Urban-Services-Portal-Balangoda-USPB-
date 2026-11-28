import type { Metadata } from "next";
import Link from "next/link";
import { PublicPageShell } from "@/components/landing/PublicPageShell";

export const metadata: Metadata = {
  title: "Ratepayer & Public FAQ | Balangoda Urban Council Health Division",
  description:
    "Frequently asked questions about commercial garbage fees, environmental certificates, and the 3R School Waste Rewards program.",
};

const faqs = [
  {
    category: "Commercial Garbage Fees",
    question: "How are commercial garbage collection fees calculated?",
    answer:
      "Commercial establishments within Balangoda Urban Council limits are classified by waste generation tier and business category under the Council's approved tariff schedule. Annual bills and monthly payment histories are tracked in the Health Division portal.",
  },
  {
    category: "Environmental Certificates",
    question: "When is a Public Health Inspector (PHI) inspection required?",
    answer:
      "New trade/environmental license applications and annual renewals for food-handling, hospitality, or regulated commercial premises require a PHI site inspection prior to certificate issuance.",
  },
  {
    category: "School Waste Rewards (3R Sampath Kendraya)",
    question: "How do students earn points and redeem cash rewards?",
    answer:
      "Students bring segregated recyclables (such as PET bottles, aluminum cans, cardboard, glass, and clean plastics) to their participating school. Teachers record the weight per waste category, automatically crediting points based on Council rates. Once a student reaches 1,000 points, they can redeem multiples of 1,000 points for Rs. 1,000 per block, while any remainder stays in their balance.",
  },
  {
    category: "School Waste Rewards (3R Sampath Kendraya)",
    question: "How are student environmental badges awarded?",
    answer:
      "Milestone badges (such as Eco-Sprout, Waste Warrior, Recycling Champion, Green Ambassador, and Balangoda Green Guardian) are awarded automatically based on each student's cumulative earned points whenever collections are recorded or badge thresholds are updated.",
  },
  {
    category: "Account Access & Support",
    question: "How do staff members or school teachers get portal access?",
    answer:
      "Accounts are provisioned by the Balangoda Urban Council System Administrator. Teachers are scoped exclusively to their assigned school. For password resets or role updates, contact the Health Division IT & Administrative Desk.",
  },
];

export default function FaqPage() {
  return (
    <PublicPageShell
      badge="Ratepayer FAQ"
      title="Frequently Asked Questions"
      subtitle="Answers for Balangoda ratepayers, business proprietors, school coordinators, and citizens using Health Division services."
      lastUpdated="November 28, 2026"
    >
      <div className="space-y-4">
        {faqs.map((item) => (
          <div
            key={item.question}
            className="rounded-lg border border-[#f0e6e5] bg-[#fcf8f7] p-5"
          >
            <span className="inline-block text-[10px] font-bold uppercase tracking-[0.08em] text-[#800000] mb-1">
              {item.category}
            </span>
            <h2 className="font-serif text-base font-bold text-[#5a0000]">
              {item.question}
            </h2>
            <p className="mt-2 text-[13px] text-[#4a4a4a] leading-relaxed">
              {item.answer}
            </p>
          </div>
        ))}
      </div>

      <div className="rounded-lg border border-[#dcc6c4] bg-[#f6eeed] p-5 flex flex-col sm:flex-row sm:items-center sm:justify-between gap-4">
        <div>
          <h3 className="font-serif text-sm font-bold text-[#5a0000]">
            Still need assistance?
          </h3>
          <p className="text-xs text-[#5a413d] mt-1">
            Visit the Health Division counter or call +94 (0) 45 228 7275 on weekdays between 8:30 AM and 4:15 PM.
          </p>
        </div>
        <Link
          href="/#help"
          className="btn-hover-fx shrink-0 rounded bg-[#800000] px-4 py-2 text-xs font-semibold text-white hover:bg-[#5a0000] text-center"
        >
          Contact Support Desk
        </Link>
      </div>
    </PublicPageShell>
  );
}
