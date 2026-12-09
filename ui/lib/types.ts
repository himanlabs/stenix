export interface MetricEvent {
  request_id?: string;
  timestamp: string;
  path: string;
  provider?: string;
  model?: string;
  mode: string;
  task_hash?: string;
  orig_bytes: number;
  pruned_bytes: number;
  tokens_saved: number;
  prompt_tokens?: number;
  cached_tokens?: number;
  cache_creation_tokens?: number;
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
  cache_breaks?: number;
  system_drift?: boolean;
  tools_drift?: boolean;
  prefix_mutation?: boolean;
}

export interface ArmSummary {
  arm: string;
  tasks: number;
  successes: number;
  success_rate: number;
  wilson_lower: number;
  wilson_upper: number;
  avg_billed_usd_per_task: number;
}

export interface CanaryReport {
  canary_pct: number;
  active: ArmSummary;
  shadow: ArmSummary;
  rollback_recommended: boolean;
}

export interface StatsResponse {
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
  total_cache_breaks?: number;
  total_system_drift?: number;
  total_tools_drift?: number;
  total_prefix_mutation?: number;
  safe_mode?: string;
  untrusted_label?: boolean;
  drop_aria_hidden?: boolean;
  step_cache_enabled?: boolean;
  canary?: CanaryReport;
  recent: MetricEvent[] | null;
}
