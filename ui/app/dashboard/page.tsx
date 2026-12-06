"use client";

import { useCallback, useEffect, useState } from "react";
import Link from "next/link";
import { ArrowLeft, RefreshCw, Repeat, ShieldAlert, ShieldCheck } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { Switch } from "@/components/ui/switch";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";

interface MetricEvent {
  request_id?: string;
  timestamp: string;
  path: string;
  provider?: string;
  model?: string;
  mode: string;
  orig_bytes: number;
  pruned_bytes: number;
  tokens_saved: number;
  prompt_tokens?: number;
  cached_tokens?: number;
  completion_tokens?: number;
  billed_usd?: number;
  pruning_saved_usd?: number;
  cache_saved_usd?: number;
  overhead_ms: number;
  folded: boolean;
  hidden_found?: number;
  hidden_dropped?: number;
  invisible_chars?: number;
  suspicious_phrases?: number;
  fallbacks?: number;
  repeat_step?: boolean;
  repeat_saved_usd?: number;
}

interface StatsResponse {
  total_requests: number;
  total_tokens_saved: number;
  est_dollars_saved: number;
  pruning_saved_usd?: number;
  cache_saved_usd?: number;
  provider_billed_usd?: number;
  total_prompt_tokens?: number;
  total_cached_tokens?: number;
  cache_hit_pct?: number;
  reduction_pct: number;
  avg_overhead_ms: number;
  total_hidden_found?: number;
  total_hidden_dropped?: number;
  total_invisible_chars?: number;
  total_suspicious_phrases?: number;
  total_safety_fallbacks?: number;
  total_repeat_steps?: number;
  repeat_step_pct?: number;
  repeat_saved_usd?: number;
  safe_mode?: string;
  untrusted_label?: boolean;
  drop_aria_hidden?: boolean;
  step_cache_enabled?: boolean;
  recent: MetricEvent[] | null;
}

const CONTROL_URL =
  process.env.NEXT_PUBLIC_STENIX_CONTROL_URL ||
  process.env.NEXT_PUBLIC_STENO_CONTROL_URL ||
  "http://localhost:9090";

export default function ControlPlaneDashboard() {
  const [stats, setStats] = useState<StatsResponse | null>(null);
  const [connected, setConnected] = useState<boolean>(false);
  const [autoRefresh, setAutoRefresh] = useState<boolean>(true);

  const fetchStats = useCallback(async () => {
    try {
      const res = await fetch(`${CONTROL_URL}/api/stats`, { cache: "no-store" });
      if (!res.ok) throw new Error("Failed");
      const data: StatsResponse = await res.json();
      setStats(data);
      setConnected(true);
    } catch {
      setConnected(false);
    }
  }, []);

  useEffect(() => {
    fetchStats();
    if (!autoRefresh) return;
    const id = setInterval(fetchStats, 2000);
    return () => clearInterval(id);
  }, [autoRefresh, fetchStats]);

  const rows = stats?.recent ?? [];
  const totalSafetyFlags =
    (stats?.total_hidden_found ?? 0) +
    (stats?.total_invisible_chars ?? 0) +
    (stats?.total_suspicious_phrases ?? 0);

  return (
    <div className="min-h-screen bg-[#060608] text-zinc-100">
      {/* Top Bar */}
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

          <div className="flex items-center gap-4">
            <div className="flex items-center gap-2 text-xs text-zinc-400">
              <span>Live Poll (2s)</span>
              <Switch checked={autoRefresh} onCheckedChange={setAutoRefresh} />
            </div>
            <Button
              size="sm"
              variant="outline"
              onClick={fetchStats}
              className="border-white/10 bg-white/[0.03] text-xs"
            >
              <RefreshCw className="mr-1.5 h-3.5 w-3.5" />
              Refresh
            </Button>
          </div>
        </div>
      </header>

      {/* Main Metrics */}
      <main className="mx-auto max-w-7xl px-6 py-8">
        <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
          <Card className="border-white/[0.08] bg-zinc-950/80 p-5">
            <div className="font-mono text-xs text-zinc-400">TOTAL TOKENS SAVED</div>
            <div className="mt-2 font-mono text-3xl font-semibold text-white tabular-nums">
              {(stats?.total_tokens_saved ?? 0).toLocaleString()}
            </div>
            <div className="mt-1 text-xs text-zinc-500">
              Across {stats?.total_requests ?? 0} intercepted calls
            </div>
          </Card>

          <Card className="border-white/[0.08] bg-zinc-950/80 p-5">
            <div className="font-mono text-xs text-zinc-400">MODEL-AWARE SAVINGS</div>
            <div className="mt-2 font-mono text-3xl font-semibold text-emerald-400 tabular-nums">
              ${(stats?.est_dollars_saved ?? 0).toFixed(4)}
            </div>
            <div className="mt-1 text-xs text-zinc-500">
              Pruned ${(stats?.pruning_saved_usd ?? 0).toFixed(4)} • Cache $
              {(stats?.cache_saved_usd ?? 0).toFixed(4)} • Billed $
              {(stats?.provider_billed_usd ?? 0).toFixed(4)}
            </div>
          </Card>

          <Card className="border-white/[0.08] bg-zinc-950/80 p-5">
            <div className="font-mono text-xs text-zinc-400">KV-CACHE HIT RATE</div>
            <div className="mt-2 font-mono text-3xl font-semibold text-sky-400 tabular-nums">
              {(stats?.cache_hit_pct ?? 0).toFixed(1)}%
            </div>
            <div className="mt-1 text-xs text-zinc-500">
              {(stats?.total_cached_tokens ?? 0).toLocaleString()} /{" "}
              {(stats?.total_prompt_tokens ?? 0).toLocaleString()} provider prompt tokens
            </div>
          </Card>

          <Card className="border-white/[0.08] bg-zinc-950/80 p-5">
            <div className="font-mono text-xs text-zinc-400">WEB SAFETY SCAN (UNIQUE PAGES)</div>
            <div className="mt-2 flex items-baseline gap-2 font-mono text-3xl font-semibold text-amber-300 tabular-nums">
              <span>{totalSafetyFlags.toLocaleString()}</span>
              <span className="text-sm font-normal text-zinc-400">
                {stats?.safe_mode === "sanitize" ? "findings" : "flagged"}
              </span>
            </div>
            <div className="mt-1 flex items-center gap-1.5 text-xs text-zinc-500">
              <ShieldAlert className="h-3.5 w-3.5 text-amber-400" />
              <span>
                {stats?.total_hidden_found ?? 0} hidden ({stats?.total_hidden_dropped ?? 0} dropped) •{" "}
                {stats?.total_invisible_chars ?? 0} invisible •{" "}
                {stats?.total_suspicious_phrases ?? 0} suspicious
              </span>
            </div>
          </Card>

          <Card className="border-white/[0.08] bg-zinc-950/80 p-5">
            <div className="font-mono text-xs text-zinc-400">REPEAT-STEP POTENTIAL</div>
            <div className="mt-2 font-mono text-3xl font-semibold text-violet-300 tabular-nums">
              {(stats?.repeat_step_pct ?? 0).toFixed(1)}%
            </div>
            <div className="mt-1 flex items-center gap-1.5 text-xs text-zinc-500">
              <Repeat className="h-3.5 w-3.5 text-violet-400" />
              <span>
                {stats?.total_repeat_steps ?? 0} repeat states • $
                {(stats?.repeat_saved_usd ?? 0).toFixed(4)} replay potential
              </span>
            </div>
          </Card>

          <Card className="border-white/[0.08] bg-zinc-950/80 p-5">
            <div className="font-mono text-xs text-zinc-400">PAYLOAD CUT & OVERHEAD</div>
            <div className="mt-2 font-mono text-3xl font-semibold text-white tabular-nums">
              {(stats?.reduction_pct ?? 0).toFixed(1)}%
            </div>
            <div className="mt-1 flex items-center gap-1 text-xs text-emerald-400">
              <ShieldCheck className="h-3.5 w-3.5" />
              <span>{(stats?.avg_overhead_ms ?? 0).toFixed(1)} ms avg • Fail-open armed</span>
            </div>
          </Card>
        </div>

        {/* Recent Interceptions Table */}
        <Card className="mt-8 overflow-hidden border-white/[0.08] bg-zinc-950/80">
          <div className="border-b border-white/[0.08] px-6 py-4">
            <h2 className="text-sm font-medium text-white">Recent Intercepted Requests</h2>
          </div>

          <Table>
            <TableHeader>
              <TableRow className="border-white/[0.08] hover:bg-transparent">
                <TableHead className="font-mono text-xs text-zinc-400">TIME</TableHead>
                <TableHead className="font-mono text-xs text-zinc-400">MODE</TableHead>
                <TableHead className="font-mono text-xs text-zinc-400">PROVIDER / MODEL</TableHead>
                <TableHead className="font-mono text-xs text-zinc-400">ENDPOINT</TableHead>
                <TableHead className="font-mono text-xs text-zinc-400">ORIG → PRUNED</TableHead>
                <TableHead className="font-mono text-xs text-zinc-400">PROMPT (CACHED)</TableHead>
                <TableHead className="font-mono text-xs text-zinc-400">SAVED</TableHead>
                <TableHead className="font-mono text-xs text-zinc-400">SAFETY</TableHead>
                <TableHead className="font-mono text-xs text-zinc-400">REPEAT</TableHead>
                <TableHead className="font-mono text-xs text-zinc-400">FOLDED</TableHead>
                <TableHead className="text-right font-mono text-xs text-zinc-400">
                  OVERHEAD
                </TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {rows.length === 0 ? (
                <TableRow className="border-white/[0.08]">
                  <TableCell colSpan={11} className="py-10 text-center font-mono text-xs text-zinc-500">
                    No requests recorded yet. Send traffic to http://localhost:8080/v1/chat/completions
                  </TableCell>
                </TableRow>
              ) : (
                rows.map((r, i) => {
                  const savedUsd = (r.pruning_saved_usd ?? 0) + (r.cache_saved_usd ?? 0);
                  const safetyFlags =
                    (r.hidden_found ?? 0) +
                    (r.invisible_chars ?? 0) +
                    (r.suspicious_phrases ?? 0);
                  const safetyParts: string[] = [];
                  if (r.hidden_found) {
                    safetyParts.push(
                      r.hidden_dropped
                        ? `${r.hidden_found} hid (${r.hidden_dropped} drop)`
                        : `${r.hidden_found} hid`
                    );
                  }
                  if (r.invisible_chars) safetyParts.push(`${r.invisible_chars} inv`);
                  if (r.suspicious_phrases) safetyParts.push(`${r.suspicious_phrases} susp`);

                  return (
                    <TableRow key={i} className="border-white/[0.08] hover:bg-white/[0.02]">
                      <TableCell className="font-mono text-xs text-zinc-400">
                        {new Date(r.timestamp).toLocaleTimeString()}
                      </TableCell>
                      <TableCell>
                        <Badge
                          variant="outline"
                          className={
                            r.mode === "ACTIVE"
                              ? "border-emerald-500/30 bg-emerald-500/10 font-mono text-[11px] text-emerald-300"
                              : "border-sky-500/30 bg-sky-500/10 font-mono text-[11px] text-sky-300"
                          }
                        >
                          {r.mode}
                        </Badge>
                      </TableCell>
                      <TableCell className="font-mono text-xs text-zinc-300">
                        {r.provider || "unknown"}
                        {r.model ? <span className="text-zinc-500"> / {r.model}</span> : null}
                      </TableCell>
                      <TableCell className="font-mono text-xs text-zinc-300">{r.path}</TableCell>
                      <TableCell className="font-mono text-xs text-zinc-400 tabular-nums">
                        {r.orig_bytes}B →{" "}
                        <span className="text-emerald-300">{r.pruned_bytes}B</span>
                      </TableCell>
                      <TableCell className="font-mono text-xs text-zinc-400 tabular-nums">
                        {r.prompt_tokens
                          ? `${r.prompt_tokens} (${r.cached_tokens ?? 0} cached)`
                          : "—"}
                      </TableCell>
                      <TableCell className="font-mono text-xs font-medium text-emerald-400 tabular-nums">
                        +{r.tokens_saved} tok{" "}
                        <span className="text-zinc-400">(${savedUsd.toFixed(4)})</span>
                      </TableCell>
                      <TableCell className="font-mono text-xs">
                        {safetyFlags > 0 ? (
                          <span className="text-amber-300">{safetyParts.join(", ")}</span>
                        ) : (
                          <span className="text-zinc-500">Clean</span>
                        )}
                      </TableCell>
                      <TableCell className="font-mono text-xs">
                        {r.repeat_step ? (
                          <span className="text-violet-300">
                            Yes (${(r.repeat_saved_usd ?? 0).toFixed(4)})
                          </span>
                        ) : (
                          <span className="text-zinc-500">No</span>
                        )}
                      </TableCell>
                      <TableCell className="font-mono text-xs text-zinc-400">
                        {r.folded ? "Yes" : "No"}
                      </TableCell>
                      <TableCell className="text-right font-mono text-xs text-zinc-300 tabular-nums">
                        {r.overhead_ms} ms
                      </TableCell>
                    </TableRow>
                  );
                })
              )}
            </TableBody>
          </Table>
        </Card>
      </main>
    </div>
  );
}
