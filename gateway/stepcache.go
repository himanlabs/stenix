package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
)

const defaultStepCacheSize = 4096

// StepCache tracks bounded SHA-256 hashes of canonicalized request states to measure
// repeat-step potential without storing prompts or completions.
type StepCache struct {
	enabled bool
	maxSize int

	mu    sync.Mutex
	seen  map[string]struct{}
	order []string
}

func NewStepCache() *StepCache {
	enabled := !strings.EqualFold(strings.TrimSpace(getEnvAny([]string{"STENIX_STEP_CACHE", "STENO_STEP_CACHE"}, "true")), "false")
	maxSize := getEnvInt("STEP_CACHE_SIZE", defaultStepCacheSize, 64)
	return &StepCache{
		enabled: enabled,
		maxSize: maxSize,
		seen:    make(map[string]struct{}, 128),
	}
}

func (sc *StepCache) Enabled() bool {
	return sc != nil && sc.enabled
}

// CheckAndRecord computes a canonical SHA-256 workflow state hash and reports whether
// an identical state was already seen earlier.
func (sc *StepCache) CheckAndRecord(provider string, model string, payloadBytes []byte) (bool, string) {
	if sc == nil || !sc.enabled || len(payloadBytes) == 0 {
		return false, ""
	}
	key := computeCanonicalStepKey(provider, model, payloadBytes)
	if key == "" {
		return false, ""
	}

	sc.mu.Lock()
	defer sc.mu.Unlock()

	if _, exists := sc.seen[key]; exists {
		return true, key
	}

	if len(sc.order) >= sc.maxSize {
		evict := sc.order[0]
		sc.order = sc.order[1:]
		delete(sc.seen, evict)
	}
	sc.seen[key] = struct{}{}
	sc.order = append(sc.order, key)
	return false, key
}

func computeCanonicalStepKey(provider string, modelFallback string, payloadBytes []byte) string {
	var payload map[string]any
	if err := json.Unmarshal(payloadBytes, &payload); err != nil {
		return ""
	}

	model := modelFallback
	if m, ok := payload["model"].(string); ok && strings.TrimSpace(m) != "" {
		model = strings.TrimSpace(m)
	}

	idMap := make(map[string]string)
	mapToolID := func(raw string) string {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			return ""
		}
		if norm, ok := idMap[raw]; ok {
			return norm
		}
		norm := fmt.Sprintf("call_%d", len(idMap))
		idMap[raw] = norm
		return norm
	}

	state := make(map[string]any, 8)
	state["provider"] = provider
	state["model"] = model
	if tools, ok := payload["tools"]; ok {
		state["tools"] = tools
	}
	if sys, ok := payload["system"]; ok {
		state["system"] = sys
	}
	if inst, ok := payload["instructions"]; ok {
		state["instructions"] = inst
	}
	if sysInst, ok := payload["systemInstruction"]; ok {
		state["systemInstruction"] = sysInst
	}
	if msgs, ok := payload["messages"].([]any); ok {
		state["messages"] = normalizeMessagesForHash(msgs, mapToolID)
	}
	if input, ok := payload["input"].([]any); ok {
		state["input"] = normalizeResponsesInputForHash(input, mapToolID)
	}
	if contents, ok := payload["contents"].([]any); ok {
		state["contents"] = contents
	}

	canonicalBytes, err := json.Marshal(state)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(canonicalBytes)
	return hex.EncodeToString(sum[:])
}

func normalizeMessagesForHash(msgs []any, mapToolID func(string) string) []any {
	out := make([]any, 0, len(msgs))
	for _, item := range msgs {
		m, ok := item.(map[string]any)
		if !ok {
			out = append(out, item)
			continue
		}
		cloned := make(map[string]any, len(m))
		for k, v := range m {
			cloned[k] = v
		}
		if tcID, ok := cloned["tool_call_id"].(string); ok {
			cloned["tool_call_id"] = mapToolID(tcID)
		}
		if toolCalls, ok := cloned["tool_calls"].([]any); ok {
			normCalls := make([]any, 0, len(toolCalls))
			for _, tc := range toolCalls {
				tcMap, ok := tc.(map[string]any)
				if !ok {
					normCalls = append(normCalls, tc)
					continue
				}
				tcClone := make(map[string]any, len(tcMap))
				for k, v := range tcMap {
					tcClone[k] = v
				}
				if id, ok := tcClone["id"].(string); ok {
					tcClone["id"] = mapToolID(id)
				}
				normCalls = append(normCalls, tcClone)
			}
			cloned["tool_calls"] = normCalls
		}
		if blocks, ok := cloned["content"].([]any); ok {
			normBlocks := make([]any, 0, len(blocks))
			for _, b := range blocks {
				bMap, ok := b.(map[string]any)
				if !ok {
					normBlocks = append(normBlocks, b)
					continue
				}
				bClone := make(map[string]any, len(bMap))
				for k, v := range bMap {
					bClone[k] = v
				}
				switch bClone["type"] {
				case "tool_use":
					if id, ok := bClone["id"].(string); ok {
						bClone["id"] = mapToolID(id)
					}
				case "tool_result":
					if tuID, ok := bClone["tool_use_id"].(string); ok {
						bClone["tool_use_id"] = mapToolID(tuID)
					}
				}
				normBlocks = append(normBlocks, bClone)
			}
			cloned["content"] = normBlocks
		}
		out = append(out, cloned)
	}
	return out
}

func normalizeResponsesInputForHash(items []any, mapToolID func(string) string) []any {
	out := make([]any, 0, len(items))
	for _, item := range items {
		m, ok := item.(map[string]any)
		if !ok {
			out = append(out, item)
			continue
		}
		cloned := make(map[string]any, len(m))
		for k, v := range m {
			cloned[k] = v
		}
		if cid, ok := cloned["call_id"].(string); ok {
			cloned["call_id"] = mapToolID(cid)
		}
		if cloned["type"] == "function_call" {
			if id, ok := cloned["id"].(string); ok {
				cloned["id"] = mapToolID(id)
			}
		}
		out = append(out, cloned)
	}
	return out
}
