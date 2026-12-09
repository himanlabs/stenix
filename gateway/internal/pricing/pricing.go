package pricing

import (
	"encoding/json"
	"strings"

	"stenix/internal/model"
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

	// Anthropic (5m cache write = 1.25x input; cache read = 0.05x on 5.x / 0.1x on 3.x-4.x)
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

	// Google Gemini
	{"gemini-2.5-flash-lite", ModelPricing{InputPerMillion: 0.10, CachedReadPerMillion: 0.01}},
	{"gemini-2.5-flash", ModelPricing{InputPerMillion: 0.30, CachedReadPerMillion: 0.03}},
	{"gemini-2.5-pro", ModelPricing{InputPerMillion: 1.25, CachedReadPerMillion: 0.125}},
	{"gemini-2.0-flash", ModelPricing{InputPerMillion: 0.10, CachedReadPerMillion: 0.025}},
	{"gemini-1.5-pro", ModelPricing{InputPerMillion: 1.25, CachedReadPerMillion: 0.3125}},
	{"gemini-1.5-flash", ModelPricing{InputPerMillion: 0.075, CachedReadPerMillion: 0.01875}},

	// DeepSeek & Qwen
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

// Lookup resolves model pricing, stripping OpenRouter vendor prefixes and dot/dash differences.
func Lookup(modelName string) ModelPricing {
	m := strings.ToLower(strings.TrimSpace(modelName))
	if m == "" {
		return defaultModelPricing
	}
	if idx := strings.LastIndex(m, "/"); idx >= 0 && idx+1 < len(m) {
		m = m[idx+1:]
	}
	norm := strings.ReplaceAll(m, ".", "-")
	for _, r := range modelPricingRules {
		rNorm := strings.ReplaceAll(r.prefix, ".", "-")
		if strings.HasPrefix(m, r.prefix) || strings.HasPrefix(norm, rNorm) {
			return r.pricing
		}
	}
	return defaultModelPricing
}

// ParseUsageJSON extracts token and cache-hit usage across OpenAI, OpenRouter, Anthropic, and Gemini payloads.
func ParseUsageJSON(data []byte) (model.ProviderUsage, bool) {
	var root map[string]any
	if err := json.Unmarshal(data, &root); err != nil {
		return model.ProviderUsage{}, false
	}

	var out model.ProviderUsage
	if m, ok := root["model"].(string); ok && m != "" {
		out.Model = m
	}

	if respObj, ok := root["response"].(map[string]any); ok {
		if m, ok := respObj["model"].(string); ok && m != "" {
			out.Model = m
		}
		if u, ok := respObj["usage"].(map[string]any); ok {
			extractUsageMap(u, &out)
		}
	}

	if msgObj, ok := root["message"].(map[string]any); ok {
		if m, ok := msgObj["model"].(string); ok && m != "" {
			out.Model = m
		}
		if u, ok := msgObj["usage"].(map[string]any); ok {
			extractUsageMap(u, &out)
		}
	}

	if u, ok := root["usage"].(map[string]any); ok {
		extractUsageMap(u, &out)
	}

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

func extractUsageMap(u map[string]any, out *model.ProviderUsage) {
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

	inputTok := intFromMap(u, "input_tokens")
	cacheRead := intFromMap(u, "cache_read_input_tokens")
	cacheCreate := intFromMap(u, "cache_creation_input_tokens")
	if inputTok > 0 || cacheRead > 0 || cacheCreate > 0 {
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

// ComputeCostBreakdown calculates provider-billed input cost, cache-mix-adjusted pruning savings, and cache-hit savings.
func ComputeCostBreakdown(modelName string, isShadow bool, origBytes, prunedBytes, heuristicTokensSaved, promptTokens, cachedTokens, cacheCreationTokens int) (billedUSD, pruningSavedUSD, cacheSavedUSD float64, effectiveTokensSaved int) {
	p := Lookup(modelName)

	effectiveTokensSaved = heuristicTokensSaved
	if promptTokens > 0 && origBytes > prunedBytes {
		var ratioSaved float64
		if isShadow && origBytes > 0 {
			ratioSaved = float64(origBytes-prunedBytes) / float64(origBytes)
		} else if !isShadow && prunedBytes > 0 {
			ratioSaved = float64(origBytes-prunedBytes) / float64(prunedBytes)
		}
		if scaled := int(float64(promptTokens) * ratioSaved); scaled > 0 {
			effectiveTokensSaved = scaled
		}
	}

	if promptTokens > 0 {
		c := min(cachedTokens, promptTokens)
		cw := min(cacheCreationTokens, promptTokens-c)
		uncached := promptTokens - c - cw

		writeRate := p.CacheWritePerMillion
		if writeRate <= 0 {
			writeRate = p.InputPerMillion
		}

		billedUSD = (float64(uncached)*p.InputPerMillion +
			float64(cw)*writeRate +
			float64(c)*p.CachedReadPerMillion) / 1_000_000.0

		if c > 0 && p.InputPerMillion > p.CachedReadPerMillion {
			cacheSavedUSD = float64(c) / 1_000_000.0 * (p.InputPerMillion - p.CachedReadPerMillion)
		}

		if effectiveTokensSaved > 0 {
			h := float64(c) / float64(promptTokens)
			blendedRate := p.InputPerMillion*(1.0-h) + p.CachedReadPerMillion*h
			pruningSavedUSD = float64(effectiveTokensSaved) / 1_000_000.0 * blendedRate
		}
	} else if effectiveTokensSaved > 0 {
		pruningSavedUSD = float64(effectiveTokensSaved) / 1_000_000.0 * p.InputPerMillion
	}

	return billedUSD, pruningSavedUSD, cacheSavedUSD, effectiveTokensSaved
}
