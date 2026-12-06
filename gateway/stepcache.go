package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"sync"
)

const defaultStepCacheSize = 4096

type CacheBreakInfo struct {
	SystemDrift    bool
	ToolsDrift     bool
	PrefixMutation bool
	Count          int
}

type sessionPrefixState struct {
	sysHash   string
	toolsHash string
	msgHashes []string
}

// StepCache tracks bounded SHA-256 hashes of session-scoped canonical request states
// to measure repeat-step potential and detect KV-cache-breaking drifts without storing prompts or completions.
type StepCache struct {
	enabled bool
	maxSize int

	mu          sync.Mutex
	seen        map[string]struct{}
	order       []string
	sessionPrev map[string]sessionPrefixState
}

func NewStepCache() *StepCache {
	enabled := !strings.EqualFold(strings.TrimSpace(getEnvAny([]string{"STENIX_STEP_CACHE", "STENO_STEP_CACHE"}, "true")), "false")
	maxSize := getEnvInt("STEP_CACHE_SIZE", defaultStepCacheSize, 64)
	return &StepCache{
		enabled:     enabled,
		maxSize:     maxSize,
		seen:        make(map[string]struct{}, 128),
		sessionPrev: make(map[string]sessionPrefixState, 64),
	}
}

func (sc *StepCache) Enabled() bool {
	return sc != nil && sc.enabled
}

func (sc *StepCache) Reset() {
	if sc == nil {
		return
	}
	sc.mu.Lock()
	sc.seen = make(map[string]struct{}, 128)
	sc.order = nil
	sc.sessionPrev = make(map[string]sessionPrefixState, 64)
	sc.mu.Unlock()
}

// InspectRequest computes a session-scoped SHA-256 workflow state hash (reporting repeat steps)
// and detects the top-3 KV-cache-breaking patterns (system prompt drift, tool drift, prefix mutation).
func (sc *StepCache) InspectRequest(sessionKey string, provider string, model string, payloadBytes []byte) (repeat bool, key string, breaks CacheBreakInfo) {
	if sc == nil || len(payloadBytes) == 0 {
		return false, "", breaks
	}
	if sessionKey == "" {
		sessionKey = "default"
	}

	var payload map[string]any
	if err := unmarshalUseNumber(payloadBytes, &payload); err != nil {
		return false, "", breaks
	}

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

	// 1. Extract canonical components for both step hashing and cache-break detection.
	sysObj := map[string]any{}
	if sys, ok := payload["system"]; ok {
		sysObj["system"] = sys
	}
	if inst, ok := payload["instructions"]; ok {
		sysObj["instructions"] = inst
	}
	if sysInst, ok := payload["systemInstruction"]; ok {
		sysObj["systemInstruction"] = sysInst
	}

	var normMsgs []any
	if msgs, ok := payload["messages"].([]any); ok {
		normMsgs = normalizeMessagesForHash(msgs, mapToolID)
	}
	var normInput []any
	if input, ok := payload["input"].([]any); ok {
		normInput = normalizeResponsesInputForHash(input, mapToolID)
	}
	contents, _ := payload["contents"].([]any)

	// Extract leading system/developer messages into sysObj for OpenAI Chat format as well.
	var msgHashes []string
	if len(normMsgs) > 0 {
		nonSysStart := 0
		for nonSysStart < len(normMsgs) {
			if m, ok := normMsgs[nonSysStart].(map[string]any); ok {
				role, _ := m["role"].(string)
				if role == "system" || role == "developer" {
					nonSysStart++
					continue
				}
			}
			break
		}
		if nonSysStart > 0 {
			sysObj["leading_system"] = normMsgs[:nonSysStart]
		}
		msgHashes = hashItems(normMsgs[nonSysStart:])
	} else if len(normInput) > 0 {
		msgHashes = hashItems(normInput)
	} else if len(contents) > 0 {
		msgHashes = hashItems(contents)
	}

	sysHash := hashValue(sysObj)
	toolsHash := hashValue(payload["tools"])

	state := make(map[string]any, 9)
	state["session"] = sessionKey
	state["provider"] = provider
	state["model"] = model
	if tools, ok := payload["tools"]; ok {
		state["tools"] = tools
	}
	if len(sysObj) > 0 {
		state["sys"] = sysObj
	}
	if normMsgs != nil {
		state["messages"] = normMsgs
	}
	if normInput != nil {
		state["input"] = normInput
	}
	if contents != nil {
		state["contents"] = contents
	}

	if canonicalBytes, err := marshalNoEscape(state); err == nil {
		sum := sha256.Sum256(canonicalBytes)
		key = hex.EncodeToString(sum[:])
	}

	sc.mu.Lock()
	defer sc.mu.Unlock()

	// Cache-break detection against previous turn in the same session.
	if prev, ok := sc.sessionPrev[sessionKey]; ok {
		isContinuation := len(msgHashes) > len(prev.msgHashes) && len(prev.msgHashes) > 0 && msgHashes[0] == prev.msgHashes[0]
		if isContinuation {
			if sysHash != prev.sysHash {
				breaks.SystemDrift = true
				breaks.Count++
			}
			if toolsHash != prev.toolsHash {
				breaks.ToolsDrift = true
				breaks.Count++
			}
			for i := 0; i < len(prev.msgHashes); i++ {
				if msgHashes[i] != prev.msgHashes[i] {
					breaks.PrefixMutation = true
					breaks.Count++
					break
				}
			}
		}
	}
	if len(sc.sessionPrev) >= sc.maxSize {
		// Simple bounded reset if too many unique sessions accumulate.
		sc.sessionPrev = make(map[string]sessionPrefixState, 64)
	}
	sc.sessionPrev[sessionKey] = sessionPrefixState{
		sysHash:   sysHash,
		toolsHash: toolsHash,
		msgHashes: msgHashes,
	}

	if !sc.enabled || key == "" {
		return false, key, breaks
	}

	if _, exists := sc.seen[key]; exists {
		return true, key, breaks
	}

	if len(sc.order) >= sc.maxSize {
		evict := sc.order[0]
		sc.order = sc.order[1:]
		delete(sc.seen, evict)
	}
	sc.seen[key] = struct{}{}
	sc.order = append(sc.order, key)
	return false, key, breaks
}

// CheckAndRecord preserves compatibility for callers that only need repeat-step status.
func (sc *StepCache) CheckAndRecord(provider string, model string, payloadBytes []byte) (bool, string) {
	repeat, key, _ := sc.InspectRequest("default", provider, model, payloadBytes)
	return repeat, key
}

func hashValue(v any) string {
	if v == nil {
		return ""
	}
	b, err := marshalNoEscape(v)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:8])
}

func hashItems(items []any) []string {
	out := make([]string, 0, len(items))
	for _, it := range items {
		out = append(out, hashValue(it))
	}
	return out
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
