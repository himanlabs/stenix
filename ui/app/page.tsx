import Link from "next/link";
import { ArrowRight, GitBranch } from "lucide-react";
import { Button } from "@/components/ui/button";
import { HeroSandbox } from "@/components/hero-sandbox";
import { BentoArchitecture, RoiCalculator } from "@/components/bento-sections";
import {
  FaqSection,
  NichesAndCompareSection,
  OnboardingSection,
  RolloutSection,
} from "@/components/landing/saas-sections";
import { PipelineAnimationSection } from "@/components/landing/pipeline-animation";
import { DashboardShowcaseSection } from "@/components/landing/dashboard-showcase";

const GITHUB_URL =
  process.env.NEXT_PUBLIC_GITHUB_URL || "https://github.com/himanlabs/stenix";

export default function HomePage() {
  return (
    <div className="min-h-screen">
      {/* Sticky Glass Navbar */}
      <header className="sticky top-0 z-50 border-b border-white/[0.08] bg-[#07080d]/85 backdrop-blur-xl">
        <div className="mx-auto flex h-16 max-w-7xl items-center justify-between px-6">
          <Link href="/" className="flex items-center gap-2.5">
            <div className="flex h-8 w-8 items-center justify-center rounded-lg border border-indigo-400/35 bg-indigo-500/15 font-mono text-sm font-bold text-indigo-300">
              S/
            </div>
            <span className="text-base font-semibold tracking-tight text-white">Stenix</span>
          </Link>

          <nav className="hidden items-center gap-6 text-sm text-zinc-400 lg:flex">
            <a href="#live-flow" className="transition hover:text-white">
              Live Flow
            </a>
            <a href="#how-it-works" className="transition hover:text-white">
              How It Works
            </a>
            <a href="#architecture" className="transition hover:text-white">
              Features
            </a>
            <a href="#dashboard-preview" className="transition hover:text-white">
              Dashboard
            </a>
            <a href="#niches" className="transition hover:text-white">
              Who It&apos;s For
            </a>
            <a href="#onboarding" className="transition hover:text-white">
              Setup Guide
            </a>
            <a href="#faq" className="transition hover:text-white">
              FAQ
            </a>
          </nav>

          <div className="flex items-center gap-2.5">
            <Button
              asChild
              size="sm"
              variant="outline"
              className="border-white/15 bg-white/[0.03] text-zinc-200 hover:bg-white/[0.08]"
            >
              <a href={GITHUB_URL} target="_blank" rel="noreferrer">
                <GitBranch className="mr-1.5 h-3.5 w-3.5" />
                GitHub
              </a>
            </Button>
            <Button
              asChild
              size="sm"
              className="bg-indigo-500 font-medium text-white shadow-lg shadow-indigo-500/20 hover:bg-indigo-400"
            >
              <a href="#onboarding">
                5-Min Setup
                <ArrowRight className="ml-1.5 h-3.5 w-3.5" />
              </a>
            </Button>
          </div>
        </div>
      </header>

      <main>
        <HeroSandbox />
        <PipelineAnimationSection />
        <RolloutSection />
        <BentoArchitecture />
        <DashboardShowcaseSection />
        <NichesAndCompareSection />
        <RoiCalculator />
        <OnboardingSection />
        <FaqSection githubUrl={GITHUB_URL} />
      </main>

      <footer className="border-t border-white/[0.06] py-10">
        <div className="mx-auto flex max-w-7xl flex-col items-center justify-between gap-4 px-6 font-mono text-xs text-zinc-500 sm:flex-row">
          <div>
            Stenix Inference Gateway • Self-Hosted in Your VPC • Apache 2.0 Core
          </div>
          <div className="flex items-center gap-5">
            <a
              href={GITHUB_URL}
              target="_blank"
              rel="noreferrer"
              className="transition hover:text-zinc-300"
            >
              GitHub Repository
            </a>
            <Link href="/dashboard" className="transition hover:text-zinc-300">
              Dashboard Demo
            </Link>
            <a href="#onboarding" className="transition hover:text-zinc-300">
              Setup Guide
            </a>
          </div>
        </div>
      </footer>
    </div>
  );
}
