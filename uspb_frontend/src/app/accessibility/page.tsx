import type { Metadata } from "next";
import { PublicPageShell } from "@/components/landing/PublicPageShell";

export const metadata: Metadata = {
  title: "Accessibility Statement | Balangoda Urban Council Health Division",
  description:
    "Balangoda Urban Council's commitment to accessible digital municipal services for all citizens.",
};

export default function AccessibilityPage() {
  return (
    <PublicPageShell
      badge="Accessibility Statement"
      title="Digital Accessibility Statement"
      subtitle="Balangoda Urban Council is committed to ensuring that municipal health information and digital services are accessible to all residents, including persons with disabilities."
      lastUpdated="November 28, 2026"
    >
      <section>
        <h2 className="font-serif text-lg font-bold text-[#5a0000] mb-2">
          1. Conformance Target
        </h2>
        <p>
          This portal is designed to align with the Web Content Accessibility Guidelines (WCAG) 2.1 Level AA standards. Key measures include:
        </p>
        <ul className="list-disc pl-6 mt-2 space-y-1.5">
          <li>Semantic HTML landmarks, clear heading hierarchy, and descriptive link labels.</li>
          <li>High-contrast typography combining dark maroon headings (<code>#5a0000</code>) and body copy against light neutral backgrounds.</li>
          <li>Full keyboard navigability across menus, forms, tables, and modal dialogs.</li>
          <li>Responsive layouts supporting desktop monitors, tablets, and mobile phones without horizontal overflow.</li>
        </ul>
      </section>

      <section>
        <h2 className="font-serif text-lg font-bold text-[#5a0000] mb-2">
          2. Alternative Assistance Channels
        </h2>
        <p>
          If you experience difficulty using any part of this portal or require documents in an alternative format, our Health Division staff will assist you directly:
        </p>
        <div className="mt-3 rounded-lg border border-[#f0e6e5] bg-[#fcf8f7] p-4 text-[13px] space-y-1">
          <p><strong>Health Division Counter:</strong> Urban Council Complex, Barnes Ratwatte Mawatha, Balangoda 70100</p>
          <p><strong>Telephone:</strong> +94 (0) 45 228 7275 / +94 (0) 45 228 7322</p>
          <p><strong>Email:</strong> support@balangodauc.gov.lk</p>
          <p><strong>Hours:</strong> Monday – Friday, 8:30 AM – 4:15 PM</p>
        </div>
      </section>
    </PublicPageShell>
  );
}
