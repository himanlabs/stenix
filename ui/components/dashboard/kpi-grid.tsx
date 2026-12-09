import { Activity, AlertTriangle, Repeat, ShieldAlert, ShieldCheck } from "lucide-react";
import { Card } from "@/components/ui/card";
import type { StatsResponse } from "@/lib/types";

interface KpiGridProps {
  stats: StatsResponse | null;
}

export function KpiGrid({ stats }: KpiGridProps) {
  const totalSafetyFlags =
    (stats?.total_hidden_found ?? 0) +
    (stats?.total_invisible_chars ?? 0) +
    (stats?.total_suspicious_phrases ?? 0);
  const canary = stats?.canary;
  const hasCanaryData = (canary?.active.tasks ?? 0) > 0 || (canary?.shadow.tasks ?? 0) > 0;

  return (
    <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
      <Card className="border-white/[0.08] bg-zinc-950/80 p-5">
        <div className="font-mono text-xs text-zinc-400">EST. TOKENS SAVED</div>
        <div className="mt-2 font-mono text-3xl font-semibold text-white tabular-nums">
          {(stats?.total_tokens_saved ?? 0).toLocaleString()}
        </div>
        <div className="mt-1 text-xs text-zinc-500">
          Across {stats?.total_requests ?? 0} intercepted calls
        </div>
      </Card>

      <Card className="border-white/[0.08] bg-zinc-950/80 p-5">
        <div className="font-mono text-xs text-zinc-400">EST. MODEL-AWARE SAVINGS</div>
        <div className="mt-2 font-mono text-3xl font-semibold text-emerald-400 tabular-nums">
          ~${(stats?.est_dollars_saved ?? 0).toFixed(4)}
        </div>
        <div className="mt-1 text-xs text-zinc-500">
          Pruned ~${(stats?.pruning_saved_usd ?? 0).toFixed(4)} • Cache $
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
        <div className="font-mono text-xs text-zinc-400">PAYLOAD CUT & OVERHEAD</div>
        <div className="mt-2 font-mono text-3xl font-semibold text-white tabular-nums">
          {(stats?.reduction_pct ?? 0).toFixed(1)}%
        </div>
        <div className="mt-1 flex items-center gap-1 text-xs text-emerald-400">
          <ShieldCheck className="h-3.5 w-3.5" />
          <span>{(stats?.avg_overhead_ms ?? 0).toFixed(1)} ms avg • Fail-open armed</span>
        </div>
      </Card>

      <Card className="border-white/[0.08] bg-zinc-950/80 p-5">
        <div className="font-mono text-xs text-zinc-400">WEB SAFETY (UNIQUE PAGES)</div>
        <div className="mt-2 flex items-baseline gap-2 font-mono text-3xl font-semibold text-amber-300 tabular-nums">
          <span>{totalSafetyFlags.toLocaleString()}</span>
          <span className="text-sm font-normal text-zinc-400">
            {stats?.safe_mode === "sanitize" ? "findings" : "flagged"}
          </span>
        </div>
        <div className="mt-1 flex items-center gap-1.5 text-xs text-zinc-500">
          <ShieldAlert className="h-3.5 w-3.5 text-amber-400" />
          <span>
            {stats?.total_hidden_found ?? 0} hid ({stats?.total_hidden_dropped ?? 0} drop) •{" "}
            {stats?.total_invisible_chars ?? 0} inv • {stats?.total_suspicious_phrases ?? 0} susp
          </span>
        </div>
      </Card>

      <Card className="border-white/[0.08] bg-zinc-950/80 p-5">
        <div className="font-mono text-xs text-zinc-400">POTENTIAL REPEAT-STEP</div>
        <div className="mt-2 font-mono text-3xl font-semibold text-violet-300 tabular-nums">
          {(stats?.repeat_step_pct ?? 0).toFixed(1)}%
        </div>
        <div className="mt-1 flex items-center gap-1.5 text-xs text-zinc-500">
          <Repeat className="h-3.5 w-3.5 text-violet-400" />
          <span>
            {stats?.total_repeat_steps ?? 0} repeats • ~$
            {(stats?.repeat_saved_usd ?? 0).toFixed(4)} potential
          </span>
        </div>
      </Card>

      <Card className="border-white/[0.08] bg-zinc-950/80 p-5">
        <div className="font-mono text-xs text-zinc-400">CACHE-BREAK DETECTORS</div>
        <div className="mt-2 font-mono text-3xl font-semibold text-rose-300 tabular-nums">
          {(stats?.total_cache_breaks ?? 0).toLocaleString()}
        </div>
        <div className="mt-1 flex items-center gap-1.5 text-xs text-zinc-500">
          <Activity className="h-3.5 w-3.5 text-rose-400" />
          <span>
            sys:{stats?.total_system_drift ?? 0} • tools:{stats?.total_tools_drift ?? 0} • prefix:
            {stats?.total_prefix_mutation ?? 0}
          </span>
        </div>
      </Card>

      <Card className="border-white/[0.08] bg-zinc-950/80 p-5">
        <div className="flex items-center justify-between font-mono text-xs text-zinc-400">
          <span>CANARY TASK SUCCESS</span>
          {canary?.rollback_recommended && (
            <span className="inline-flex items-center gap-1 rounded bg-red-500/20 px-1.5 py-0.5 text-[10px] text-red-300">
              <AlertTriangle className="h-3 w-3" />
              ROLLBACK
            </span>
          )}
        </div>
        <div className="mt-2 font-mono text-2xl font-semibold text-white tabular-nums">
          {hasCanaryData
            ? `${((canary?.active.success_rate ?? 0) * 100).toFixed(0)}% vs ${(
                (canary?.shadow.success_rate ?? 0) * 100
              ).toFixed(0)}%`
            : "No outcomes"}
        </div>
        <div className="mt-1 text-xs text-zinc-500">
          Active (n={canary?.active.tasks ?? 0}) • Shadow (n={canary?.shadow.tasks ?? 0})
        </div>
      </Card>
    </div>
  );
}
