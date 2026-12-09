import type { Metadata } from "next";
import { Inter, JetBrains_Mono } from "next/font/google";
import "./globals.css";

const inter = Inter({ subsets: ["latin"], variable: "--font-sans" });
const jetbrainsMono = JetBrains_Mono({ subsets: ["latin"], variable: "--font-mono" });

export const metadata: Metadata = {
  title: "Stenix — Cheaper, Safer Autonomous AI Agents in <1ms",
  description:
    "Self-hosted Go gateway for OpenAI, Anthropic, Gemini, and OpenRouter. Shrinks DOM/JSON bloat without breaking prompt caches, strips hidden webpage prompt injections, and verifies ROI in 48-hour Shadow Mode.",
};

export default function RootLayout({ children }: { children: React.ReactNode }) {
  return (
    <html lang="en" className="dark">
      <body
        className={`${inter.variable} ${jetbrainsMono.variable} min-h-screen bg-[#07080d] font-sans text-zinc-100 antialiased selection:bg-indigo-500/30 selection:text-indigo-200`}
      >
        {children}
      </body>
    </html>
  );
}
