import type { Metadata } from "next";
import { Inter, Merriweather, Noto_Sans_Sinhala, Noto_Serif_Sinhala } from "next/font/google";
import { AuthProvider } from "@/lib/auth";
import { LanguageProvider } from "@/lib/i18n";
import "./globals.css";

const inter = Inter({
  variable: "--font-inter",
  subsets: ["latin"],
  display: "swap",
});

const merriweather = Merriweather({
  variable: "--font-merriweather",
  weight: ["300", "400", "700", "900"],
  subsets: ["latin"],
  display: "swap",
});

const notoSinhala = Noto_Sans_Sinhala({
  variable: "--font-sinhala",
  weight: ["400", "500", "600", "700"],
  subsets: ["sinhala"],
  display: "swap",
});

const notoSerifSinhala = Noto_Serif_Sinhala({
  variable: "--font-sinhala-serif",
  weight: ["400", "500", "600", "700"],
  subsets: ["sinhala"],
  display: "swap",
});

export const metadata: Metadata = {
  title: "Health Division Information Management System - Balangoda Urban Council",
  description:
    "A centralized digital platform to manage garbage collection fees, environmental certificates, and school waste collection programs efficiently and transparently.",
};

export default function RootLayout({
  children,
}: Readonly<{
  children: React.ReactNode;
}>) {
  return (
    <html
      lang="en"
      className={`${inter.variable} ${merriweather.variable} ${notoSinhala.variable} ${notoSerifSinhala.variable} scroll-smooth h-full antialiased`}
    >
      <body className="min-h-full flex flex-col bg-[#fcf8f7] text-[#4a4a4a]">
        <LanguageProvider>
          <AuthProvider>{children}</AuthProvider>
        </LanguageProvider>
      </body>
    </html>
  );
}
