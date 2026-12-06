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
      tag: "stenix-cache",
      title: "KV-Cache Prefix Locking",
      desc: "Canonicalizes tool schemas (keeping JSON Schema properties intact) and prunes tool results deterministically on arrival so historical turns stay byte-immutable across Anthropic, OpenAI, and Gemini.",
      span: "lg:col-span-7",
    },
    {
      icon: FileCode2,
      tag: "stenix-engine",
      title: "Multi-LLM DOM, JSON & Code Pruner",
      desc: "Supports OpenAI Chat/Responses, Anthropic Messages, and Gemini. Strips <script>, <style>, <svg>, and null JSON keys while preserving <input/> controls and code indentation.",
      span: "lg:col-span-5",
    },
    {
      icon: Cpu,
      tag: "stenix-fold",
      title: "Chunked Semantic State Folding",
      desc: "Folds stale history in deterministic, tool-pair-safe chunks via local Qwen2.5-1.5B with an in-memory hash cache, preserving strict role alternation and recent verbatim turns.",
      span: "lg:col-span-5",
    },
    {
      icon: ShieldAlert,
      tag: "fail-open",
      title: "48-Hour Shadow Mode & Circuit Breaker",
      desc: "Audit exact dollar savings in read-only Shadow Mode before mutating live traffic. Built-in fail-open circuit breaker guarantees zero agent downtime.",
      span: "lg:col-span-7",
    },
    {
      icon: Activity,
      tag: "stenix-proxy",
      title: "Zero-Buffer SSE Token Streaming",
      desc: "Written in pure Go with FlushInterval: -1 so streaming chunks forward to your users with zero added TTFT latency.",
      span: "lg:col-span-6",
    },
    {
      icon: Lock,
      tag: "sovereign-vpc",
      title: "Single Container, Zero Egress",
      desc: "Deploys inside your AWS, GCP, or Azure VPC via Docker Compose with embedded SQLite telemetry. Customer PII and proprietary code never touch third-party servers.",
      span: "lg:col-span-6",
    },
  ];

  return (
    <section id="architecture" className="border-b border-white/[0.08] py-24">
      <div className="mx-auto max-w-7xl px-6">
        <div className="max-w-2xl">
          <Badge
            variant="outline"
            className="border-white/15 bg-white/[0.03] font-mono text-xs text-zinc-300"
          >
            4-STAGE DATA PLANE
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
                className={`${f.span} group relative overflow-hidden border-white/[0.08] bg-zinc-950/70 p-6 transition hover:border-emerald-500/30`}
              >
                <div className="flex items-center justify-between">
                  <div className="flex h-10 w-10 items-center justify-center rounded-lg border border-white/10 bg-white/[0.04] text-emerald-400">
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
  const [monthlySpend, setMonthlySpend] = useState([25000]);
  const [avgTurns, setAvgTurns] = useState([14]);
  const [auditOpen, setAuditOpen] = useState(false);

  const savingsRate = Math.min(0.64, 0.36 + avgTurns[0] * 0.012);
  const grossSaved = Math.round(monthlySpend[0] * savingsRate);
  const stenixFee = Math.min(2500, Math.round(299 + grossSaved * 0.1));
  const netProfit = Math.max(0, grossSaved - stenixFee);

  return (
    <section id="calculator" className="border-b border-white/[0.08] py-24">
      <div className="mx-auto max-w-5xl px-6">
        <div className="text-center">
          <Badge
            variant="outline"
            className="border-emerald-500/30 bg-emerald-500/10 font-mono text-xs text-emerald-300"
          >
            SELF-FUNDING ROI
          </Badge>
          <h2 className="mt-4 text-3xl font-semibold tracking-tight text-white sm:text-4xl">
            Model your inference margin expansion
          </h2>
        </div>

        <Card className="mt-12 grid gap-8 border-white/10 bg-zinc-950/90 p-8 md:grid-cols-12">
          <div className="space-y-8 md:col-span-7">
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
                min={5000}
                max={150000}
                step={2500}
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

          <div className="flex flex-col justify-between rounded-xl border border-emerald-500/20 bg-emerald-950/15 p-6 md:col-span-5">
            <div>
              <div className="font-mono text-xs uppercase text-emerald-300">
                Net Monthly Savings Kept
              </div>
              <div className="mt-2 font-mono text-4xl font-semibold text-white tabular-nums">
                +${netProfit.toLocaleString()}
                <span className="text-base font-normal text-zinc-400">/mo</span>
              </div>
              <p className="mt-2 text-xs text-zinc-400">
                Gross API reduction of{" "}
                <span className="text-zinc-200">${grossSaved.toLocaleString()}/mo</span> minus{" "}
                <span className="text-zinc-200">${stenixFee.toLocaleString()}/mo</span> Stenix Pro.
              </p>
            </div>

            <Button
              onClick={() => setAuditOpen(true)}
              className="mt-6 w-full bg-emerald-400 font-medium text-zinc-950 hover:bg-emerald-300"
            >
              Deploy Shadow Audit
            </Button>
          </div>
        </Card>
      </div>

      <ShadowAuditModal
        open={auditOpen}
        onClose={() => setAuditOpen(false)}
        monthlySpend={monthlySpend[0]}
        avgTurns={avgTurns[0]}
        estGrossSaved={grossSaved}
      />
    </section>
  );
}
