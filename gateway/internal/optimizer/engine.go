package optimizer

import (
	"context"
	"crypto/sha256"
	"strings"
	"sync"
	"time"

	"stenix/internal/config"
	"stenix/internal/model"
)

const (
	maxCacheableBytes    = 256 * 1024
	defaultResultCacheMB = 32 * 1024 * 1024
)

type pruneResult struct {
	out   string
	stats model.SafetyStats
}

type resultCache struct {
	mu       sync.Mutex
	m        map[[32]byte]pruneResult
	order    [][32]byte
	max      int
	maxBytes int
	curBytes int
}

func newResultCache(maxEntries, maxBytes int) *resultCache {
	return &resultCache{
		m:        make(map[[32]byte]pruneResult),
		max:      maxEntries,
		maxBytes: maxBytes,
	}
}

func (c *resultCache) get(k [32]byte) (pruneResult, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	r, ok := c.m[k]
	return r, ok
}

func (c *resultCache) put(k [32]byte, r pruneResult) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, ok := c.m[k]; ok {
		return
	}
	entryBytes := len(r.out) + 64
	if c.maxBytes > 0 && entryBytes > c.maxBytes {
		return
	}
	for len(c.order) > 0 && (len(c.order) >= c.max || (c.maxBytes > 0 && c.curBytes+entryBytes > c.maxBytes)) {
		evictKey := c.order[0]
		if evictVal, ok := c.m[evictKey]; ok {
			c.curBytes -= len(evictVal.out) + 64
			delete(c.m, evictKey)
		}
		c.order = c.order[1:]
	}
	c.m[k] = r
	c.curBytes += entryBytes
	c.order = append(c.order, k)
}

// Engine executes the 3-stage payload optimization & safety pipeline.
type Engine struct {
	folder      *StateFolder
	foldTimeout time.Duration
	cacheMode   string
	keepRecent  int
	safety      config.SafetyConfig
	cache       *resultCache
}

func NewEngine(cfg config.Config, folder *StateFolder) *Engine {
	foldTimeout := cfg.FoldTimeout
	if foldTimeout <= 0 {
		foldTimeout = 1500 * time.Millisecond
	}
	cacheMode := cfg.CacheMode
	if cacheMode != config.CacheModeWindowed {
		cacheMode = config.CacheModePrefixLock
	}
	keepRecent := cfg.KeepRecent
	if keepRecent < 1 {
		keepRecent = 3
	}
	safety := cfg.Safety
	if safety.Mode == "" {
		safety.Mode = config.SafeModeFlag
	}
	return &Engine{
		folder:      folder,
		foldTimeout: foldTimeout,
		cacheMode:   cacheMode,
		keepRecent:  keepRecent,
		safety:      safety,
		cache:       newResultCache(1024, defaultResultCacheMB),
	}
}

func (e *Engine) CacheMode() string               { return e.cacheMode }
func (e *Engine) FoldTimeout() time.Duration      { return e.foldTimeout }
func (e *Engine) SafetyConfig() config.SafetyConfig { return e.safety }
func (e *Engine) FolderEnabled() bool             { return e.folder.Enabled() }

// Optimize normalizes tool schemas, prunes and safety-scans tool outputs across OpenAI,
// Anthropic, and Gemini payloads, and optionally folds stale history.
func (e *Engine) Optimize(ctx context.Context, raw []byte) ([]byte, model.OptimizationStats, error) {
	stats := model.OptimizationStats{OriginalBytes: len(raw), PrunedBytes: len(raw)}

	var payload map[string]any
	if err := UnmarshalUseNumber(raw, &payload); err != nil {
		return raw, stats, err
	}
	if m, ok := payload["model"].(string); ok {
		stats.Model = strings.TrimSpace(m)
	}

	_, hasTools := payload["tools"]
	_, hasMessages := payload["messages"]
	inputItems, hasInputArr := payload["input"].([]any)
	hasResponsesInput := hasInputArr && len(inputItems) > 0 && isMap(inputItems[0])
	_, hasContents := payload["contents"]

	if !hasTools && !hasMessages && !hasResponsesInput && !hasContents {
		stats.Bypassed = true
		return raw, stats, nil
	}

	if tools, ok := payload["tools"].([]any); ok {
		payload["tools"] = canonicalizeTools(tools)
	}

	if msgs, ok := payload["messages"].([]any); ok {
		cutoff := e.pruneCutoff(len(msgs))
		for i := 0; i < cutoff; i++ {
			if msg, ok := msgs[i].(map[string]any); ok {
				stats.Safety.Merge(pruneMessageToolOutputs(msg, e.PruneString))
			}
		}
		if e.folder != nil && !(e.safety.Mode != config.SafeModeOff && stats.Safety.HistoryFindings > 0) {
			foldCtx, cancel := context.WithTimeout(ctx, e.foldTimeout)
			compacted, didFold := e.folder.FoldHistory(foldCtx, msgs)
			cancel()
			payload["messages"] = compacted
			stats.Folded = didFold
		}
	}

	if hasResponsesInput {
		e.pruneResponsesInput(inputItems, &stats.Safety)
	}

	if contents, ok := payload["contents"].([]any); ok {
		e.pruneGeminiContents(contents, &stats.Safety)
	}

	out, err := MarshalNoEscape(payload)
	if err != nil {
		return raw, stats, err
	}
	stats.PrunedBytes = len(out)
	if stats.OriginalBytes > stats.PrunedBytes {
		stats.ApproxSaved = (stats.OriginalBytes - stats.PrunedBytes) / 4
	}
	return out, stats, nil
}

func (e *Engine) pruneResponsesInput(items []any, safety *model.SafetyStats) {
	cutoff := e.pruneCutoff(len(items))
	for i := 0; i < cutoff; i++ {
		item, ok := items[i].(map[string]any)
		if !ok || item["type"] != "function_call_output" {
			continue
		}
		switch o := item["output"].(type) {
		case string:
			pruned, s := e.PruneString(o)
			item["output"] = pruned
			safety.Merge(s)
		case []any:
			safety.Merge(pruneTextBlocks(o, e.PruneString))
		}
	}
}

func (e *Engine) pruneGeminiContents(contents []any, safety *model.SafetyStats) {
	cutoff := e.pruneCutoff(len(contents))
	for i := 0; i < cutoff; i++ {
		contentObj, ok := contents[i].(map[string]any)
		if !ok {
			continue
		}
		parts, ok := contentObj["parts"].([]any)
		if !ok {
			continue
		}
		for _, p := range parts {
			part, ok := p.(map[string]any)
			if !ok {
				continue
			}
			fnResp, ok := part["functionResponse"].(map[string]any)
			if !ok {
				continue
			}
			respVal, exists := fnResp["response"]
			if !exists {
				continue
			}
			switch typed := respVal.(type) {
			case map[string]any:
				pruned, s := e.pruneJSONObject(typed)
				fnResp["response"] = pruned
				safety.Merge(s)
			case string:
				pruned, s := e.PruneString(typed)
				fnResp["response"] = pruned
				safety.Merge(s)
			}
		}
	}
}

// PruneString prunes and scans a tool output string using the byte-bounded dedupe cache.
func (e *Engine) PruneString(s string) (string, model.SafetyStats) {
	if len(s) > maxCacheableBytes || e.cache == nil {
		out, st := PruneContentStringWithSafety(s, e.safety)
		st.HistoryFindings = st.Risky()
		return out, st
	}
	k := sha256.Sum256([]byte("S\x00" + s))
	if r, ok := e.cache.get(k); ok {
		return r.out, model.SafetyStats{HistoryFindings: r.stats.Risky()}
	}
	out, st := PruneContentStringWithSafety(s, e.safety)
	e.cache.put(k, pruneResult{out: out, stats: st})
	st.HistoryFindings = st.Risky()
	return out, st
}

func (e *Engine) pruneJSONObject(m map[string]any) (any, model.SafetyStats) {
	if e.cache != nil {
		if raw, err := MarshalNoEscape(m); err == nil && len(raw) <= maxCacheableBytes {
			k := sha256.Sum256(append([]byte("J\x00"), raw...))
			if r, ok := e.cache.get(k); ok {
				var cachedObj any
				if UnmarshalUseNumber([]byte(r.out), &cachedObj) == nil {
					return cachedObj, model.SafetyStats{HistoryFindings: r.stats.Risky()}
				}
			}
			pruned, st := pruneAnyWithSafety(m, e.safety)
			if outBytes, err := MarshalNoEscape(pruned); err == nil {
				e.cache.put(k, pruneResult{out: string(outBytes), stats: st})
			}
			st.HistoryFindings = st.Risky()
			return pruned, st
		}
	}
	pruned, st := pruneAnyWithSafety(m, e.safety)
	st.HistoryFindings = st.Risky()
	return pruned, st
}

func (e *Engine) pruneCutoff(total int) int {
	if e.cacheMode == config.CacheModePrefixLock {
		return total
	}
	if total <= e.keepRecent {
		return 0
	}
	return total - e.keepRecent
}

func pruneMessageToolOutputs(msg map[string]any, prune func(string) (string, model.SafetyStats)) model.SafetyStats {
	var stats model.SafetyStats
	role, _ := msg["role"].(string)
	switch role {
	case "tool":
		if content, ok := msg["content"].(string); ok {
			pruned, s := prune(content)
			msg["content"] = pruned
			stats.Merge(s)
		} else if blocks, ok := msg["content"].([]any); ok {
			stats.Merge(pruneTextBlocks(blocks, prune))
		}
	case "user":
		if blocks, ok := msg["content"].([]any); ok {
			for _, b := range blocks {
				block, ok := b.(map[string]any)
				if !ok || block["type"] != "tool_result" {
					continue
				}
				switch c := block["content"].(type) {
				case string:
					pruned, s := prune(c)
					block["content"] = pruned
					stats.Merge(s)
				case []any:
					stats.Merge(pruneTextBlocks(c, prune))
				}
			}
		}
	}
	return stats
}

func pruneTextBlocks(blocks []any, prune func(string) (string, model.SafetyStats)) model.SafetyStats {
	var stats model.SafetyStats
	for _, b := range blocks {
		block, ok := b.(map[string]any)
		if !ok {
			continue
		}
		switch block["type"] {
		case "text", "input_text", "output_text":
			if txt, ok := block["text"].(string); ok {
				pruned, s := prune(txt)
				block["text"] = pruned
				stats.Merge(s)
			}
		}
	}
	return stats
}

// PruneContentStringWithSafety prunes JSON, HTML, or plain-text content and optionally wraps it.
func PruneContentStringWithSafety(s string, cfg config.SafetyConfig) (string, model.SafetyStats) {
	out, st := pruneContentInner(s, cfg)
	if cfg.UntrustedLabel && cfg.Mode != config.SafeModeOff && strings.TrimSpace(out) != "" {
		out = WrapUntrustedContent(out)
	}
	return out, st
}

func pruneContentInner(s string, cfg config.SafetyConfig) (string, model.SafetyStats) {
	var stats model.SafetyStats
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return s, stats
	}

	if (strings.HasPrefix(trimmed, "{") && strings.HasSuffix(trimmed, "}")) ||
		(strings.HasPrefix(trimmed, "[") && strings.HasSuffix(trimmed, "]")) {
		var parsed any
		if err := UnmarshalUseNumber([]byte(trimmed), &parsed); err == nil {
			pruned, ps := pruneAnyWithSafety(parsed, cfg)
			stats.Merge(ps)
			if b, err := MarshalNoEscape(pruned); err == nil {
				return string(b), stats
			}
		}
	}

	if LooksLikeHTML(trimmed) {
		return PruneHTMLWithSafety(trimmed, cfg)
	}

	out, ts := scanText(PrunePlainText(trimmed), cfg)
	stats.Merge(ts)
	return out, stats
}

// PrunePlainText preserves code indentation while normalizing CRLF and excess blank lines.
func PrunePlainText(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	lines := strings.Split(s, "\n")
	out := make([]string, 0, len(lines))
	blankRun := 0

	for _, line := range lines {
		cleanLine := strings.TrimRight(line, " \t")
		if cleanLine == "" {
			blankRun++
			if blankRun > 1 {
				continue
			}
		} else {
			blankRun = 0
		}
		out = append(out, cleanLine)
	}

	return strings.Trim(strings.Join(out, "\n"), "\n")
}

func isMap(v any) bool {
	_, ok := v.(map[string]any)
	return ok
}
