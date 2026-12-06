import Link from "next/link";
import { Terminal } from "lucide-react";
import { Button } from "@/components/ui/button";
import { HeroSandbox } from "@/components/hero-sandbox";
import { BentoArchitecture, RoiCalculator } from "@/components/bento-sections";

export default function HomePage() {
  return (
    <div className="min-h-screen">
      {/* Sticky Glass Navbar */}
      <header className="sticky top-0 z-50 border-b border-white/[0.08] bg-[#060608]/80 backdrop-blur-xl">
        <div className="mx-auto flex h-16 max-w-7xl items-center justify-between px-6">
          <Link href="/" className="flex items-center gap-2.5">
            <div className="flex h-8 w-8 items-center justify-center rounded-lg border border-emerald-400/30 bg-emerald-400/10 font-mono text-sm font-bold text-emerald-300">
              S/
            </div>
            <span className="text-base font-semibold tracking-tight text-white">Stenix</span>
          </Link>

          <nav className="hidden items-center gap-8 text-sm text-zinc-400 md:flex">
            <a href="#architecture" className="transition hover:text-white">
              Architecture
            </a>
            <a href="#calculator" className="transition hover:text-white">
              ROI Calculator
            </a>
            <Link href="/dashboard" className="transition hover:text-white">
              Control Plane
            </Link>
          </nav>

          <div className="flex items-center gap-3">
            <Button
              asChild
              size="sm"
              className="bg-white text-zinc-950 hover:bg-zinc-200"
            >
              <Link href="/dashboard">
                <Terminal className="mr-1.5 h-3.5 w-3.5" />
                Live Dashboard
              </Link>
            </Button>
          </div>
        </div>
      </header>

      <main>
        <HeroSandbox />
        <BentoArchitecture />
        <RoiCalculator />
      </main>

      <footer className="py-10 text-center font-mono text-xs text-zinc-500">
        Stenix Inference Gateway • Self-Hosted in Your VPC • Apache 2.0 Core
      </footer>
    </div>
  );
}
