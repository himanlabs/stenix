"use client";

import { useCallback, useEffect, useState } from "react";
import Link from "next/link";
import { ArrowLeft, Download, Info, RefreshCw } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Switch } from "@/components/ui/switch";
import { KpiGrid } from "@/components/dashboard/kpi-grid";
import { RequestsTable } from "@/components/dashboard/requests-table";
import { CONTROL_URL, fetchControlStats, getReportUrl } from "@/lib/api";
import { DEMO_STATS } from "@/lib/demo-stats";
import type { StatsResponse } from "@/lib/types";

export default function ControlPlaneDashboard() {
  const [stats, setStats] = useState<StatsResponse>(DEMO_STATS);
  const [connected, setConnected] = useState<boolean>(false);
  const [autoRefresh, setAutoRefresh] = useState<boolean>(true);

  const refresh = useCallback(async () => {
    try {
      const data = await fetchControlStats();
      setStats(data);
      setConnected(true);
    } catch {
      setConnected(false);
    }
  }, []);

  useEffect(() => {
    refresh();
  }, [refresh]);

  useEffect(() => {
    if (!autoRefresh || !connected) return;
    const id = setInterval(refresh, 2000);
    return () => clearInterval(id);
  }, [autoRefresh, connected, refresh]);

  return (
    <div className="min-h-screen overflow-x-hidden bg-[#07080d] text-zinc-100">
      <header className="border-b border-white/[0.08] bg-[#0b0d14]/85 px-4 py-4 backdrop-blur-md sm:px-6">
        <div className="mx-auto flex max-w-7xl flex-col gap-3 sm:flex-row sm:flex-wrap sm:items-center sm:justify-between sm:gap-4">
          <div className="flex flex-wrap items-center gap-2.5 sm:gap-4">
            <Button asChild variant="ghost" size="sm" className="text-zinc-400 hover:text-white">
              <Link href="/">
                <ArrowLeft className="mr-1.5 h-4 w-4" />
                Back
              </Link>
            </Button>
            <div className="flex items-center gap-2.5">
              <div className="flex h-7 w-7 items-center justify-center rounded-md border border-indigo-400/35 bg-indigo-500/15 font-mono text-xs font-bold text-indigo-300">
                S/
              </div>
              <h1 className="text-base font-semibold text-white">Stenix Control Plane</h1>
            </div>
            <Badge
              variant="outline"
              className={
                connected
                  ? "border-indigo-400/35 bg-indigo-500/15 font-mono text-xs text-indigo-300"
                  : "border-sky-400/30 bg-sky-500/10 font-mono text-xs text-sky-300"
              }
            >
              {connected ? `LIVE (${CONTROL_URL})` : "DEMO PREVIEW (NO LOCAL GATEWAY)"}
            </Badge>
            <Badge
              variant="outline"
              className="border-white/15 bg-white/[0.03] font-mono text-[11px] text-zinc-300"
            >
              SAFE: {(stats.safe_mode ?? "flag").toUpperCase()}
            </Badge>
          </div>

          <div className="flex flex-wrap items-center gap-3">
            <div className="flex items-center gap-2 text-xs text-zinc-400">
              <span>Live Poll (2s)</span>
              <Switch checked={autoRefresh} onCheckedChange={setAutoRefresh} />
            </div>
            {connected && (
              <>
                <Button
                  asChild
                  size="sm"
                  variant="outline"
                  className="border-white/10 bg-white/[0.03] text-xs"
                >
                  <a href={getReportUrl("csv")} download>
                    <Download className="mr-1.5 h-3.5 w-3.5" />
                    CSV Report
                  </a>
                </Button>
                <Button
                  asChild
                  size="sm"
                  variant="outline"
                  className="border-white/10 bg-white/[0.03] text-xs"
                >
                  <a href={getReportUrl("json")} download>
                    <Download className="mr-1.5 h-3.5 w-3.5" />
                    JSON Report
                  </a>
                </Button>
              </>
            )}
            <Button
              size="sm"
              variant="outline"
              onClick={refresh}
              className="border-white/10 bg-white/[0.03] text-xs"
            >
              <RefreshCw className="mr-1.5 h-3.5 w-3.5" />
              {connected ? "Refresh" : "Connect Live"}
            </Button>
          </div>
        </div>
      </header>

      <main className="mx-auto max-w-7xl px-4 py-6 sm:px-6 sm:py-8">
        {!connected && (
          <div className="mb-6 flex flex-wrap items-center justify-between gap-3 rounded-xl border border-sky-400/25 bg-sky-950/20 px-4 py-3 text-xs text-sky-200">
            <div className="flex items-center gap-2">
              <Info className="h-4 w-4 shrink-0 text-sky-400" />
              <span>
                Showing realistic sample telemetry. Run{" "}
                <code className="rounded bg-black/40 px-1.5 py-0.5 font-mono">
                  cd gateway &amp;&amp; docker compose up -d
                </code>{" "}
                on your machine to stream live data from{" "}
                <code className="rounded bg-black/40 px-1.5 py-0.5 font-mono">{CONTROL_URL}</code>{" "}
                (or open the built-in gateway view at{" "}
                <code className="rounded bg-black/40 px-1.5 py-0.5 font-mono">
                  http://localhost:9090/dashboard
                </code>
                ).
              </span>
            </div>
            <Link
              href="/#onboarding"
              className="font-mono text-sky-300 underline hover:text-white"
            >
              5-Min Setup Guide →
            </Link>
          </div>
        )}
        <KpiGrid stats={stats} />
        <RequestsTable rows={stats.recent ?? []} />
      </main>
    </div>
  );
}
