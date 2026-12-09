"use client";

import { useState } from "react";
import Link from "next/link";
import { ArrowRight, GitBranch, Menu, X } from "lucide-react";
import { Button } from "@/components/ui/button";

const NAV_LINKS = [
  { href: "#live-flow", label: "Live Flow" },
  { href: "#how-it-works", label: "How It Works" },
  { href: "#architecture", label: "Features" },
  { href: "#dashboard-preview", label: "Dashboard" },
  { href: "#niches", label: "Who It's For" },
  { href: "#onboarding", label: "Setup Guide" },
  { href: "#faq", label: "FAQ" },
];

export function Navbar({ githubUrl }: { githubUrl: string }) {
  const [mobileOpen, setMobileOpen] = useState(false);

  return (
    <header className="sticky top-0 z-50 border-b border-white/[0.08] bg-[#07080d]/90 backdrop-blur-xl">
      <div className="mx-auto flex h-16 max-w-7xl items-center justify-between px-4 sm:px-6">
        <Link href="/" className="flex items-center gap-2.5">
          <div className="flex h-8 w-8 items-center justify-center rounded-lg border border-indigo-400/35 bg-indigo-500/15 font-mono text-sm font-bold text-indigo-300">
            S/
          </div>
          <span className="text-base font-semibold tracking-tight text-white">Stenix</span>
        </Link>

        <nav className="hidden items-center gap-6 text-sm text-zinc-400 lg:flex">
          {NAV_LINKS.map((item) => (
            <a key={item.href} href={item.href} className="transition hover:text-white">
              {item.label}
            </a>
          ))}
        </nav>

        <div className="flex items-center gap-2">
          <Button
            asChild
            size="sm"
            variant="outline"
            className="hidden border-white/15 bg-white/[0.03] text-zinc-200 hover:bg-white/[0.08] sm:inline-flex"
          >
            <a href={githubUrl} target="_blank" rel="noreferrer">
              <GitBranch className="mr-1.5 h-3.5 w-3.5" />
              GitHub
            </a>
          </Button>
          <Button
            asChild
            size="sm"
            className="bg-indigo-500 px-3 font-medium text-white shadow-lg shadow-indigo-500/20 hover:bg-indigo-400 sm:px-3.5"
          >
            <a href="#onboarding">
              <span>5-Min Setup</span>
              <ArrowRight className="ml-1.5 h-3.5 w-3.5" />
            </a>
          </Button>
          <button
            type="button"
            onClick={() => setMobileOpen((o) => !o)}
            className="inline-flex h-9 w-9 items-center justify-center rounded-lg border border-white/10 bg-white/[0.03] text-zinc-300 transition hover:bg-white/[0.08] hover:text-white lg:hidden"
            aria-label={mobileOpen ? "Close navigation menu" : "Open navigation menu"}
            aria-expanded={mobileOpen}
          >
            {mobileOpen ? <X className="h-4 w-4" /> : <Menu className="h-4 w-4" />}
          </button>
        </div>
      </div>

      {/* Mobile Drawer */}
      {mobileOpen && (
        <div className="border-t border-white/[0.08] bg-[#090b12]/98 px-4 py-4 lg:hidden">
          <nav className="grid gap-1">
            {NAV_LINKS.map((item) => (
              <a
                key={item.href}
                href={item.href}
                onClick={() => setMobileOpen(false)}
                className="rounded-lg px-3 py-2.5 text-sm text-zinc-300 transition hover:bg-white/[0.05] hover:text-white"
              >
                {item.label}
              </a>
            ))}
          </nav>
          <div className="mt-3 grid grid-cols-2 gap-2 border-t border-white/[0.08] pt-3">
            <Button
              asChild
              size="sm"
              variant="outline"
              className="border-white/15 bg-white/[0.03] text-zinc-200 hover:bg-white/[0.08]"
            >
              <a href={githubUrl} target="_blank" rel="noreferrer">
                <GitBranch className="mr-1.5 h-3.5 w-3.5" />
                GitHub
              </a>
            </Button>
            <Button
              asChild
              size="sm"
              variant="outline"
              className="border-indigo-400/35 bg-indigo-500/10 text-indigo-200 hover:bg-indigo-500/20"
            >
              <Link href="/dashboard" onClick={() => setMobileOpen(false)}>
                Dashboard Demo
              </Link>
            </Button>
          </div>
        </div>
      )}
    </header>
  );
}
