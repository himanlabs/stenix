"use client";

import { useState } from "react";
import Link from "next/link";
import {
  ArrowRight,
  Check,
  Copy,
  ShieldCheck,
  Sparkles,
  Terminal,
  Zap,
} from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";

const PRESETS = {
  dom: {
    label: "Checkout DOM",
    origBytes: 392,
    prunedBytes: 121,
    origTokens: 98,
    prunedTokens: 30,
    latency: "0.4 ms",
    cacheStatus: "KV Prefix Locked (Immutable)",
    raw: `<html>
  <head>
    <script>window.analytics={track:function(){}};</script>
    <style>.container{display:flex;padding:24px}</style>
  </head>
  <body>
    <div class="wrapper-8812" data-tracking="abc">
      <input type="email" placeholder="Work email" />
      <button id="pay-now" class="btn-lg">Complete Purchase</button>
      <svg viewBox="0 0 24 24"><path d="M12 2L2 22h20L12 2z"/></svg>
    </div>
  </body>
</html>`,
    pruned: `<html><body><div><input type="email" placeholder="Work email"/><button id="pay-now">Complete Purchase</button></div></body></html>`,
  },
  json: {
    label: "Bloated Tool JSON",
    origBytes: 243,
    prunedBytes: 72,
    origTokens: 61,
    prunedTokens: 18,
    latency: "0.3 ms",
    cacheStatus: "Canonical Keys Sorted",
    raw: `{
  "order_id": "9912",
  "status": "paid",
  "notes": null,
  "coupon": "",
  "metadata": {},
  "tags": [],
  "shipping_override": null,
  "items": [
    { "sku": "SKU-44", "qty": 1, "gift_msg": null, "custom_fields": {} }
  ]
}`,
    pruned: `{"items":[{"qty":1,"sku":"SKU-44"}],"order_id":"9912","status":"paid"}`,
  },
  fold: {
    label: "12-Turn Agent Loop",
    origBytes: 14820,
    prunedBytes: 4210,
    origTokens: 3705,
    prunedTokens: 1052,
    latency: "Cached Fold",
    cacheStatus: "Chunked Turns 1–6 Folded • Tool Pairs Intact",
    raw: `[Turns 1..9: 11,400 bytes of resolved file reads, stack traces, and tool calls]
...
Turn 10 (assistant): "Checking compacted state..."
Turn 11 (user): "Confirm the button ID and order status."
Turn 12 (user): "Reply in one short sentence."`,
    pruned: `[STENIX COMPACTED STATE SUMMARY]
• Order 9912 status verified as "paid" (SKU-44, qty 1).
• Checkout DOM inspected; active submit selector is button#pay-now.
---
[Recent turns kept verbatim with tool_call / tool_result pairs intact]`,
  },
};

export function HeroSandbox() {
  const [copied, setCopied] = useState(false);
  const [presetKey, setPresetKey] = useState<keyof typeof PRESETS>("dom");
  const preset = PRESETS[presetKey];
  const savedPct = Math.round(
    ((preset.origTokens - preset.prunedTokens) / preset.origTokens) * 100
  );

  const copyEnv = () => {
    navigator.clipboard.writeText('export OPENAI_BASE_URL="http://localhost:8080/v1"');
    setCopied(true);
    setTimeout(() => setCopied(false), 1800);
  };

  return (
    <section className="relative overflow-hidden border-b border-white/[0.08] pt-24 pb-20">
      <div className="hero-glow pointer-events-none absolute inset-0" />
      <div className="bg-dot-grid pointer-events-none absolute inset-0 opacity-60" />

      <div className="relative mx-auto max-w-7xl px-6">
        <div className="grid items-center gap-12 lg:grid-cols-12">
          {/* Left Column: Value Proposition */}
          <div className="lg:col-span-6">
            <div className="mb-6 inline-flex items-center gap-2 rounded-full border border-emerald-500/25 bg-emerald-500/10 px-3.5 py-1 text-xs font-medium text-emerald-300">
              <Sparkles className="h-3.5 w-3.5" />
              <span>Self-Hosted Go Gateway • Zero Data Egress</span>
            </div>

            <h1 className="text-4xl font-semibold tracking-tight text-white sm:text-6xl sm:leading-[1.08]">
              Lossless shorthand for{" "}
              <span className="bg-gradient-to-r from-emerald-300 via-teal-200 to-sky-300 bg-clip-text text-transparent">
                autonomous agents.
              </span>
            </h1>

            <p className="mt-6 max-w-xl text-base leading-relaxed text-zinc-400 sm:text-lg">
              Autonomous agents burn 60–80% of their LLM bill re-sending bloated DOM trees,{" "}
              <code className="font-mono text-sm text-zinc-200">null</code> JSON keys, and broken
              prompt caches. Stenix sits inside your VPC and cuts token spend in{" "}
              <span className="font-medium text-zinc-100">&lt;1 millisecond</span>.
            </p>

            {/* 1-Line Integration Snippet */}
            <div className="mt-8 flex max-w-lg items-center justify-between rounded-xl border border-white/10 bg-zinc-900/80 px-4 py-3 font-mono text-xs text-zinc-300 backdrop-blur-md">
              <div className="flex items-center gap-2.5 overflow-x-auto">
                <Terminal className="h-4 w-4 shrink-0 text-emerald-400" />
                <span className="whitespace-nowrap">
                  <span className="text-zinc-500">export</span> OPENAI_BASE_URL=
                  <span className="text-emerald-300">&quot;http://localhost:8080/v1&quot;</span>
                </span>
              </div>
              <button
                onClick={copyEnv}
                className="ml-3 rounded-md p-1.5 text-zinc-400 transition hover:bg-white/10 hover:text-white"
                aria-label="Copy environment variable"
              >
                {copied ? (
                  <Check className="h-4 w-4 text-emerald-400" />
                ) : (
                  <Copy className="h-4 w-4" />
                )}
              </button>
            </div>

            {/* CTAs */}
            <div className="mt-8 flex flex-wrap items-center gap-4">
              <Button
                asChild
                size="lg"
                className="bg-emerald-400 font-medium text-zinc-950 hover:bg-emerald-300"
              >
                <Link href="/dashboard">
                  Open Live Control Plane
                  <ArrowRight className="ml-2 h-4 w-4" />
                </Link>
              </Button>
              <Button
                asChild
                size="lg"
                variant="outline"
                className="border-white/15 bg-white/[0.03] text-zinc-200 hover:bg-white/[0.08]"
              >
                <a href="#calculator">Calculate Savings</a>
              </Button>
            </div>

            {/* Trust Strip */}
            <div className="mt-10 grid grid-cols-3 gap-6 border-t border-white/[0.08] pt-6">
              <div>
                <div className="font-mono text-2xl font-semibold tabular-nums text-white">
                  40–65%
                </div>
                <div className="mt-0.5 text-xs text-zinc-400">Input Token Reduction</div>
              </div>
              <div>
                <div className="font-mono text-2xl font-semibold tabular-nums text-emerald-400">
                  &lt; 1.0 ms
                </div>
                <div className="mt-0.5 text-xs text-zinc-400">Deterministic Overhead</div>
              </div>
              <div>
                <div className="font-mono text-2xl font-semibold tabular-nums text-white">
                  100%
                </div>
                <div className="mt-0.5 text-xs text-zinc-400">In-VPC Data Privacy</div>
              </div>
            </div>
          </div>

          {/* Right Column: Live Interactive Payload Inspector */}
          <div className="lg:col-span-6">
            <Card className="overflow-hidden border-white/10 bg-zinc-950/90 shadow-2xl shadow-emerald-950/20 backdrop-blur-xl">
              {/* Window Top Bar */}
              <div className="flex flex-wrap items-center justify-between gap-2 border-b border-white/[0.08] bg-white/[0.02] px-4 py-3">
                <div className="flex items-center gap-2">
                  <span className="h-2.5 w-2.5 rounded-full bg-zinc-700" />
                  <span className="h-2.5 w-2.5 rounded-full bg-zinc-700" />
                  <span className="h-2.5 w-2.5 rounded-full bg-emerald-500/80" />
                  <span className="ml-2 font-mono text-xs text-zinc-400">
                    stenix-engine • live inspector
                  </span>
                </div>
                <Badge
                  variant="outline"
                  className="border-emerald-500/30 bg-emerald-500/10 font-mono text-[11px] text-emerald-300"
                >
                  -{savedPct}% TOKENS ({preset.latency})
                </Badge>
              </div>

              {/* Preset Selector */}
              <div className="flex flex-wrap gap-1.5 border-b border-white/[0.08] bg-zinc-900/40 px-4 py-2.5">
                {(Object.keys(PRESETS) as Array<keyof typeof PRESETS>).map((key) => (
                  <button
                    key={key}
                    onClick={() => setPresetKey(key)}
                    className={`rounded-md px-3 py-1 font-mono text-xs transition ${
                      presetKey === key
                        ? "bg-white/10 font-medium text-white"
                        : "text-zinc-400 hover:text-zinc-200"
                    }`}
                  >
                    {PRESETS[key].label}
                  </button>
                ))}
              </div>

              {/* Before / After Tabs */}
              <Tabs defaultValue="diff" className="p-4">
                <div className="mb-3 flex items-center justify-between">
                  <TabsList className="bg-zinc-900">
                    <TabsTrigger value="diff" className="font-mono text-xs">
                      Optimized Output
                    </TabsTrigger>
                    <TabsTrigger value="raw" className="font-mono text-xs">
                      Raw Agent Input
                    </TabsTrigger>
                  </TabsList>
                  <span className="font-mono text-xs text-zinc-400 tabular-nums">
                    {preset.origBytes}B →{" "}
                    <span className="font-semibold text-emerald-400">{preset.prunedBytes}B</span>
                  </span>
                </div>

                <TabsContent value="diff" className="mt-0">
                  <pre className="h-56 overflow-auto rounded-lg border border-emerald-500/20 bg-emerald-950/10 p-4 font-mono text-xs leading-relaxed text-emerald-200">
                    {preset.pruned}
                  </pre>
                </TabsContent>

                <TabsContent value="raw" className="mt-0">
                  <pre className="h-56 overflow-auto rounded-lg border border-white/10 bg-zinc-900/70 p-4 font-mono text-xs leading-relaxed text-zinc-400">
                    {preset.raw}
                  </pre>
                </TabsContent>
              </Tabs>

              {/* Telemetry Footer */}
              <div className="flex flex-wrap items-center justify-between gap-2 border-t border-white/[0.08] bg-white/[0.02] px-4 py-3 font-mono text-[11px] text-zinc-400">
                <div className="flex items-center gap-1.5 text-emerald-300">
                  <ShieldCheck className="h-3.5 w-3.5" />
                  <span>{preset.cacheStatus}</span>
                </div>
                <div className="flex items-center gap-1.5">
                  <Zap className="h-3.5 w-3.5 text-sky-400" />
                  <span>
                    {preset.origTokens} → {preset.prunedTokens} prompt tokens
                  </span>
                </div>
              </div>
            </Card>
          </div>
        </div>
      </div>
    </section>
  );
}
