import type { StatsResponse } from "@/lib/types";

export const CONTROL_URL =
  process.env.NEXT_PUBLIC_STENIX_CONTROL_URL || "http://localhost:9090";

export async function fetchControlStats(): Promise<StatsResponse> {
  const res = await fetch(`${CONTROL_URL}/api/stats`, { cache: "no-store" });
  if (!res.ok) {
    throw new Error(`Control plane returned ${res.status}`);
  }
  return res.json();
}

export function getReportUrl(format: "csv" | "json"): string {
  return `${CONTROL_URL}/api/report?format=${format}`;
}
