"use client";

import { useState } from "react";
import {
  Bot,
  Briefcase,
  Check,
  Code2,
  Copy,
  Eye,
  GitBranch,
  Globe2,
  Rocket,
  Scale,
  ShoppingCart,
  Terminal,
} from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { ShadowAuditModal } from "@/components/shadow-audit-modal";

const QUICKSTART_CMD = `git clone https://github.com/himanlabs/stenix.git
cd stenix/gateway && cp .env.example .env
docker compose up -d --build`;

export function RolloutSection() {
  const [copied, setCopied] = useState(false);

  const copyQuickstart = () => {
    navigator.clipboard.writeText(QUICKSTART_CMD);
    setCopied(true);
    setTimeout(() => setCopied(false), 1800);
  };

  const phases = [
    {
      step: "PHASE 01 • DAYS 1–2",
      icon: Eye,
      title: "48-Hour Shadow Audit (Default)",
      badge: "Zero Payload Mutation",
      desc: "STENIX_MODE=shadow forwards your exact untouched requests upstream. Stenix audits token bloat, safety traps, repeat steps, and cache-break bugs with zero production risk.",
    },
    {
      step: "PHASE 02 • DAYS 3–7",
      icon: Scale,
      title: "Per-Task Canary + Rollback Alert",
      badge: "95% Wilson CI",
      desc: "Set STENIX_CANARY_PCT=20 with X-Stenix-Task. Stenix keeps each workflow in one arm and compares Active vs. Shadow task pass/fail outcomes automatically.",
    },
    {
      step: "PHASE 03 • PRODUCTION",
      icon: Rocket,
      title: "Full Active Optimization & Safety",
      badge: "Fail-Open Safe",
      desc: "Flip STENIX_MODE=active & STENIX_SAFE=sanitize. Strip hidden DOM injections and bloat in <1 ms while exporting finance-ready CSV/JSON audit reports.",
    },
  ];

  return (
    <section id="how-it-works" className="border-b border-white/[0.08] py-16 sm:py-24">
      <div className="mx-auto max-w-7xl px-4 sm:px-6">
        <div className="flex flex-col justify-between gap-6 lg:flex-row lg:items-end">
          <div className="min-w-0 max-w-2xl">
            <Badge
              variant="outline"
              className="border-indigo-400/30 bg-indigo-500/10 font-mono text-xs text-indigo-300"
            >
              HOW IT WORKS
            </Badge>
            <h2 className="mt-4 text-3xl font-semibold tracking-tight text-white sm:text-4xl">
              Prove savings on your own traffic before mutating a single prompt.
            </h2>
            <p className="mt-3 text-zinc-400">
              No SDK rewrites or risky prompt re-engineering on day one. Swap one base URL and roll
              out in three measurable stages.
            </p>
          </div>

          <div className="w-full max-w-md rounded-xl border border-white/10 bg-[#0b0d14]/95 p-3.5">
            <div className="mb-1.5 flex items-center justify-between font-mono text-[11px] text-zinc-400">
              <span className="flex items-center gap-1.5">
                <Terminal className="h-3.5 w-3.5 text-indigo-400" />
                5-MIN SELF-HOSTED DOCKER SETUP
              </span>
              <button
                type="button"
                onClick={copyQuickstart}
                className="inline-flex items-center gap-1 text-zinc-300 hover:text-white"
              >
                {copied ? <Check className="h-3 w-3 text-sky-400" /> : <Copy className="h-3 w-3" />}
                <span>{copied ? "Copied" : "Copy"}</span>
              </button>
            </div>
            <pre className="overflow-x-auto font-mono text-[11px] leading-relaxed text-indigo-200">
              {QUICKSTART_CMD}
            </pre>
          </div>
        </div>

        <div className="mt-12 grid gap-4 md:grid-cols-3">
          {phases.map((p) => {
            const Icon = p.icon;
            return (
              <Card
                key={p.step}
                className="border-white/[0.08] bg-[#0b0d14]/80 p-6 transition hover:border-indigo-400/35"
              >
                <div className="flex items-center justify-between">
                  <div className="flex h-10 w-10 items-center justify-center rounded-lg border border-white/10 bg-white/[0.04] text-indigo-400">
                    <Icon className="h-5 w-5" />
                  </div>
                  <Badge
                    variant="outline"
                    className="border-white/10 bg-white/[0.03] font-mono text-[10px] text-zinc-300"
                  >
                    {p.badge}
                  </Badge>
                </div>
                <div className="mt-5 font-mono text-[11px] text-sky-300">{p.step}</div>
                <h3 className="mt-1.5 text-lg font-medium text-white">{p.title}</h3>
                <p className="mt-2 text-sm leading-relaxed text-zinc-400">{p.desc}</p>
              </Card>
            );
          })}
        </div>
      </div>
    </section>
  );
}

export function NichesAndCompareSection() {
  const niches = [
    {
      icon: Globe2,
      title: "Browser Automation & QA Bots",
      examples: "Playwright, Browser Use, Stagehand, RPA",
      desc: "Every browser step captures 20–100 KB of raw DOM across 10–30 turns. Stenix strips scripts/styles/SVGs, preserves clickable selectors via STENIX_KEEP_ATTRS, and flags repeated QA steps.",
    },
    {
      icon: ShoppingCart,
      title: "E-Commerce & Procurement Agents",
      examples: "Price monitors, booking concierges, portal bots",
      desc: "Third-party sites expose hidden CSS traps (display:none, color:transparent) and zero-width Unicode text. Sanitize mode strips hidden DOM before your LLM reads it.",
    },
    {
      icon: Briefcase,
      title: "Vertical B2B SaaS Copilots",
      examples: "CRM, ERP, internal support & ops assistants",
      desc: "Verbose REST/GraphQL payloads bloat context while subtle prompt timestamps bust OpenAI/Anthropic caches. Compact JSON cleanly and catch system_drift bugs instantly.",
    },
    {
      icon: Code2,
      title: "Coding, DevOps & Regulated Teams",
      examples: "PR triage, log analysis, Fintech/Legal/Health VPCs",
      desc: "Keeps code indentation and <pre> formatting intact while routing OpenAI, Anthropic, Gemini, and OpenRouter through one zero-egress container that stores zero prompts on disk.",
    },
  ];

  const rows = [
    {
      alt: "Generic LLM Gateways (LiteLLM, Portkey, Helicone)",
      focus: "Key routing, fallbacks, rate limits & logging",
      diff: "Forwards raw 50 KB HTML & null JSON verbatim. Stenix shrinks payloads <1 ms on arrival, scans hidden DOM, and catches app cache breaks.",
    },
    {
      alt: "ML Token Compressors (LLMLingua)",
      focus: "Statistical perplexity token deletion via small LM",
      diff: "Adds GPU/CPU latency, can corrupt JSON schemas or selectors, and breaks provider KV caches. Stenix is deterministic, schema-safe & prefix-locked.",
    },
    {
      alt: "Closed QA Action Caches (Momentic)",
      focus: "Replay cached steps inside one proprietary runner",
      diff: "Vendor-locked to one testing tool. Stenix sits at the standard LLM API layer and works across any agent framework or custom stack.",
    },
    {
      alt: "Standalone AI Firewalls",
      focus: "Prompt classification via extra inference calls",
      diff: "Adds latency without fixing HTML visibility traps or cutting bills. Stenix neutralizes hidden DOM deterministically while lowering token spend.",
    },
  ];

  return (
    <section id="niches" className="border-b border-white/[0.08] py-16 sm:py-24">
      <div className="mx-auto max-w-7xl px-4 sm:px-6">
        {/* Target Niches */}
        <div className="flex flex-col justify-between gap-4 md:flex-row md:items-end">
          <div className="max-w-2xl">
            <Badge
              variant="outline"
              className="border-white/15 bg-white/[0.03] font-mono text-xs text-zinc-300"
            >
              WHO IT&apos;S FOR
            </Badge>
            <h2 className="mt-4 text-3xl font-semibold tracking-tight text-white sm:text-4xl">
              Built for multi-turn agent loops, not simple 1-turn chatbots.
            </h2>
          </div>
          <div className="inline-flex items-center gap-2 rounded-lg border border-white/10 bg-[#0b0d14] px-3.5 py-2 font-mono text-xs text-zinc-400">
            <Bot className="h-4 w-4 text-indigo-400" />
            <span>Free for everyone • Best fit: 8–30+ turn tool &amp; browser loops</span>
          </div>
        </div>

        <div className="mt-10 grid gap-4 md:grid-cols-2">
          {niches.map((n) => {
            const Icon = n.icon;
            return (
              <Card
                key={n.title}
                className="min-w-0 border-white/[0.08] bg-[#0b0d14]/80 p-5 transition hover:border-indigo-400/35 sm:p-6"
              >
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <div className="flex h-10 w-10 shrink-0 items-center justify-center rounded-lg border border-white/10 bg-white/[0.04] text-indigo-400">
                    <Icon className="h-5 w-5" />
                  </div>
                  <span className="font-mono text-[11px] text-zinc-500">{n.examples}</span>
                </div>
                <h3 className="mt-4 text-lg font-medium text-white">{n.title}</h3>
                <p className="mt-2 text-sm leading-relaxed text-zinc-400">{n.desc}</p>
              </Card>
            );
          })}
        </div>

        {/* Competitor Comparison */}
        <div id="compare" className="mt-20">
          <div className="max-w-2xl">
            <Badge
              variant="outline"
              className="border-white/15 bg-white/[0.03] font-mono text-xs text-zinc-300"
            >
              WHY STENIX
            </Badge>
            <h3 className="mt-4 text-2xl font-semibold tracking-tight text-white sm:text-3xl">
              How Stenix compares to gateways, compressors &amp; guardrails
            </h3>
          </div>

          {/* Mobile Stacked Comparison Cards */}
          <div className="mt-6 grid gap-3 md:hidden">
            {rows.map((r) => (
              <Card key={r.alt} className="border-white/[0.08] bg-zinc-950/80 p-4">
                <div className="text-sm font-semibold text-white">{r.alt}</div>
                <div className="mt-2 font-mono text-[11px] uppercase text-zinc-500">
                  Typical Approach
                </div>
                <p className="mt-0.5 text-xs text-zinc-400">{r.focus}</p>
                <div className="mt-3 font-mono text-[11px] uppercase text-indigo-300">
                  Stenix Advantage
                </div>
                <p className="mt-0.5 text-xs leading-relaxed text-zinc-200">{r.diff}</p>
              </Card>
            ))}
          </div>

          {/* Desktop Comparison Table */}
          <Card className="mt-8 hidden overflow-hidden border-white/[0.08] bg-zinc-950/80 md:block">
            <div className="overflow-x-auto">
              <table className="w-full text-left text-sm">
                <thead className="border-b border-white/[0.08] bg-white/[0.02] font-mono text-xs uppercase text-zinc-400">
                  <tr>
                    <th className="px-6 py-4">Category</th>
                    <th className="px-6 py-4">Typical Approach</th>
                    <th className="px-6 py-4 text-indigo-300">Stenix Advantage</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-white/[0.06]">
                  {rows.map((r) => (
                    <tr key={r.alt} className="hover:bg-white/[0.02]">
                      <td className="px-6 py-4 font-medium text-white">{r.alt}</td>
                      <td className="px-6 py-4 text-zinc-400">{r.focus}</td>
                      <td className="px-6 py-4 text-zinc-200">{r.diff}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </Card>
        </div>
      </div>
    </section>
  );
}

type OnboardProvider = "openai" | "anthropic" | "gemini" | "openrouter";
type OnboardStage = "shadow" | "canary" | "active";

const ONBOARD_PROVIDERS: Record<
  OnboardProvider,
  { label: string; upstream: string; sdkEnv: string }
> = {
  openai: {
    label: "OpenAI",
    upstream: "https://api.openai.com",
    sdkEnv: 'export OPENAI_BASE_URL="http://localhost:8080/openai/v1"',
  },
  anthropic: {
    label: "Anthropic",
    upstream: "https://api.anthropic.com",
    sdkEnv: 'export ANTHROPIC_BASE_URL="http://localhost:8080/anthropic"',
  },
  gemini: {
    label: "Google Gemini",
    upstream: "https://generativelanguage.googleapis.com",
    sdkEnv: 'export OPENAI_BASE_URL="http://localhost:8080/gemini/v1beta/openai"',
  },
  openrouter: {
    label: "OpenRouter",
    upstream: "https://openrouter.ai/api",
    sdkEnv: 'export OPENAI_BASE_URL="http://localhost:8080/openrouter/v1"',
  },
};

const STAGE_ENV: Record<OnboardStage, { label: string; note: string; vars: string }> = {
  shadow: {
    label: "1. Watch Only (Shadow Mode)",
    note: "Recommended on Day 1. Zero payload mutation — measures token savings & web safety traps safely.",
    vars: `STENIX_MODE=shadow
STENIX_SAFE=flag
STENIX_STEP_CACHE=true
STENIX_FOLD=false`,
  },
  canary: {
    label: "2. 20% Canary A/B Check",
    note: "Send X-Stenix-Task header + POST /api/outcome to verify accuracy before full rollout.",
    vars: `STENIX_MODE=shadow
STENIX_CANARY_PCT=20
STENIX_SAFE=sanitize
STENIX_KEEP_ATTRS=data-testid,data-test`,
  },
  active: {
    label: "3. Full Active Protection",
    note: "Actively compacts payloads, protects KV prompt caches, and strips hidden DOM injections.",
    vars: `STENIX_MODE=active
STENIX_CANARY_PCT=0
STENIX_SAFE=sanitize
STENIX_UNTRUSTED_LABEL=true`,
  },
};

export function OnboardingSection() {
  const [provider, setProvider] = useState<OnboardProvider>("openai");
  const [stage, setStage] = useState<OnboardStage>("shadow");
  const [copiedId, setCopiedId] = useState<string | null>(null);
  const [auditOpen, setAuditOpen] = useState(false);

  const pCfg = ONBOARD_PROVIDERS[provider];
  const sCfg = STAGE_ENV[stage];
  const fullEnv = `UPSTREAM_URL=${pCfg.upstream}
${sCfg.vars}
PROXY_BIND_IP=127.0.0.1`;

  const verifyCmd =
    stage === "canary"
      ? `curl http://localhost:8080/readyz
# After task finishes, log task success for 95% Wilson CI check:
curl -X POST http://localhost:9090/api/outcome -H "Content-Type: application/json" -d '{"task_id":"t-101","success":true}'`
      : `curl http://localhost:8080/readyz
# Export audit report anytime (no prompt text stored):
curl "http://localhost:9090/api/report?format=csv" -o stenix-audit.csv`;

  const copyBlock = (id: string, text: string) => {
    navigator.clipboard.writeText(text);
    setCopiedId(id);
    setTimeout(() => setCopiedId(null), 1800);
  };

  return (
    <section id="onboarding" className="border-b border-white/[0.08] py-16 sm:py-24">
      <div className="mx-auto max-w-7xl px-4 sm:px-6">
        <div className="flex flex-col justify-between gap-6 lg:flex-row lg:items-end">
          <div className="min-w-0 max-w-2xl">
            <Badge
              variant="outline"
              className="border-indigo-400/30 bg-indigo-500/10 font-mono text-xs text-indigo-300"
            >
              FREE FOR EVERYONE • GUIDED ONBOARDING
            </Badge>
            <h2 className="mt-4 text-3xl font-semibold tracking-tight text-white sm:text-4xl">
              Go live in 5 minutes — pick your stack &amp; copy your setup.
            </h2>
            <p className="mt-3 text-zinc-400">
              Completely open-source and free to run anywhere (laptop, staging, or private VPC).
              No account, license key, or billing card required.
            </p>
          </div>
          <Button
            onClick={() => setAuditOpen(true)}
            className="shrink-0 bg-indigo-500 font-medium text-white shadow-lg shadow-indigo-500/20 hover:bg-indigo-400"
          >
            Open Interactive Setup Helper
          </Button>
        </div>

        <Card className="mt-10 border-white/10 bg-zinc-950/90 p-4 sm:p-6 lg:p-8">
          {/* Interactive Pickers */}
          <div className="grid gap-6 border-b border-white/[0.08] pb-6 lg:grid-cols-12">
            <div className="min-w-0 lg:col-span-5">
              <div className="mb-2 font-mono text-xs uppercase text-zinc-400">
                1. Choose AI Provider
              </div>
              <div className="grid grid-cols-2 gap-2">
                {(Object.keys(ONBOARD_PROVIDERS) as OnboardProvider[]).map((k) => (
                  <button
                    key={k}
                    type="button"
                    onClick={() => setProvider(k)}
                    className={`rounded-lg border px-3 py-2 text-left font-mono text-xs transition ${
                      provider === k
                        ? "border-indigo-400/50 bg-indigo-500/15 text-indigo-200"
                        : "border-white/10 bg-zinc-900/60 text-zinc-400 hover:text-zinc-200"
                    }`}
                  >
                    {ONBOARD_PROVIDERS[k].label}
                  </button>
                ))}
              </div>
            </div>

            <div className="min-w-0 lg:col-span-7">
              <div className="mb-2 font-mono text-xs uppercase text-zinc-400">
                2. Choose Rollout Stage
              </div>
              <div className="grid gap-2 sm:grid-cols-3">
                {(Object.keys(STAGE_ENV) as OnboardStage[]).map((k) => (
                  <button
                    key={k}
                    type="button"
                    onClick={() => setStage(k)}
                    className={`rounded-lg border px-3 py-2 text-left text-xs transition ${
                      stage === k
                        ? "border-indigo-400/50 bg-indigo-500/15 text-indigo-200"
                        : "border-white/10 bg-zinc-900/60 text-zinc-400 hover:text-zinc-200"
                    }`}
                  >
                    <div className="font-mono font-medium">{STAGE_ENV[k].label}</div>
                  </button>
                ))}
              </div>
              <p className="mt-2 text-xs text-zinc-400">{sCfg.note}</p>
            </div>
          </div>

          {/* 3 Copyable Onboarding Steps */}
          <div className="mt-6 grid gap-4 sm:gap-5 lg:grid-cols-3">
            <div className="min-w-0 rounded-xl border border-white/[0.08] bg-black/40 p-4">
              <div className="mb-2 flex items-center justify-between font-mono text-[11px] text-zinc-400">
                <span>STEP 1 • gateway/.env</span>
                <button
                  type="button"
                  onClick={() => copyBlock("env", fullEnv)}
                  className="inline-flex items-center gap-1 text-zinc-300 hover:text-white"
                >
                  {copiedId === "env" ? (
                    <Check className="h-3 w-3 text-sky-400" />
                  ) : (
                    <Copy className="h-3 w-3" />
                  )}
                  <span>{copiedId === "env" ? "Copied" : "Copy"}</span>
                </button>
              </div>
              <pre className="overflow-x-auto font-mono text-xs leading-relaxed text-indigo-200">
                {fullEnv}
              </pre>
            </div>

            <div className="min-w-0 rounded-xl border border-white/[0.08] bg-black/40 p-4">
              <div className="mb-2 flex items-center justify-between font-mono text-[11px] text-zinc-400">
                <span>STEP 2 • POINT YOUR AGENT SDK</span>
                <button
                  type="button"
                  onClick={() => copyBlock("sdk", pCfg.sdkEnv)}
                  className="inline-flex items-center gap-1 text-zinc-300 hover:text-white"
                >
                  {copiedId === "sdk" ? (
                    <Check className="h-3 w-3 text-sky-400" />
                  ) : (
                    <Copy className="h-3 w-3" />
                  )}
                  <span>{copiedId === "sdk" ? "Copied" : "Copy"}</span>
                </button>
              </div>
              <pre className="overflow-x-auto font-mono text-xs leading-relaxed text-sky-300">
                {pCfg.sdkEnv}
              </pre>
              <p className="mt-3 text-[11px] leading-relaxed text-zinc-400">
                Optional headers: <code className="text-zinc-200">X-Stenix-Session</code>{" "}
                (per-session drift tracking) &amp;{" "}
                <code className="text-zinc-200">X-Stenix-Task</code> (canary arm stickiness).
              </p>
            </div>

            <div className="min-w-0 rounded-xl border border-white/[0.08] bg-black/40 p-4">
              <div className="mb-2 flex items-center justify-between font-mono text-[11px] text-zinc-400">
                <span>STEP 3 • VERIFY &amp; EXPORT</span>
                <button
                  type="button"
                  onClick={() => copyBlock("verify", verifyCmd)}
                  className="inline-flex items-center gap-1 text-zinc-300 hover:text-white"
                >
                  {copiedId === "verify" ? (
                    <Check className="h-3 w-3 text-sky-400" />
                  ) : (
                    <Copy className="h-3 w-3" />
                  )}
                  <span>{copiedId === "verify" ? "Copied" : "Copy"}</span>
                </button>
              </div>
              <pre className="overflow-x-auto font-mono text-xs leading-relaxed text-zinc-300">
                {verifyCmd}
              </pre>
            </div>
          </div>
        </Card>
      </div>

      <ShadowAuditModal
        open={auditOpen}
        onClose={() => setAuditOpen(false)}
        monthlySpend={10000}
        avgTurns={14}
        estGrossSaved={5280}
        planLabel={STAGE_ENV[stage].label}
      />
    </section>
  );
}

export function FaqSection({ githubUrl }: { githubUrl: string }) {
  const faqs = [
    {
      q: "Will Stenix break my agent if a weird webpage or JSON payload arrives?",
      a: "No. On invalid JSON, payloads above 32 MB, folding timeouts, or any unexpected panic inside optimization, Stenix fails open immediately and forwards your exact original request untouched.",
    },
    {
      q: "Does Stenix store our prompts, customer PII, or webpages?",
      a: "Never. The embedded SQLite WAL database (stenix.db) persists counts, SHA-256 task/session hashes, byte/token counts, latency, and USD figures only—zero prompt or completion text is written to disk.",
    },
    {
      q: "What are the honest limits of web safety & dollar estimates?",
      a: "Stenix strips <style> and external stylesheets without running a headless browser, so class-based CSS hiding (like .sr-only) isn't detected—only inline styles, hidden attributes, invisible Unicode, and heuristic phrases. In Shadow Mode, USD savings are cache-mix estimates until verified against Canary ACTIVE vs. SHADOW task bills.",
    },
    {
      q: "Does local semantic folding slow down startup or require a GPU?",
      a: "By default STENIX_FOLD=false so Docker Compose boots in seconds with no 1 GB model download. You can opt in anytime with STENIX_FOLD=true and SKIP_MODEL_DOWNLOAD=false.",
    },
  ];

  return (
    <section id="faq" className="border-b border-white/[0.08] py-16 sm:py-24">
      <div className="mx-auto max-w-5xl px-4 sm:px-6">
        <div className="text-center">
          <Badge
            variant="outline"
            className="border-white/15 bg-white/[0.03] font-mono text-xs text-zinc-300"
          >
            FREQUENTLY ASKED QUESTIONS
          </Badge>
          <h2 className="mt-4 text-3xl font-semibold tracking-tight text-white">
            Transparent engineering answers, zero hype.
          </h2>
        </div>

        <div className="mt-12 grid gap-4 md:grid-cols-2">
          {faqs.map((item) => (
            <Card key={item.q} className="border-white/[0.08] bg-zinc-950/70 p-6">
              <h3 className="text-base font-medium text-white">{item.q}</h3>
              <p className="mt-2.5 text-sm leading-relaxed text-zinc-400">{item.a}</p>
            </Card>
          ))}
        </div>

        <div className="mt-12 flex flex-col items-center justify-between gap-4 rounded-2xl border border-indigo-400/25 bg-indigo-950/20 p-6 sm:flex-row">
          <div>
            <div className="text-lg font-medium text-white">
              Ready to benchmark Stenix on your agent codebase?
            </div>
            <p className="mt-1 text-sm text-zinc-400">
              Clone the open-core Go gateway + Next.js dashboard on GitHub and start in Shadow Mode.
            </p>
          </div>
          <Button
            asChild
            variant="outline"
            className="shrink-0 border-indigo-400/40 bg-indigo-500/15 text-indigo-200 hover:bg-indigo-500/25"
          >
            <a href={githubUrl} target="_blank" rel="noreferrer">
              <GitBranch className="mr-2 h-4 w-4" />
              View on GitHub
            </a>
          </Button>
        </div>
      </div>
    </section>
  );
}
