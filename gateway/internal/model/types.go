package model

import "time"

// SafetyStats tracks unique-page safety findings and non-deduped risky history counts.
type SafetyStats struct {
	HiddenFound       int `json:"hidden_found"`
	HiddenDropped     int `json:"hidden_dropped"`
	InvisibleChars    int `json:"invisible_chars"`
	SuspiciousPhrases int `json:"suspicious_phrases"`
	Fallbacks         int `json:"fallbacks"`
	// HistoryFindings is NOT deduplicated and is never reported; it keeps fold decisions stable across turns.
	HistoryFindings int `json:"-"`
}

func (s SafetyStats) Total() int {
	return s.HiddenFound + s.InvisibleChars + s.SuspiciousPhrases
}

// Risky counts only injection signals (not benign hidden UI like modals/menus) used to gate folding.
func (s SafetyStats) Risky() int {
	return s.InvisibleChars + s.SuspiciousPhrases
}

func (s *SafetyStats) Merge(other SafetyStats) {
	s.HiddenFound += other.HiddenFound
	s.HiddenDropped += other.HiddenDropped
	s.InvisibleChars += other.InvisibleChars
	s.SuspiciousPhrases += other.SuspiciousPhrases
	s.Fallbacks += other.Fallbacks
	s.HistoryFindings += other.HistoryFindings
}

// OptimizationStats captures payload reduction and safety telemetry for a single request.
type OptimizationStats struct {
	Model         string
	OriginalBytes int
	PrunedBytes   int
	ApproxSaved   int
	Folded        bool
	Bypassed      bool
	Safety        SafetyStats
}

// CacheBreakInfo summarizes mid-session KV-cache-breaking mutations.
type CacheBreakInfo struct {
	SystemDrift    bool
	ToolsDrift     bool
	PrefixMutation bool
	Count          int
}

// ProviderUsage holds token counts parsed from an upstream JSON or SSE response.
type ProviderUsage struct {
	Model               string
	PromptTokens        int
	CachedTokens        int
	CacheCreationTokens int
	CompletionTokens    int
	ReportedCostUSD     float64
}

func (u *ProviderUsage) Merge(other ProviderUsage) {
	if other.Model != "" {
		u.Model = other.Model
	}
	if other.PromptTokens > u.PromptTokens {
		u.PromptTokens = other.PromptTokens
	}
	if other.CachedTokens > u.CachedTokens {
		u.CachedTokens = other.CachedTokens
	}
	if other.CacheCreationTokens > u.CacheCreationTokens {
		u.CacheCreationTokens = other.CacheCreationTokens
	}
	if other.CompletionTokens > u.CompletionTokens {
		u.CompletionTokens = other.CompletionTokens
	}
	if other.ReportedCostUSD > 0 {
		u.ReportedCostUSD = other.ReportedCostUSD
	}
}

// MetricEvent is the zero-prompt-retention telemetry record persisted in SQLite.
type MetricEvent struct {
	RequestID           string    `json:"request_id,omitempty"`
	Timestamp           time.Time `json:"timestamp"`
	Path                string    `json:"path"`
	Provider            string    `json:"provider"`
	Model               string    `json:"model"`
	Mode                string    `json:"mode"`
	TaskHash            string    `json:"task_hash,omitempty"`
	OrigBytes           int       `json:"orig_bytes"`
	PrunedBytes         int       `json:"pruned_bytes"`
	TokensSaved         int       `json:"tokens_saved"`
	PromptTokens        int       `json:"prompt_tokens"`
	CachedTokens        int       `json:"cached_tokens"`
	CacheCreationTokens int       `json:"cache_creation_tokens"`
	CompletionTokens    int       `json:"completion_tokens"`
	BilledUSD           float64   `json:"billed_usd"`
	PruningSavedUSD     float64   `json:"pruning_saved_usd"`
	CacheSavedUSD       float64   `json:"cache_saved_usd"`
	OverheadMs          int64     `json:"overhead_ms"`
	Folded              bool      `json:"folded"`
	HiddenFound         int       `json:"hidden_found"`
	HiddenDropped       int       `json:"hidden_dropped"`
	InvisibleChars      int       `json:"invisible_chars"`
	SuspiciousPhrases   int       `json:"suspicious_phrases"`
	Fallbacks           int       `json:"fallbacks"`
	RepeatStep          bool      `json:"repeat_step"`
	RepeatSavedUSD      float64   `json:"repeat_saved_usd"`
	CacheBreaks         int       `json:"cache_breaks"`
	SystemDrift         bool      `json:"system_drift"`
	ToolsDrift          bool      `json:"tools_drift"`
	PrefixMutation      bool      `json:"prefix_mutation"`
}

// UsageUpdate reconciles upstream-reported token counts with an existing MetricEvent.
type UsageUpdate struct {
	RequestID           string
	Model               string
	PromptTokens        int
	CachedTokens        int
	CacheCreationTokens int
	CompletionTokens    int
	ReportedCostUSD     float64
}

// OutcomeEvent records pass/fail feedback for a hashed task ID.
type OutcomeEvent struct {
	Timestamp time.Time
	TaskHash  string
	Success   bool
}

// ArmSummary holds task-level success rates and Wilson 95% bounds for a canary arm.
type ArmSummary struct {
	Arm              string  `json:"arm"`
	Tasks            int     `json:"tasks"`
	Successes        int     `json:"successes"`
	SuccessRate      float64 `json:"success_rate"`
	WilsonLower      float64 `json:"wilson_lower"`
	WilsonUpper      float64 `json:"wilson_upper"`
	AvgBilledPerTask float64 `json:"avg_billed_usd_per_task"`
}

// CanaryReport summarizes Active vs. Shadow task outcomes and rollback status.
type CanaryReport struct {
	CanaryPct           int        `json:"canary_pct"`
	Active              ArmSummary `json:"active"`
	Shadow              ArmSummary `json:"shadow"`
	RollbackRecommended bool       `json:"rollback_recommended"`
}
