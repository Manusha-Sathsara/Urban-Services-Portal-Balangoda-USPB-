"use client";

import { useMemo, useState } from "react";
import Link from "next/link";
import en from "@/i18n/en.json";
import si from "@/i18n/si.json";

interface FlatRow {
  section: string;
  key: string;
  en: string;
  si: string;
}

function flattenDictionaries(): FlatRow[] {
  const rows: FlatRow[] = [];
  const sections = Object.keys(en) as Array<keyof typeof en>;
  for (const section of sections) {
    const enObj = en[section] as Record<string, string>;
    const siObj = (si[section] || {}) as Record<string, string>;
    for (const key of Object.keys(enObj)) {
      rows.push({
        section,
        key,
        en: enObj[key],
        si: siObj[key] ?? "",
      });
    }
  }
  return rows;
}

export default function TranslationReviewPage() {
  const [search, setSearch] = useState("");
  const [sectionFilter, setSectionFilter] = useState("ALL");

  const allRows = useMemo(() => flattenDictionaries(), []);
  const sections = useMemo(() => Object.keys(en), []);

  const filtered = allRows.filter((r) => {
    if (sectionFilter !== "ALL" && r.section !== sectionFilter) return false;
    if (!search.trim()) return true;
    const q = search.toLowerCase();
    return (
      r.key.toLowerCase().includes(q) ||
      r.en.toLowerCase().includes(q) ||
      r.si.toLowerCase().includes(q)
    );
  });

  return (
    <div className="min-h-screen bg-[#fcf8f7] text-[#4a4a4a] py-10 px-5">
      <div className="max-w-[1180px] mx-auto space-y-6">
        <div className="flex flex-col sm:flex-row sm:items-center sm:justify-between gap-4">
          <div>
            <h1 className="font-serif text-2xl font-bold text-[#5a0000]">
              Translation Review (English &harr; සිංහල)
            </h1>
            <p className="text-sm text-[#5a413d] mt-1">
              Side-by-side comparison of <code>src/i18n/en.json</code> and{" "}
              <code>src/i18n/si.json</code> ({allRows.length} entries) for easy Sinhala proofreading.
            </p>
          </div>
          <Link
            href="/"
            className="rounded-lg border border-[#dcc6c4] bg-white px-4 py-2 text-xs font-semibold text-[#5a0000] hover:bg-[#f0e0df] self-start"
          >
            &larr; Back to Landing Page
          </Link>
        </div>

        <div className="rounded-xl border border-[#f0e6e5] bg-white p-4 flex flex-col sm:flex-row gap-3">
          <select
            value={sectionFilter}
            onChange={(e) => setSectionFilter(e.target.value)}
            className="rounded-lg border border-[#dcc6c4] bg-white px-3 py-2 text-xs font-semibold text-[#5a0000]"
          >
            <option value="ALL">All Sections ({allRows.length})</option>
            {sections.map((s) => (
              <option key={s} value={s}>
                {s}
              </option>
            ))}
          </select>
          <input
            type="search"
            placeholder="Search English, Sinhala, or key..."
            value={search}
            onChange={(e) => setSearch(e.target.value)}
            className="flex-1 rounded-lg border border-[#dcc6c4] px-3 py-2 text-xs"
          />
        </div>

        <div className="rounded-xl border border-[#f0e6e5] bg-white overflow-hidden shadow-xs">
          <div className="overflow-x-auto">
            <table className="w-full text-left text-xs">
              <thead className="bg-[#faf4f3] text-[#5a0000] uppercase">
                <tr>
                  <th className="px-4 py-3 w-40">Key</th>
                  <th className="px-4 py-3">English (en.json)</th>
                  <th className="px-4 py-3">Sinhala (si.json)</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-[#f0e6e5]">
                {filtered.map((row) => (
                  <tr key={`${row.section}.${row.key}`} className="hover:bg-[#fcf8f7]">
                    <td className="px-4 py-3 font-mono text-[11px] text-[#7a5a58] align-top">
                      {row.section}.{row.key}
                    </td>
                    <td className="px-4 py-3 text-[#1b1c1c] align-top">{row.en}</td>
                    <td className="px-4 py-3 text-[#5a0000] font-medium align-top">
                      {row.si || <span className="text-red-600">MISSING</span>}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      </div>
    </div>
  );
}
