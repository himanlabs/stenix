package pricing

import "testing"

func TestModelPricingAndUsageParsingAcrossProviders(t *testing.T) {
	p := Lookup("anthropic/claude-3.7-sonnet")
	if p.InputPerMillion != 3.00 || p.CachedReadPerMillion != 0.30 {
		t.Fatalf("unexpected anthropic pricing: %+v", p)
	}

	openAIUsage, ok := ParseUsageJSON([]byte(`{
		"model": "gpt-4o",
		"usage": {"prompt_tokens": 1000, "completion_tokens": 120, "prompt_tokens_details": {"cached_tokens": 800}}
	}`))
	if !ok || openAIUsage.PromptTokens != 1000 || openAIUsage.CachedTokens != 800 || openAIUsage.CompletionTokens != 120 {
		t.Fatalf("unexpected openai usage: %+v ok=%v", openAIUsage, ok)
	}

	uStart, ok1 := ParseUsageJSON([]byte(`{
		"type": "message_start",
		"message": {"model": "claude-3-7-sonnet-20250219", "usage": {"input_tokens": 200, "cache_read_input_tokens": 800, "cache_creation_input_tokens": 0}}
	}`))
	uDelta, ok2 := ParseUsageJSON([]byte(`{
		"type": "message_delta",
		"usage": {"output_tokens": 95}
	}`))
	if !ok1 || !ok2 {
		t.Fatalf("expected anthropic sse chunks parsed ok1=%v ok2=%v", ok1, ok2)
	}
	uStart.Merge(uDelta)
	if uStart.PromptTokens != 1000 || uStart.CachedTokens != 800 || uStart.CompletionTokens != 95 {
		t.Fatalf("unexpected merged anthropic usage: %+v", uStart)
	}

	gemUsage, okGem := ParseUsageJSON([]byte(`{
		"usageMetadata": {"promptTokenCount": 500, "cachedContentTokenCount": 400, "candidatesTokenCount": 50}
	}`))
	if !okGem || gemUsage.PromptTokens != 500 || gemUsage.CachedTokens != 400 || gemUsage.CompletionTokens != 50 {
		t.Fatalf("unexpected gemini usage: %+v ok=%v", gemUsage, okGem)
	}

	billed, pruningSaved, cacheSaved, effSaved := ComputeCostBreakdown("claude-3-7-sonnet", false, 4000, 2000, 500, 1000, 800, 0)
	if effSaved != 1000 {
		t.Fatalf("expected scaled effective tokens saved 1000, got %d", effSaved)
	}
	if billed < 0.00083 || billed > 0.00085 {
		t.Fatalf("unexpected billedUSD: %f", billed)
	}
	if pruningSaved < 0.00083 || pruningSaved > 0.00085 {
		t.Fatalf("unexpected cache-mix pruningSavedUSD: %f", pruningSaved)
	}
	if cacheSaved < 0.00215 || cacheSaved > 0.00217 {
		t.Fatalf("unexpected cacheSavedUSD: %f", cacheSaved)
	}

	billedWrite, _, _, _ := ComputeCostBreakdown("claude-sonnet-5", false, 2000, 2000, 0, 1000, 0, 1000)
	if billedWrite < 0.00249 || billedWrite > 0.00251 {
		t.Fatalf("unexpected claude-sonnet-5 cache write billedUSD: %f", billedWrite)
	}
	gpt5 := Lookup("gpt-5")
	if gpt5.InputPerMillion != 1.25 || gpt5.CachedReadPerMillion != 0.125 {
		t.Fatalf("unexpected gpt-5 pricing: %+v", gpt5)
	}
}
