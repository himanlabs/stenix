import Image from "next/image";
import Link from "next/link";
import { Activity, ArrowUpRight, FileSpreadsheet, Repeat, ShieldAlert } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";

export function DashboardShowcaseSection() {
  const highlights = [
    {
      icon: Activity,
      title: "Blended Cost & Cache Hit Rate",
      desc: "Tracks real provider prompt_tokens, cached_tokens, and model-aware USD saved without inflating figures when caching is already active.",
    },
    {
      icon: ShieldAlert,
      title: "Unique-Page Web Safety Logs",
      desc: "Separates hidden DOM drops (hidden, display:none), zero-width Unicode chars, and suspicious phrases—deduplicated across multi-turn history.",
    },
    {
      icon: Repeat,
      title: "Repeat Steps & Drift Alerts",
      desc: "Highlights app-side cache-breaking bugs (system_drift, tools_drift, prefix_mutation) alongside normalized repeat workflow rates.",
    },
    {
      icon: FileSpreadsheet,
      title: "Canary Rollback & CSV/JSON Export",
      desc: "Compares Active vs. Shadow task success with 95% Wilson CI alerts and exports zero-prompt audit reports in one click.",
    },
  ];

  return (
    <section id="dashboard-preview" className="border-b border-white/[0.08] py-16 sm:py-24">
      <div className="mx-auto max-w-7xl px-4 sm:px-6">
        <div className="flex flex-col justify-between gap-6 lg:flex-row lg:items-end">
          <div className="max-w-2xl">
            <Badge
              variant="outline"
              className="border-indigo-400/30 bg-indigo-500/10 font-mono text-xs text-indigo-300"
            >
              CONTROL PLANE TELEMETRY
            </Badge>
            <h2 className="mt-4 text-3xl font-semibold tracking-tight text-white sm:text-4xl">
              Full visibility into tokens, cache breaks &amp; safety — zero prompts saved.
            </h2>
            <p className="mt-3 text-zinc-400">
              Stenix ships an embedded dashboard right inside the Go gateway (
              <code className="font-mono text-xs text-zinc-200">:9090/dashboard</code>) plus this
              Next.js Control Plane (<code className="font-mono text-xs text-zinc-200">/dashboard</code>
              ). Every metric comes from counts and hashes in local SQLite WAL.
            </p>
          </div>

          <Button
            asChild
            variant="outline"
            className="shrink-0 border-indigo-400/35 bg-indigo-500/10 text-indigo-200 hover:bg-indigo-500/20"
          >
            <Link href="/dashboard">
              Open Interactive Demo
              <ArrowUpRight className="ml-1.5 h-4 w-4" />
            </Link>
          </Button>
        </div>

        {/* Browser Frame Screenshot */}
        <div className="mt-10 overflow-hidden rounded-2xl border border-white/15 bg-[#090b12] shadow-2xl shadow-indigo-950/30">
          <div className="flex flex-wrap items-center justify-between gap-2 border-b border-white/[0.08] bg-white/[0.02] px-3 py-3 sm:px-4">
            <div className="flex min-w-0 items-center gap-2">
              <span className="h-2.5 w-2.5 shrink-0 rounded-full bg-zinc-700" />
              <span className="h-2.5 w-2.5 shrink-0 rounded-full bg-zinc-700" />
              <span className="h-2.5 w-2.5 shrink-0 rounded-full bg-indigo-400/80" />
              <span className="ml-1 truncate rounded-md border border-white/[0.07] bg-black/40 px-2 py-0.5 font-mono text-[10px] text-zinc-400 sm:ml-2 sm:px-2.5 sm:text-[11px]">
                localhost:3000/dashboard • :9090/dashboard
              </span>
            </div>
            <Badge
              variant="outline"
              className="border-sky-400/30 bg-sky-500/10 font-mono text-[10px] text-sky-300"
            >
              SQLITE WAL • COUNTS &amp; HASHES ONLY
            </Badge>
          </div>

          <div className="relative bg-[#07080d] p-2 sm:p-3">
            <Image
              src="/dashboard-preview.png"
              alt="Stenix Control Plane Dashboard showing tokens saved, model-aware USD savings, KV-cache hit rate, web safety findings, repeat steps, cache-break detectors, canary success rate, and recent intercepted requests"
              width={1641}
              height={835}
              className="h-auto w-full rounded-lg border border-white/[0.06]"
              priority={false}
            />
          </div>
        </div>

        {/* 4 Walkthrough Callouts */}
        <div className="mt-8 grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
          {highlights.map((item) => {
            const Icon = item.icon;
            return (
              <Card key={item.title} className="border-white/[0.08] bg-[#0b0d14]/80 p-5">
                <div className="flex h-8 w-8 items-center justify-center rounded-md border border-indigo-400/25 bg-indigo-500/10 text-indigo-300">
                  <Icon className="h-4 w-4" />
                </div>
                <h3 className="mt-3 text-sm font-medium text-white">{item.title}</h3>
                <p className="mt-1.5 text-xs leading-relaxed text-zinc-400">{item.desc}</p>
              </Card>
            );
          })}
        </div>
      </div>
    </section>
  );
}
