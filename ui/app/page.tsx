import Link from "next/link";
import { HeroSandbox } from "@/components/hero-sandbox";
import { BentoArchitecture, RoiCalculator } from "@/components/bento-sections";
import { Navbar } from "@/components/landing/navbar";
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
    <div className="min-h-screen overflow-x-hidden">
      <Navbar githubUrl={GITHUB_URL} />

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

      <footer className="border-t border-white/[0.06] py-8 sm:py-10">
        <div className="mx-auto flex max-w-7xl flex-col items-center justify-between gap-4 px-4 text-center font-mono text-xs text-zinc-500 sm:flex-row sm:px-6 sm:text-left">
          <div>
            Stenix Inference Gateway • Self-Hosted in Your VPC • Apache 2.0 Core
          </div>
          <div className="flex flex-wrap items-center justify-center gap-5">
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
