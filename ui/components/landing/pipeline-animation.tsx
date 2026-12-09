"use client";

import { useEffect, useState } from "react";
import {
  Activity,
  Bot,
  Cpu,
  Database,
  Lock,
  Pause,
  Play,
  RotateCcw,
  ShieldCheck,
  Sparkles,
  Zap,
} from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";

type ScenarioId = "browser" | "crm";
type ModeId = "active" | "shadow";

interface ScenarioSpec {
  label: string;
  clientTag: string;
  rawLabel: string;
  prunedLabel: string;
  upstreamLabel: string;
  stage1Detail: string;
  stage2Detail: string;
  stage3Detail: string;
  telemetryDetail: string;
  packetSummaryRaw: string;
  packetSummaryPruned: string;
}

const SCENARIOS: Record<ScenarioId, ScenarioSpec> = {
  browser: {
    label: "Browser Agent (HTML + Hidden Trap)",
    clientTag: "Playwright / Browser Use",
    rawLabel: "48.2 KB Raw HTML",
    prunedLabel: "12.8 KB Clean DOM",
    upstreamLabel: "OpenAI / Anthropic",
    stage1Detail: "Sort tool keys • keep properties:{} & cache_control",
    stage2Detail: "Drop <script>, <style>, <svg>, display:none & zero-width chars",
    stage3Detail: "Hash normalized step • lock prefix for Turn 2+ cache hit",
    telemetryDetail: "tokens_saved: 8,842 • hidden_dropped: 1 • zero prompt text stored",
    packetSummaryRaw:
      "POST /openai/v1/chat/completions • 48,210B (scripts + SVG + display:none trap)",
    packetSummaryPruned:
      "POST /openai/v1/chat/completions • 12,840B (<input>, <button> kept • trap dropped)",
  },
  crm: {
    label: "CRM Copilot (JSON + Drift Check)",
    clientTag: "Internal Support Copilot",
    rawLabel: "18.4 KB Verbose JSON",
    prunedLabel: "6.1 KB Compact JSON",
    upstreamLabel: "Claude / Gemini",
    stage1Detail: "Unmarshal with exact 64-bit json.Number precision",
    stage2Detail: "Strip null, \"\", [], {} keys • keep valid schema fields",
    stage3Detail: "Alert system_drift if rotating timestamp breaks prompt cache",
    telemetryDetail: "tokens_saved: 3,075 • cache_breaks: 1 (system_drift) • zero prompt stored",
    packetSummaryRaw:
      "POST /anthropic/v1/messages • 18,400B (null fields + rotating prompt timestamp)",
    packetSummaryPruned:
      "POST /anthropic/v1/messages • 6,120B (compact JSON + exact 64-bit IDs + drift alert)",
  },
};

const STEP_LABELS = [
  {
    idx: 0,
    title: "1. UI / Agent Emits LLM Request",
    subtitle: "App sends full multi-turn context over standard SDK BASE_URL",
  },
  {
    idx: 1,
    title: "2. Stenix Runs Internal 3-Stage Pass (<1 ms)",
    subtitle: "Canonicalize tools, strip bloat/hidden DOM, check step & cache drift",
  },
  {
    idx: 2,
    title: "3. Upstream LLM Call & Unbuffered SSE",
    subtitle: "Forwards compacted (or raw Shadow) payload & streams tokens immediately",
  },
  {
    idx: 3,
    title: "4. Zero-Prompt Telemetry Flush (:9090)",
    subtitle: "usageTapReadCloser + SQLite WAL record counts, hashes & USD only",
  },
];

export function PipelineAnimationSection() {
  const [scenario, setScenario] = useState<ScenarioId>("browser");
  const [mode, setMode] = useState<ModeId>("active");
  const [step, setStep] = useState<number>(0);
  const [playing, setPlaying] = useState<boolean>(true);

  useEffect(() => {
    if (!playing) return;
    const timer = setInterval(() => {
      setStep((prev) => (prev + 1) % 4);
    }, 2200);
    return () => clearInterval(timer);
  }, [playing]);

  const sc = SCENARIOS[scenario];
  const upstreamWireText =
    mode === "shadow" ? `${sc.rawLabel} (untouched)` : `${sc.prunedLabel} (-73%)`;

  return (
    <section id="live-flow" className="border-b border-white/[0.08] py-16 sm:py-24">
      <div className="mx-auto max-w-7xl px-4 sm:px-6">
        {/* Header + Controls */}
        <div className="flex flex-col justify-between gap-6 lg:flex-row lg:items-end">
          <div className="max-w-2xl">
            <Badge
              variant="outline"
              className="border-indigo-400/30 bg-indigo-500/10 font-mono text-xs text-indigo-300"
            >
              INTERACTIVE ARCHITECTURE FLOW
            </Badge>
            <h2 className="mt-4 text-3xl font-semibold tracking-tight text-white sm:text-4xl">
              Watch how Stenix intercepts &amp; cleans an LLM call live.
            </h2>
            <p className="mt-3 text-zinc-400">
              See what happens inside the Go data plane between your agent UI and OpenAI,
              Anthropic, Gemini, or OpenRouter—both in{" "}
              <span className="text-sky-300">Shadow</span> and{" "}
              <span className="text-indigo-300">Active</span> modes.
            </p>
          </div>

          {/* Interactive Toggles */}
          <div className="flex flex-wrap items-center gap-2">
            {(Object.keys(SCENARIOS) as ScenarioId[]).map((key) => (
              <button
                key={key}
                type="button"
                onClick={() => {
                  setScenario(key);
                  setStep(0);
                }}
                className={`rounded-lg border px-3 py-1.5 font-mono text-xs transition ${
                  scenario === key
                    ? "border-indigo-400/50 bg-indigo-500/15 text-indigo-200"
                    : "border-white/10 bg-zinc-900/60 text-zinc-400 hover:text-zinc-200"
                }`}
              >
                {SCENARIOS[key].label}
              </button>
            ))}

            <div className="flex items-center rounded-lg border border-white/10 bg-zinc-950 p-0.5 font-mono text-xs">
              <button
                type="button"
                onClick={() => setMode("active")}
                className={`rounded-md px-2.5 py-1 transition ${
                  mode === "active"
                    ? "bg-indigo-500 font-medium text-white"
                    : "text-zinc-400 hover:text-white"
                }`}
              >
                ACTIVE
              </button>
              <button
                type="button"
                onClick={() => setMode("shadow")}
                className={`rounded-md px-2.5 py-1 transition ${
                  mode === "shadow"
                    ? "bg-sky-500/25 font-medium text-sky-200"
                    : "text-zinc-400 hover:text-white"
                }`}
              >
                SHADOW
              </button>
            </div>

            <Button
              size="sm"
              variant="outline"
              onClick={() => setPlaying((p) => !p)}
              className="border-white/15 bg-white/[0.03] font-mono text-xs text-zinc-200 hover:bg-white/[0.08]"
            >
              {playing ? (
                <>
                  <Pause className="mr-1.5 h-3.5 w-3.5" />
                  Pause
                </>
              ) : (
                <>
                  <Play className="mr-1.5 h-3.5 w-3.5" />
                  Play
                </>
              )}
            </Button>

            <Button
              size="sm"
              variant="ghost"
              onClick={() => {
                setStep(0);
                setPlaying(true);
              }}
              aria-label="Replay request animation"
              className="text-zinc-400 hover:text-white"
            >
              <RotateCcw className="h-3.5 w-3.5" />
            </Button>
          </div>
        </div>

        {/* Animated Circuit Stage */}
        <Card className="relative mt-8 overflow-hidden border-white/10 bg-[#0b0d14]/95 p-4 shadow-2xl shadow-indigo-950/25 sm:mt-10 sm:p-6 lg:p-8">
          <div className="bg-dot-grid pointer-events-none absolute inset-0 opacity-35" />

          {/* Main 3-Node Flow */}
          <div className="relative grid items-stretch gap-2 lg:grid-cols-11 lg:gap-4">
            {/* Node 1: Agent / UI */}
            <div
              onClick={() => {
                setPlaying(false);
                setStep(0);
              }}
              className={`min-w-0 cursor-pointer rounded-xl border p-4 transition-all duration-300 sm:p-5 lg:col-span-3 ${
                step === 0
                  ? "border-sky-400/70 bg-sky-950/25 shadow-lg shadow-sky-500/15"
                  : "border-white/10 bg-zinc-950/80 hover:border-white/20"
              }`}
            >
              <div className="flex items-center justify-between">
                <div className="flex h-9 w-9 items-center justify-center rounded-lg border border-sky-400/30 bg-sky-500/10 text-sky-300">
                  <Bot className="h-4 w-4" />
                </div>
                <Badge
                  variant="outline"
                  className="border-sky-400/30 bg-sky-500/10 font-mono text-[10px] text-sky-300"
                >
                  STEP 1 • APP / UI
                </Badge>
              </div>
              <h3 className="mt-4 text-sm font-semibold text-white">{sc.clientTag}</h3>
              <p className="mt-1 font-mono text-xs text-zinc-400">{sc.rawLabel}</p>
              <div className="mt-4 rounded-lg border border-white/[0.07] bg-black/40 p-2.5 font-mono text-[11px] text-zinc-300">
                1-line SDK swap → <span className="text-sky-300">:8080</span>
              </div>
            </div>

            {/* Mobile Vertical Connector 1 -> 2 */}
            <div className="flex flex-col items-center justify-center py-1 lg:hidden">
              <svg viewBox="0 0 16 28" className="h-6 w-4">
                <line
                  x1="8"
                  y1="2"
                  x2="8"
                  y2="22"
                  stroke={step <= 1 ? "#38bdf8" : "rgba(56,189,248,0.35)"}
                  strokeWidth="2.5"
                  strokeDasharray="5 6"
                  className={step <= 1 ? "animate-flow-dash-slow" : ""}
                />
                <polygon
                  points="4,20 8,27 12,20"
                  fill={step <= 1 ? "#38bdf8" : "rgba(255,255,255,0.25)"}
                />
              </svg>
            </div>

            {/* Desktop Horizontal Connector 1 -> 2 */}
            <div className="hidden items-center justify-center lg:col-span-1 lg:flex">
              <div className="flex w-full flex-col items-center gap-1">
                <span className="font-mono text-[10px] text-zinc-500">raw</span>
                <svg viewBox="0 0 80 16" className="h-4 w-full overflow-visible">
                  <line
                    x1="2"
                    y1="8"
                    x2="72"
                    y2="8"
                    stroke="rgba(255,255,255,0.12)"
                    strokeWidth="2"
                    strokeLinecap="round"
                  />
                  <line
                    x1="2"
                    y1="8"
                    x2="72"
                    y2="8"
                    stroke={step <= 1 ? "#38bdf8" : "rgba(56,189,248,0.35)"}
                    strokeWidth="2.5"
                    strokeDasharray="8 10"
                    strokeLinecap="round"
                    className={step <= 1 ? "animate-flow-dash" : ""}
                  />
                  <polygon
                    points="70,4 78,8 70,12"
                    fill={step <= 1 ? "#38bdf8" : "rgba(255,255,255,0.25)"}
                  />
                </svg>
              </div>
            </div>

            {/* Node 2: Stenix Internal Pipeline */}
            <div
              onClick={() => {
                setPlaying(false);
                setStep(1);
              }}
              className={`min-w-0 cursor-pointer rounded-xl border p-4 transition-all duration-300 sm:p-5 lg:col-span-4 ${
                step === 1
                  ? "border-indigo-400/80 bg-indigo-950/30 shadow-xl shadow-indigo-500/20"
                  : "border-white/10 bg-zinc-950/85 hover:border-white/20"
              }`}
            >
              <div className="flex items-center justify-between">
                <div className="flex items-center gap-2.5">
                  <div className="flex h-9 w-9 items-center justify-center rounded-lg border border-indigo-400/35 bg-indigo-500/15 text-indigo-300">
                    <Cpu className="h-4 w-4" />
                  </div>
                  <div>
                    <div className="text-sm font-semibold text-white">Stenix Gateway (:8080)</div>
                    <div className="font-mono text-[10px] text-indigo-300">
                      {mode === "shadow" ? "MODE: SHADOW (AUDIT)" : "MODE: ACTIVE + SANITIZE"}
                    </div>
                  </div>
                </div>
                <Badge
                  variant="outline"
                  className="border-indigo-400/30 bg-indigo-500/10 font-mono text-[10px] text-indigo-200"
                >
                  &lt; 1 ms
                </Badge>
              </div>

              {/* Internal sub-stages */}
              <div className="mt-4 space-y-2 font-mono text-[11px]">
                <div
                  className={`rounded-md border px-2.5 py-1.5 transition ${
                    step === 1
                      ? "border-indigo-400/40 bg-indigo-500/10 text-indigo-100"
                      : "border-white/[0.06] bg-black/35 text-zinc-400"
                  }`}
                >
                  <span className="text-indigo-300">S1:</span> {sc.stage1Detail}
                </div>
                <div
                  className={`rounded-md border px-2.5 py-1.5 transition ${
                    step === 1
                      ? "border-sky-400/40 bg-sky-500/10 text-sky-100"
                      : "border-white/[0.06] bg-black/35 text-zinc-400"
                  }`}
                >
                  <span className="text-sky-300">S2:</span> {sc.stage2Detail}
                </div>
                <div
                  className={`rounded-md border px-2.5 py-1.5 transition ${
                    step === 1
                      ? "border-violet-400/40 bg-violet-500/10 text-violet-100"
                      : "border-white/[0.06] bg-black/35 text-zinc-400"
                  }`}
                >
                  <span className="text-violet-300">S3:</span> {sc.stage3Detail}
                </div>
              </div>
            </div>

            {/* Mobile Vertical Connector 2 -> 3 */}
            <div className="flex flex-col items-center justify-center py-1 lg:hidden">
              <svg viewBox="0 0 16 28" className="h-6 w-4">
                <line
                  x1="8"
                  y1="2"
                  x2="8"
                  y2="22"
                  stroke={step === 2 ? "#818cf8" : "rgba(129,140,248,0.35)"}
                  strokeWidth="2.5"
                  strokeDasharray="5 6"
                  className={step === 2 ? "animate-flow-dash-slow" : ""}
                />
                <polygon
                  points="4,20 8,27 12,20"
                  fill={step === 2 ? "#818cf8" : "rgba(255,255,255,0.25)"}
                />
              </svg>
            </div>

            {/* Desktop Horizontal Connector 2 -> 3 */}
            <div className="hidden items-center justify-center lg:col-span-1 lg:flex">
              <div className="flex w-full flex-col items-center gap-1">
                <span className="font-mono text-[10px] text-indigo-300">
                  {mode === "shadow" ? "raw" : "clean"}
                </span>
                <svg viewBox="0 0 80 16" className="h-4 w-full overflow-visible">
                  <line
                    x1="2"
                    y1="8"
                    x2="72"
                    y2="8"
                    stroke="rgba(255,255,255,0.12)"
                    strokeWidth="2"
                    strokeLinecap="round"
                  />
                  <line
                    x1="2"
                    y1="8"
                    x2="72"
                    y2="8"
                    stroke={step === 2 ? "#818cf8" : "rgba(129,140,248,0.35)"}
                    strokeWidth="2.5"
                    strokeDasharray="8 10"
                    strokeLinecap="round"
                    className={step === 2 ? "animate-flow-dash" : ""}
                  />
                  <polygon
                    points="70,4 78,8 70,12"
                    fill={step === 2 ? "#818cf8" : "rgba(255,255,255,0.25)"}
                  />
                </svg>
              </div>
            </div>

            {/* Node 3: Upstream LLM */}
            <div
              onClick={() => {
                setPlaying(false);
                setStep(2);
              }}
              className={`min-w-0 cursor-pointer rounded-xl border p-4 transition-all duration-300 sm:p-5 lg:col-span-2 ${
                step === 2
                  ? "border-indigo-400/70 bg-indigo-950/25 shadow-lg shadow-indigo-500/15"
                  : "border-white/10 bg-zinc-950/80 hover:border-white/20"
              }`}
            >
              <div className="flex items-center justify-between">
                <div className="flex h-9 w-9 items-center justify-center rounded-lg border border-indigo-400/30 bg-indigo-500/10 text-indigo-300">
                  <Sparkles className="h-4 w-4" />
                </div>
                <Badge
                  variant="outline"
                  className="border-white/15 bg-white/[0.03] font-mono text-[10px] text-zinc-300"
                >
                  STEP 3 • LLM
                </Badge>
              </div>
              <h3 className="mt-4 text-sm font-semibold text-white">{sc.upstreamLabel}</h3>
              <p className="mt-1 font-mono text-xs text-sky-300">{upstreamWireText}</p>
              <div className="mt-4 flex items-center gap-1.5 rounded-lg border border-white/[0.07] bg-black/40 p-2.5 font-mono text-[10px] text-zinc-300">
                <Zap className="h-3.5 w-3.5 shrink-0 text-sky-400" />
                <span>Unbuffered SSE back</span>
              </div>
            </div>
          </div>

          {/* Vertical Telemetry Connector + SQLite Store Row */}
          <div className="relative mt-3 flex flex-col items-center lg:mt-4">
            <svg viewBox="0 0 16 32" className="h-6 w-4 lg:h-7">
              <line
                x1="8"
                y1="2"
                x2="8"
                y2="28"
                stroke={step === 3 ? "#818cf8" : "rgba(255,255,255,0.16)"}
                strokeWidth="2"
                strokeDasharray="5 6"
                className={step === 3 ? "animate-flow-dash-slow" : ""}
              />
            </svg>

            <div
              onClick={() => {
                setPlaying(false);
                setStep(3);
              }}
              className={`w-full cursor-pointer rounded-xl border p-4 transition-all duration-300 ${
                step === 3
                  ? "border-indigo-400/70 bg-indigo-950/25 shadow-lg shadow-indigo-500/15"
                  : "border-white/10 bg-zinc-950/85 hover:border-white/20"
              }`}
            >
              <div className="flex flex-wrap items-center justify-between gap-3">
                <div className="flex items-center gap-3">
                  <div className="flex h-8 w-8 items-center justify-center rounded-lg border border-indigo-400/30 bg-indigo-500/10 text-indigo-300">
                    <Database className="h-4 w-4" />
                  </div>
                  <div>
                    <div className="flex items-center gap-2 text-sm font-medium text-white">
                      <span>STEP 4 • Control Plane &amp; SQLite WAL (:9090)</span>
                      <span className="inline-flex items-center gap-1 rounded bg-indigo-500/15 px-2 py-0.5 font-mono text-[10px] text-indigo-200">
                        <Lock className="h-3 w-3" />
                        Zero Prompt Stored
                      </span>
                    </div>
                    <p className="mt-0.5 font-mono text-xs text-zinc-400">{sc.telemetryDetail}</p>
                  </div>
                </div>

                <div className="flex items-center gap-2 font-mono text-[11px] text-sky-300">
                  <ShieldCheck className="h-4 w-4" />
                  <span>Fail-open recover() armed</span>
                </div>
              </div>
            </div>
          </div>

          {/* Live Step Bar + Packet Inspector Footer */}
          <div className="relative mt-6 grid gap-3 border-t border-white/[0.08] pt-5 md:grid-cols-4">
            {STEP_LABELS.map((item) => (
              <button
                key={item.idx}
                type="button"
                onClick={() => {
                  setPlaying(false);
                  setStep(item.idx);
                }}
                className={`rounded-lg border p-3 text-left transition ${
                  step === item.idx
                    ? "border-indigo-400/50 bg-indigo-500/10"
                    : "border-white/[0.06] bg-white/[0.02] hover:border-white/15"
                }`}
              >
                <div
                  className={`font-mono text-[11px] font-medium ${
                    step === item.idx ? "text-indigo-200" : "text-zinc-300"
                  }`}
                >
                  {item.title}
                </div>
                <div className="mt-1 text-[11px] leading-snug text-zinc-400">{item.subtitle}</div>
              </button>
            ))}
          </div>

          <div className="relative mt-4 flex flex-wrap items-center justify-between gap-2 rounded-lg border border-white/[0.07] bg-black/50 px-3.5 py-2.5 font-mono text-[11px] sm:px-4 sm:text-xs">
            <div className="flex min-w-0 items-start gap-2 text-zinc-300 sm:items-center">
              <Activity className="mt-0.5 h-3.5 w-3.5 shrink-0 text-indigo-400 sm:mt-0" />
              <span className="min-w-0 break-words">
                <span className="text-zinc-500">WIRE: </span>
                <span className={mode === "active" && step >= 1 ? "text-sky-300" : "text-zinc-300"}>
                  {mode === "active" && step >= 1 ? sc.packetSummaryPruned : sc.packetSummaryRaw}
                </span>
              </span>
            </div>
            <span className="text-[11px] text-zinc-500">Tap any step to inspect</span>
          </div>
        </Card>
      </div>
    </section>
  );
}
