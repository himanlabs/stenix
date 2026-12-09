"use client";

import { useState } from "react";
import {
  Activity,
  Cpu,
  FileCode2,
  Layers,
  Lock,
  ShieldAlert,
} from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { Slider } from "@/components/ui/slider";
import { ShadowAuditModal } from "@/components/shadow-audit-modal";

export function BentoArchitecture() {
  const features = [
    {
      icon: Layers,
      tag: "prefix-lock",
      title: "KV-Cache Prefix Locking",
      desc: "Canonicalizes tool schemas (preserving JSON properties:{}, required:[], and cache_control) and prunes tool outputs once on arrival so historical turns stay byte-immutable across OpenAI, Anthropic, and Gemini.",
      span: "lg:col-span-7",
    },
    {
      icon: ShieldAlert,
      tag: "web-safety",
      title: "Web Safety & Visibility Scanner",
      desc: "Detects and drops hidden DOM traps (hidden, display:none, opacity:0, color:transparent, transform:scale(0)), strips zero-width Unicode chars, fails closed on unclosed hidden tags, and adds optional <untrusted_web_content> wrapping.",
      span: "lg:col-span-5",
    },
    {
      icon: Activity,
      tag: "step-cache",
      title: "Cache-Break & Repeat Detectors",
      desc: "Tracks session-scoped SHA-256 workflow hashes to flag identical repeat steps (call_id normalized) and alerts immediately on app-side system_drift, tools_drift, and prefix_mutation cache killers.",
      span: "lg:col-span-5",
    },
    {
      icon: FileCode2,
      tag: "multi-llm",
      title: "Multi-Provider DOM, JSON & Code Pruner",
      desc: "Simultaneous /openai, /anthropic, /gemini, and /openrouter routing. Strips scripts, SVGs, and null keys in <1 ms while keeping <input/> selectors (STENIX_KEEP_ATTRS), exact 64-bit integers, and <pre> indentation.",
      span: "lg:col-span-7",
    },
    {
      icon: Cpu,
      tag: "canary-wilson",
      title: "Per-Task Canary & CSV/JSON Exports",
      desc: "Routes whole X-Stenix-Task workflows deterministically across Shadow and Active arms, monitors task outcomes via POST /api/outcome with 95% Wilson CI rollback alerts, and exports audit CSV/JSON reports.",
      span: "lg:col-span-6",
    },
    {
      icon: Lock,
      tag: "sovereign-vpc",
      title: "Zero-Egress Privacy & Fail-Open Safety",
      desc: "Deploys inside your VPC with embedded SQLite WAL storing counts and hashes only—never prompt text. Unbuffered SSE streaming (FlushInterval: -1), X-Stenix-Key auth, and panic-safe fail-open circuit breaker.",
      span: "lg:col-span-6",
    },
  ];

  return (
    <section id="architecture" className="border-b border-white/[0.08] py-16 sm:py-24">
      <div className="mx-auto max-w-7xl px-4 sm:px-6">
        <div className="max-w-2xl">
          <Badge
            variant="outline"
            className="border-white/15 bg-white/[0.03] font-mono text-xs text-zinc-300"
          >
            GATEWAY CAPABILITIES
          </Badge>
          <h2 className="mt-4 text-3xl font-semibold tracking-tight text-white sm:text-4xl">
            Engineered to shrink context without touching accuracy.
          </h2>
          <p className="mt-3 text-zinc-400">
            Unlike naive token-dropping classifiers that corrupt code syntax and break KV caches,
            Stenix uses schema-safe structural rules.
          </p>
        </div>

        <div className="mt-12 grid gap-4 lg:grid-cols-12">
          {features.map((f) => {
            const Icon = f.icon;
            return (
              <Card
                key={f.tag}
                className={`${f.span} group relative overflow-hidden border-white/[0.08] bg-[#0b0d14]/80 p-6 transition hover:border-indigo-400/35`}
              >
                <div className="flex items-center justify-between">
                  <div className="flex h-10 w-10 items-center justify-center rounded-lg border border-white/10 bg-white/[0.04] text-indigo-400">
                    <Icon className="h-5 w-5" />
                  </div>
                  <span className="font-mono text-xs text-zinc-500">{f.tag}</span>
                </div>
                <h3 className="mt-5 text-lg font-medium text-white">{f.title}</h3>
                <p className="mt-2 text-sm leading-relaxed text-zinc-400">{f.desc}</p>
              </Card>
            );
          })}
        </div>
      </div>
    </section>
  );
}

export function RoiCalculator() {
  const [monthlySpend, setMonthlySpend] = useState([10000]);
  const [avgTurns, setAvgTurns] = useState([14]);
  const [auditOpen, setAuditOpen] = useState(false);

  const savingsRate = Math.min(0.64, 0.36 + avgTurns[0] * 0.012);
  const estMonthlySaved = Math.round(monthlySpend[0] * savingsRate);
  const annualSaved = estMonthlySaved * 12;

  return (
    <section id="calculator" className="border-b border-white/[0.08] py-16 sm:py-24">
      <div className="mx-auto max-w-5xl px-4 sm:px-6">
        <div className="text-center">
          <Badge
            variant="outline"
            className="border-indigo-400/30 bg-indigo-500/10 font-mono text-xs text-indigo-300"
          >
            OPEN-SOURCE ROI ESTIMATOR
          </Badge>
          <h2 className="mt-4 text-3xl font-semibold tracking-tight text-white sm:text-4xl">
            Estimate how much API budget your agents keep
          </h2>
          <p className="mt-3 text-sm text-zinc-400">
            100% free &amp; self-hosted under Apache 2.0 — you keep every dollar saved.
          </p>
        </div>

        <Card className="mt-10 grid gap-6 border-white/10 bg-zinc-950/90 p-5 sm:mt-12 sm:gap-8 sm:p-8 md:grid-cols-12">
          <div className="min-w-0 space-y-8 md:col-span-7">
            <div>
              <div className="mb-3 flex justify-between text-sm">
                <span className="text-zinc-400">Monthly LLM API Spend</span>
                <span className="font-mono font-semibold text-white tabular-nums">
                  ${monthlySpend[0].toLocaleString()}/mo
                </span>
              </div>
              <Slider
                value={monthlySpend}
                onValueChange={setMonthlySpend}
                min={500}
                max={100000}
                step={500}
              />
            </div>

            <div>
              <div className="mb-3 flex justify-between text-sm">
                <span className="text-zinc-400">Average Tool Turns per Agent Run</span>
                <span className="font-mono font-semibold text-white tabular-nums">
                  {avgTurns[0]} turns ({Math.round(savingsRate * 100)}% est. reduction)
                </span>
              </div>
              <Slider value={avgTurns} onValueChange={setAvgTurns} min={4} max={25} step={1} />
            </div>
          </div>

          <div className="flex min-w-0 flex-col justify-between rounded-xl border border-indigo-400/25 bg-indigo-950/20 p-5 sm:p-6 md:col-span-5">
            <div>
              <div className="font-mono text-xs uppercase text-indigo-300">
                Estimated Monthly Savings Kept (100%)
              </div>
              <div className="mt-2 font-mono text-4xl font-semibold text-white tabular-nums">
                +${estMonthlySaved.toLocaleString()}
                <span className="text-base font-normal text-zinc-400">/mo</span>
              </div>
              <p className="mt-2 text-xs text-zinc-400">
                ~<span className="text-zinc-200">${annualSaved.toLocaleString()}/yr</span> retained
                on your own infrastructure • <span className="text-sky-300">$0 Stenix fees</span>.
              </p>
            </div>

            <Button
              onClick={() => setAuditOpen(true)}
              className="mt-6 w-full bg-indigo-500 font-medium text-white shadow-lg shadow-indigo-500/20 hover:bg-indigo-400"
            >
              Launch Guided Setup
            </Button>
          </div>
        </Card>
      </div>

      <ShadowAuditModal
        open={auditOpen}
        onClose={() => setAuditOpen(false)}
        monthlySpend={monthlySpend[0]}
        avgTurns={avgTurns[0]}
        estGrossSaved={estMonthlySaved}
      />
    </section>
  );
}
