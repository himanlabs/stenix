import { Badge } from "@/components/ui/badge";
import { Card } from "@/components/ui/card";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import type { MetricEvent } from "@/lib/types";

interface RequestsTableProps {
  rows: MetricEvent[];
}

function formatSafetySummary(r: MetricEvent): string | null {
  const parts: string[] = [];
  if (r.hidden_found) {
    parts.push(r.hidden_dropped ? `${r.hidden_found} hid (${r.hidden_dropped} drop)` : `${r.hidden_found} hid`);
  }
  if (r.invisible_chars) parts.push(`${r.invisible_chars} inv`);
  if (r.suspicious_phrases) parts.push(`${r.suspicious_phrases} susp`);
  return parts.length > 0 ? parts.join(", ") : null;
}

export function RequestsTable({ rows }: RequestsTableProps) {
  return (
    <Card className="mt-8 overflow-hidden border-white/[0.08] bg-zinc-950/80">
      <div className="flex items-center justify-between border-b border-white/[0.08] px-4 py-4 sm:px-6">
        <h2 className="text-sm font-medium text-white">Recent Intercepted Requests</h2>
        <span className="font-mono text-[11px] text-zinc-500 sm:hidden">Swipe →</span>
      </div>

      <Table className="min-w-[920px]">
        <TableHeader>
          <TableRow className="border-white/[0.08] hover:bg-transparent">
            <TableHead className="font-mono text-xs text-zinc-400">TIME</TableHead>
            <TableHead className="font-mono text-xs text-zinc-400">MODE</TableHead>
            <TableHead className="font-mono text-xs text-zinc-400">PROVIDER / MODEL</TableHead>
            <TableHead className="font-mono text-xs text-zinc-400">ENDPOINT</TableHead>
            <TableHead className="font-mono text-xs text-zinc-400">ORIG → PRUNED</TableHead>
            <TableHead className="font-mono text-xs text-zinc-400">PROMPT (CACHED)</TableHead>
            <TableHead className="font-mono text-xs text-zinc-400">EST. SAVED</TableHead>
            <TableHead className="font-mono text-xs text-zinc-400">SAFETY</TableHead>
            <TableHead className="font-mono text-xs text-zinc-400">REPEAT / BREAK</TableHead>
            <TableHead className="font-mono text-xs text-zinc-400">FOLDED</TableHead>
            <TableHead className="text-right font-mono text-xs text-zinc-400">OVERHEAD</TableHead>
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
              const safetyText = formatSafetySummary(r);

              return (
                <TableRow key={r.request_id || i} className="border-white/[0.08] hover:bg-white/[0.02]">
                  <TableCell className="font-mono text-xs text-zinc-400">
                    {new Date(r.timestamp).toLocaleTimeString()}
                  </TableCell>
                  <TableCell>
                    <Badge
                      variant="outline"
                      className={
                        r.mode === "ACTIVE"
                          ? "border-indigo-400/35 bg-indigo-500/15 font-mono text-[11px] text-indigo-300"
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
                    {r.orig_bytes}B → <span className="text-sky-300">{r.pruned_bytes}B</span>
                  </TableCell>
                  <TableCell className="font-mono text-xs text-zinc-400 tabular-nums">
                    {r.prompt_tokens ? `${r.prompt_tokens} (${r.cached_tokens ?? 0} cached)` : "—"}
                  </TableCell>
                  <TableCell className="font-mono text-xs font-medium text-indigo-300 tabular-nums">
                    +{r.tokens_saved} tok{" "}
                    <span className="text-zinc-400">(~${savedUsd.toFixed(4)})</span>
                  </TableCell>
                  <TableCell className="font-mono text-xs">
                    {safetyText ? (
                      <span className="text-amber-300">{safetyText}</span>
                    ) : (
                      <span className="text-zinc-500">Clean</span>
                    )}
                  </TableCell>
                  <TableCell className="font-mono text-xs">
                    {r.repeat_step ? (
                      <span className="text-violet-300">
                        Repeat (~${(r.repeat_saved_usd ?? 0).toFixed(4)})
                      </span>
                    ) : r.cache_breaks ? (
                      <span className="text-rose-300">{r.cache_breaks} break</span>
                    ) : (
                      <span className="text-zinc-500">—</span>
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
  );
}
