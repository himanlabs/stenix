package control

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"stenix/internal/model"
)

func (c *Controller) buildSnapshot(recentLimit int) map[string]any {
	agg := c.store.QueryAggregates()
	recent := c.store.QueryRecent(recentLimit)

	reductionPct := 0.0
	if agg.TotalOrigBytes > 0 {
		reductionPct = float64(agg.TotalOrigBytes-agg.TotalPrunedBytes) / float64(agg.TotalOrigBytes) * 100
	}
	cacheHitPct := 0.0
	if agg.TotalPromptTokens > 0 {
		cacheHitPct = float64(agg.TotalCachedTokens) / float64(agg.TotalPromptTokens) * 100
	}
	repeatStepPct := 0.0
	if agg.TotalRequests > 0 {
		repeatStepPct = float64(agg.TotalRepeatSteps) / float64(agg.TotalRequests) * 100
	}

	return map[string]any{
		"total_requests":           agg.TotalRequests,
		"total_tokens_saved":       agg.TotalTokensSaved,
		"est_dollars_saved":        agg.TotalPruningSavedUSD + agg.TotalCacheSavedUSD,
		"pruning_saved_usd":        agg.TotalPruningSavedUSD,
		"cache_saved_usd":          agg.TotalCacheSavedUSD,
		"provider_billed_usd":      agg.TotalBilledUSD,
		"total_prompt_tokens":      agg.TotalPromptTokens,
		"total_cached_tokens":      agg.TotalCachedTokens,
		"cache_hit_pct":            cacheHitPct,
		"reduction_pct":            reductionPct,
		"avg_overhead_ms":          agg.AvgOverheadMs,
		"total_hidden_found":       agg.TotalHiddenFound,
		"total_hidden_dropped":     agg.TotalHiddenDropped,
		"total_invisible_chars":    agg.TotalInvisibleChars,
		"total_suspicious_phrases": agg.TotalSuspiciousPhrases,
		"total_safety_fallbacks":   agg.TotalFallbacks,
		"total_repeat_steps":       agg.TotalRepeatSteps,
		"repeat_step_pct":          repeatStepPct,
		"repeat_saved_usd":         agg.TotalRepeatSavedUSD,
		"total_cache_breaks":       agg.TotalCacheBreaks,
		"total_system_drift":       agg.TotalSystemDrift,
		"total_tools_drift":        agg.TotalToolsDrift,
		"total_prefix_mutation":    agg.TotalPrefixMutation,
		"safe_mode":                c.cfg.Safety.Mode,
		"untrusted_label":          c.cfg.Safety.UntrustedLabel,
		"drop_aria_hidden":         c.cfg.Safety.DropAriaHidden,
		"step_cache_enabled":       c.cfg.StepCacheEnabled,
		"canary":                   c.store.ComputeCanaryReport(c.cfg.CanaryPct),
		"recent":                   recent,
	}
}

func writeCSVReport(w http.ResponseWriter, recent []model.MetricEvent) {
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="stenix-audit-report.csv"`)
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{
		"timestamp", "mode", "provider", "model", "path", "task_hash",
		"orig_bytes", "pruned_bytes", "tokens_saved", "prompt_tokens", "cached_tokens",
		"billed_usd", "est_pruning_saved_usd", "est_cache_saved_usd",
		"hidden_found", "hidden_dropped", "invisible_chars", "suspicious_phrases",
		"repeat_step", "potential_repeat_saved_usd", "cache_breaks", "overhead_ms",
	})
	for _, ev := range recent {
		_ = cw.Write([]string{
			ev.Timestamp.UTC().Format(time.RFC3339),
			ev.Mode, ev.Provider, ev.Model, ev.Path, ev.TaskHash,
			fmt.Sprintf("%d", ev.OrigBytes),
			fmt.Sprintf("%d", ev.PrunedBytes),
			fmt.Sprintf("%d", ev.TokensSaved),
			fmt.Sprintf("%d", ev.PromptTokens),
			fmt.Sprintf("%d", ev.CachedTokens),
			fmt.Sprintf("%.6f", ev.BilledUSD),
			fmt.Sprintf("%.6f", ev.PruningSavedUSD),
			fmt.Sprintf("%.6f", ev.CacheSavedUSD),
			fmt.Sprintf("%d", ev.HiddenFound),
			fmt.Sprintf("%d", ev.HiddenDropped),
			fmt.Sprintf("%d", ev.InvisibleChars),
			fmt.Sprintf("%d", ev.SuspiciousPhrases),
			fmt.Sprintf("%t", ev.RepeatStep),
			fmt.Sprintf("%.6f", ev.RepeatSavedUSD),
			fmt.Sprintf("%d", ev.CacheBreaks),
			fmt.Sprintf("%d", ev.OverheadMs),
		})
	}
	cw.Flush()
}

func writeJSONReport(w http.ResponseWriter, snap map[string]any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Disposition", `attachment; filename="stenix-audit-report.json"`)
	snap["generated_at"] = time.Now().UTC().Format(time.RFC3339)
	snap["note"] = "Counts and estimated savings only; zero prompt or completion text is stored."
	_ = json.NewEncoder(w).Encode(snap)
}
