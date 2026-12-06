package main

import (
	"encoding/json"
	"strings"
)

// ModelPricing defines USD cost per 1M input, cached-read, and cache-write tokens.
type ModelPricing struct {
	InputPerMillion      float64
	CachedReadPerMillion float64
	CacheWritePerMillion float64 // defaults to InputPerMillion when 0
}

type pricingRule struct {
	prefix  string
	pricing ModelPricing
}

// Ordered most-specific prefix first.
var modelPricingRules = []pricingRule{
	// OpenAI
	{"gpt-5", ModelPricing{InputPerMillion: 1.25, CachedReadPerMillion: 0.125}},
	{"gpt-4.1-nano", ModelPricing{InputPerMillion: 0.10, CachedReadPerMillion: 0.025}},
	{"gpt-4.1-mini", ModelPricing{InputPerMillion: 0.40, CachedReadPerMillion: 0.10}},
	{"gpt-4.1", ModelPricing{InputPerMillion: 2.00, CachedReadPerMillion: 0.50}},
	{"gpt-4o-mini", ModelPricing{InputPerMillion: 0.15, CachedReadPerMillion: 0.075}},
	{"gpt-4o", ModelPricing{InputPerMillion: 2.50, CachedReadPerMillion: 1.25}},
	{"o4-mini", ModelPricing{InputPerMillion: 1.10, CachedReadPerMillion: 0.275}},
	{"o3-mini", ModelPricing{InputPerMillion: 1.10, CachedReadPerMillion: 0.55}},
	{"o3-pro", ModelPricing{InputPerMillion: 20.00, CachedReadPerMillion: 20.00}},
	{"o3", ModelPricing{InputPerMillion: 2.00, CachedReadPerMillion: 0.50}},
	{"o1-mini", ModelPricing{InputPerMillion: 1.10, CachedReadPerMillion: 0.55}},
	{"o1", ModelPricing{InputPerMillion: 15.00, CachedReadPerMillion: 7.50}},

	// Anthropic (5m cache write = 1.25x input; cache read = 0.05x on 5.5 / 0.1x on 3.x-4.x)
	{"claude-opus-5", ModelPricing{InputPerMillion: 4.00, CachedReadPerMillion: 0.20, CacheWritePerMillion: 5.00}},
	{"claude-sonnet-5", ModelPricing{InputPerMillion: 2.00, CachedReadPerMillion: 0.10, CacheWritePerMillion: 2.50}},
	{"claude-opus-4", ModelPricing{InputPerMillion: 15.00, CachedReadPerMillion: 1.50, CacheWritePerMillion: 18.75}},
	{"claude-3-opus", ModelPricing{InputPerMillion: 15.00, CachedReadPerMillion: 1.50, CacheWritePerMillion: 18.75}},
	{"claude-sonnet-4", ModelPricing{InputPerMillion: 3.00, CachedReadPerMillion: 0.30, CacheWritePerMillion: 3.75}},
	{"claude-3-7-sonnet", ModelPricing{InputPerMillion: 3.00, CachedReadPerMillion: 0.30, CacheWritePerMillion: 3.75}},
	{"claude-3-5-sonnet", ModelPricing{InputPerMillion: 3.00, CachedReadPerMillion: 0.30, CacheWritePerMillion: 3.75}},
	{"claude-3-5-haiku", ModelPricing{InputPerMillion: 0.80, CachedReadPerMillion: 0.08, CacheWritePerMillion: 1.00}},
	{"claude-haiku-4", ModelPricing{InputPerMillion: 0.80, CachedReadPerMillion: 0.08, CacheWritePerMillion: 1.00}},
	{"claude-3-haiku", ModelPricing{InputPerMillion: 0.25, CachedReadPerMillion: 0.03, CacheWritePerMillion: 0.3125}},

	// Google Gemini (2.5 context caching read = 90% discount)
	{"gemini-2.5-flash-lite", ModelPricing{InputPerMillion: 0.10, CachedReadPerMillion: 0.01}},
	{"gemini-2.5-flash", ModelPricing{InputPerMillion: 0.30, CachedReadPerMillion: 0.03}},
	{"gemini-2.5-pro", ModelPricing{InputPerMillion: 1.25, CachedReadPerMillion: 0.125}},
	{"gemini-2.0-flash", ModelPricing{InputPerMillion: 0.10, CachedReadPerMillion: 0.025}},
	{"gemini-1.5-pro", ModelPricing{InputPerMillion: 1.25, CachedReadPerMillion: 0.3125}},
	{"gemini-1.5-flash", ModelPricing{InputPerMillion: 0.075, CachedReadPerMillion: 0.01875}},

	// DeepSeek & Qwen (OpenRouter / Direct)
	{"deepseek-reasoner", ModelPricing{InputPerMillion: 0.55, CachedReadPerMillion: 0.14}},
	{"deepseek-r1", ModelPricing{InputPerMillion: 0.55, CachedReadPerMillion: 0.14}},
	{"deepseek-chat", ModelPricing{InputPerMillion: 0.27, CachedReadPerMillion: 0.07}},
	{"deepseek-v3", ModelPricing{InputPerMillion: 0.27, CachedReadPerMillion: 0.07}},
	{"qwen-2.5", ModelPricing{InputPerMillion: 0.30, CachedReadPerMillion: 0.075}},
}

var defaultModelPricing = ModelPricing{
	InputPerMillion:      3.00,
	CachedReadPerMillion: 0.75,
}

// LookupModelPricing resolves model pricing, stripping OpenRouter vendor prefixes (e.g. "anthropic/claude-3.7-sonnet").
func LookupModelPricing(model string) ModelPricing {
	m := strings.ToLower(strings.TrimSpace(model))
	if m == "" {
		return defaultModelPricing
	}
	if idx := strings.LastIndex(m, "/"); idx >= 0 && idx+1 < len(m) {
		m = m[idx+1:]
	}
	// Normalize dot vs dash variants like claude-3.7-sonnet -> claude-3-7-sonnet
	norm := strings.ReplaceAll(m, ".", "-")
	for _, r := range modelPricingRules {
		rNorm := strings.ReplaceAll(r.prefix, ".", "-")
		if strings.HasPrefix(m, r.prefix) || strings.HasPrefix(norm, rNorm) {
			return r.pricing
		}
	}
	return defaultModelPricing
}

// ProviderUsage holds token counts parsed from an upstream LLM response (JSON or SSE).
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

// ParseProviderUsageJSON extracts token & cache-hit usage from OpenAI, OpenRouter, Anthropic, or Gemini JSON payloads.
func ParseProviderUsageJSON(data []byte) (ProviderUsage, bool) {
	var root map[string]any
	if err := json.Unmarshal(data, &root); err != nil {
		return ProviderUsage{}, false
	}

	var out ProviderUsage
	if m, ok := root["model"].(string); ok && m != "" {
		out.Model = m
	}

	// OpenAI Responses API nests under "response"
	if respObj, ok := root["response"].(map[string]any); ok {
		if m, ok := respObj["model"].(string); ok && m != "" {
			out.Model = m
		}
		if u, ok := respObj["usage"].(map[string]any); ok {
			extractUsageMap(u, &out)
		}
	}

	// Anthropic streaming message_start nests under "message"
	if msgObj, ok := root["message"].(map[string]any); ok {
		if m, ok := msgObj["model"].(string); ok && m != "" {
			out.Model = m
		}
		if u, ok := msgObj["usage"].(map[string]any); ok {
			extractUsageMap(u, &out)
		}
	}

	// OpenAI Chat / OpenRouter / Anthropic top-level "usage"
	if u, ok := root["usage"].(map[string]any); ok {
		extractUsageMap(u, &out)
	}

	// Google Gemini native "usageMetadata"
	if um, ok := root["usageMetadata"].(map[string]any); ok {
		if v := intFromMap(um, "promptTokenCount"); v > 0 {
			out.PromptTokens = v
		}
		if v := intFromMap(um, "cachedContentTokenCount"); v > 0 {
			out.CachedTokens = v
		}
		if v := intFromMap(um, "candidatesTokenCount"); v > 0 {
			out.CompletionTokens = v
		}
	}

	found := out.PromptTokens > 0 || out.CachedTokens > 0 || out.CacheCreationTokens > 0 || out.CompletionTokens > 0
	return out, found
}

func extractUsageMap(u map[string]any, out *ProviderUsage) {
	// OpenAI Chat / OpenRouter
	if pt := intFromMap(u, "prompt_tokens"); pt > 0 {
		out.PromptTokens = pt
	}
	if ct := intFromMap(u, "completion_tokens"); ct > 0 {
		out.CompletionTokens = ct
	}
	if details, ok := u["prompt_tokens_details"].(map[string]any); ok {
		if cached := intFromMap(details, "cached_tokens"); cached > 0 {
			out.CachedTokens = cached
		}
	}

	// OpenAI Responses / Anthropic Messages
	inputTok := intFromMap(u, "input_tokens")
	cacheRead := intFromMap(u, "cache_read_input_tokens")
	cacheCreate := intFromMap(u, "cache_creation_input_tokens")
	if inputTok > 0 || cacheRead > 0 || cacheCreate > 0 {
		// On Anthropic, total prompt input = input_tokens + cache_creation + cache_read.
		// On OpenAI Responses, input_tokens already includes cached_tokens (cacheRead/Create are 0).
		total := inputTok + cacheRead + cacheCreate
		if total > out.PromptTokens {
			out.PromptTokens = total
		}
		if cacheRead > out.CachedTokens {
			out.CachedTokens = cacheRead
		}
		if cacheCreate > out.CacheCreationTokens {
			out.CacheCreationTokens = cacheCreate
		}
	}
	if details, ok := u["input_tokens_details"].(map[string]any); ok {
		if cached := intFromMap(details, "cached_tokens"); cached > 0 {
			out.CachedTokens = cached
		}
	}
	if ot := intFromMap(u, "output_tokens"); ot > 0 {
		out.CompletionTokens = ot
	}

	// OpenRouter optional direct cost field
	if cost, ok := u["cost"].(float64); ok && cost > 0 {
		out.ReportedCostUSD = cost
	}
}

func intFromMap(m map[string]any, key string) int {
	v, ok := m[key]
	if !ok || v == nil {
		return 0
	}
	switch n := v.(type) {
	case float64:
		return int(n)
	case int:
		return n
	case int64:
		return int(n)
	}
	return 0
}

// ComputeCostBreakdown calculates provider-billed input cost, estimated cache-mix-adjusted pruning savings, and cache-hit savings.
func ComputeCostBreakdown(model string, isShadow bool, origBytes, prunedBytes, heuristicTokensSaved, promptTokens, cachedTokens, cacheCreationTokens int) (billedUSD, pruningSavedUSD, cacheSavedUSD float64, effectiveTokensSaved int) {
	pricing := LookupModelPricing(model)

	// Estimate tokens saved from pruning: use real provider promptTokens ratio when available.
	effectiveTokensSaved = heuristicTokensSaved
	if promptTokens > 0 && origBytes > prunedBytes {
		var ratioSaved float64
		if isShadow && origBytes > 0 {
			// In SHADOW mode, upstream received origBytes, so promptTokens reflects unpruned size.
			ratioSaved = float64(origBytes-prunedBytes) / float64(origBytes)
		} else if !isShadow && prunedBytes > 0 {
			// In ACTIVE mode, upstream received prunedBytes, so promptTokens reflects pruned size.
			ratioSaved = float64(origBytes-prunedBytes) / float64(prunedBytes)
		}
		if scaled := int(float64(promptTokens) * ratioSaved); scaled > 0 {
			effectiveTokensSaved = scaled
		}
	}

	if promptTokens > 0 {
		c := cachedTokens
		if c > promptTokens {
			c = promptTokens
		}
		cw := cacheCreationTokens
		if cw > promptTokens-c {
			cw = promptTokens - c
		}
		uncached := promptTokens - c - cw

		writeRate := pricing.CacheWritePerMillion
		if writeRate <= 0 {
			writeRate = pricing.InputPerMillion
		}

		billedUSD = (float64(uncached)*pricing.InputPerMillion +
			float64(cw)*writeRate +
			float64(c)*pricing.CachedReadPerMillion) / 1_000_000.0

		if c > 0 && pricing.InputPerMillion > pricing.CachedReadPerMillion {
			cacheSavedUSD = float64(c) / 1_000_000.0 * (pricing.InputPerMillion - pricing.CachedReadPerMillion)
		}

		// Price pruned tokens using the observed cache mix (h = cached_tokens / prompt_tokens)
		// so savings are not overstated when prefix caching already discounts repeated history.
		if effectiveTokensSaved > 0 {
			h := float64(c) / float64(promptTokens)
			blendedRate := pricing.InputPerMillion*(1.0-h) + pricing.CachedReadPerMillion*h
			pruningSavedUSD = float64(effectiveTokensSaved) / 1_000_000.0 * blendedRate
		}
	} else if effectiveTokensSaved > 0 {
		pruningSavedUSD = float64(effectiveTokensSaved) / 1_000_000.0 * pricing.InputPerMillion
	}

	return billedUSD, pruningSavedUSD, cacheSavedUSD, effectiveTokensSaved
}
