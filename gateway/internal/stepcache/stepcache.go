package stepcache

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"sync"

	"stenix/internal/model"
	"stenix/internal/optimizer"
)

type sessionPrefixState struct {
	sysHash   string
	toolsHash string
	msgHashes []string
}

// Tracker measures session-scoped repeat-step potential and detects KV-cache-breaking drifts
// using SHA-256 hashes only (zero prompts or completions retained).
type Tracker struct {
	enabled bool
	maxSize int

	mu          sync.Mutex
	seen        map[string]struct{}
	order       []string
	sessionPrev map[string]sessionPrefixState
}

func NewTracker(enabled bool, maxSize int) *Tracker {
	if maxSize < 64 {
		maxSize = 4096
	}
	return &Tracker{
		enabled:     enabled,
		maxSize:     maxSize,
		seen:        make(map[string]struct{}, 128),
		sessionPrev: make(map[string]sessionPrefixState, 64),
	}
}

func (t *Tracker) Enabled() bool {
	return t != nil && t.enabled
}

func (t *Tracker) Reset() {
	if t == nil {
		return
	}
	t.mu.Lock()
	t.seen = make(map[string]struct{}, 128)
	t.order = nil
	t.sessionPrev = make(map[string]sessionPrefixState, 64)
	t.mu.Unlock()
}

// InspectRequest computes a session-scoped workflow state hash and checks for mid-session cache breaks.
func (t *Tracker) InspectRequest(sessionKey, provider, modelName string, payloadBytes []byte) (repeat bool, key string, breaks model.CacheBreakInfo) {
	if t == nil || len(payloadBytes) == 0 {
		return false, "", breaks
	}
	if sessionKey == "" {
		sessionKey = "default"
	}

	var payload map[string]any
	if err := optimizer.UnmarshalUseNumber(payloadBytes, &payload); err != nil {
		return false, "", breaks
	}
	if m, ok := payload["model"].(string); ok && strings.TrimSpace(m) != "" {
		modelName = strings.TrimSpace(m)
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

	sysObj := extractSystemMap(payload)
	normMsgs, normInput, contents := extractCanonicalTurns(payload, mapToolID)
	msgHashes := computeMessageHashes(sysObj, normMsgs, normInput, contents)

	sysHash := hashValue(sysObj)
	toolsHash := hashValue(payload["tools"])

	state := map[string]any{
		"session":  sessionKey,
		"provider": provider,
		"model":    modelName,
	}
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

	if canonicalBytes, err := optimizer.MarshalNoEscape(state); err == nil {
		sum := sha256.Sum256(canonicalBytes)
		key = hex.EncodeToString(sum[:])
	}

	t.mu.Lock()
	defer t.mu.Unlock()

	if prev, ok := t.sessionPrev[sessionKey]; ok {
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
	if len(t.sessionPrev) >= t.maxSize {
		t.sessionPrev = make(map[string]sessionPrefixState, 64)
	}
	t.sessionPrev[sessionKey] = sessionPrefixState{
		sysHash:   sysHash,
		toolsHash: toolsHash,
		msgHashes: msgHashes,
	}

	if !t.enabled || key == "" {
		return false, key, breaks
	}
	if _, exists := t.seen[key]; exists {
		return true, key, breaks
	}
	if len(t.order) >= t.maxSize {
		delete(t.seen, t.order[0])
		t.order = t.order[1:]
	}
	t.seen[key] = struct{}{}
	t.order = append(t.order, key)
	return false, key, breaks
}

func extractSystemMap(payload map[string]any) map[string]any {
	sysObj := map[string]any{}
	for _, k := range []string{"system", "instructions", "systemInstruction"} {
		if v, ok := payload[k]; ok {
			sysObj[k] = v
		}
	}
	return sysObj
}

func extractCanonicalTurns(payload map[string]any, mapToolID func(string) string) (normMsgs, normInput, contents []any) {
	if msgs, ok := payload["messages"].([]any); ok {
		normMsgs = normalizeMessagesForHash(msgs, mapToolID)
	}
	if input, ok := payload["input"].([]any); ok {
		normInput = normalizeResponsesInputForHash(input, mapToolID)
	}
	contents, _ = payload["contents"].([]any)
	return normMsgs, normInput, contents
}

func computeMessageHashes(sysObj map[string]any, normMsgs, normInput, contents []any) []string {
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
		return hashItems(normMsgs[nonSysStart:])
	}
	if len(normInput) > 0 {
		return hashItems(normInput)
	}
	if len(contents) > 0 {
		return hashItems(contents)
	}
	return nil
}

func hashValue(v any) string {
	if v == nil {
		return ""
	}
	b, err := optimizer.MarshalNoEscape(v)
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
		cloned := cloneMap(m)
		if tcID, ok := cloned["tool_call_id"].(string); ok {
			cloned["tool_call_id"] = mapToolID(tcID)
		}
		if toolCalls, ok := cloned["tool_calls"].([]any); ok {
			normCalls := make([]any, 0, len(toolCalls))
			for _, tc := range toolCalls {
				if tcMap, ok := tc.(map[string]any); ok {
					tcClone := cloneMap(tcMap)
					if id, ok := tcClone["id"].(string); ok {
						tcClone["id"] = mapToolID(id)
					}
					normCalls = append(normCalls, tcClone)
				} else {
					normCalls = append(normCalls, tc)
				}
			}
			cloned["tool_calls"] = normCalls
		}
		if blocks, ok := cloned["content"].([]any); ok {
			normBlocks := make([]any, 0, len(blocks))
			for _, b := range blocks {
				if bMap, ok := b.(map[string]any); ok {
					bClone := cloneMap(bMap)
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
				} else {
					normBlocks = append(normBlocks, b)
				}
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
		cloned := cloneMap(m)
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

func cloneMap(m map[string]any) map[string]any {
	c := make(map[string]any, len(m))
	for k, v := range m {
		c[k] = v
	}
	return c
}
