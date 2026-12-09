"use client";

import { useCallback, useEffect, useState } from "react";
import Link from "next/link";
import { ArrowLeft, Download, RefreshCw } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Switch } from "@/components/ui/switch";
import { KpiGrid } from "@/components/dashboard/kpi-grid";
import { RequestsTable } from "@/components/dashboard/requests-table";
import { CONTROL_URL, fetchControlStats, getReportUrl } from "@/lib/api";
import type { StatsResponse } from "@/lib/types";

export default function ControlPlaneDashboard() {
  const [stats, setStats] = useState<StatsResponse | null>(null);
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
    if (!autoRefresh) return;
    const id = setInterval(refresh, 2000);
    return () => clearInterval(id);
  }, [autoRefresh, refresh]);

  return (
    <div className="min-h-screen bg-[#060608] text-zinc-100">
      <header className="border-b border-white/[0.08] bg-zinc-950/80 px-6 py-4 backdrop-blur-md">
        <div className="mx-auto flex max-w-7xl flex-wrap items-center justify-between gap-4">
          <div className="flex items-center gap-4">
            <Button asChild variant="ghost" size="sm" className="text-zinc-400 hover:text-white">
              <Link href="/">
                <ArrowLeft className="mr-1.5 h-4 w-4" />
                Back
              </Link>
            </Button>
            <div className="flex items-center gap-2.5">
              <div className="flex h-7 w-7 items-center justify-center rounded-md border border-emerald-400/30 bg-emerald-400/10 font-mono text-xs font-bold text-emerald-300">
                S/
              </div>
              <h1 className="text-base font-semibold text-white">Stenix Control Plane</h1>
            </div>
            <Badge
              variant="outline"
              className={
                connected
                  ? "border-emerald-500/30 bg-emerald-500/10 font-mono text-xs text-emerald-300"
                  : "border-amber-500/30 bg-amber-500/10 font-mono text-xs text-amber-300"
              }
            >
              {connected ? `CONNECTED (${CONTROL_URL})` : "OFFLINE — START DOCKER GATEWAY"}
            </Badge>
            {connected && (
              <Badge
                variant="outline"
                className="border-white/15 bg-white/[0.03] font-mono text-[11px] text-zinc-300"
              >
                SAFE: {(stats?.safe_mode ?? "flag").toUpperCase()}
              </Badge>
            )}
          </div>

          <div className="flex flex-wrap items-center gap-3">
            <div className="flex items-center gap-2 text-xs text-zinc-400">
              <span>Live Poll (2s)</span>
              <Switch checked={autoRefresh} onCheckedChange={setAutoRefresh} />
            </div>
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
            <Button
              size="sm"
              variant="outline"
              onClick={refresh}
              className="border-white/10 bg-white/[0.03] text-xs"
            >
              <RefreshCw className="mr-1.5 h-3.5 w-3.5" />
              Refresh
            </Button>
          </div>
        </div>
      </header>

      <main className="mx-auto max-w-7xl px-6 py-8">
        <KpiGrid stats={stats} />
        <RequestsTable rows={stats?.recent ?? []} />
      </main>
    </div>
  );
}
