package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	stdhtml "html"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/html"
)

type OptimizationStats struct {
	Model         string
	OriginalBytes int
	PrunedBytes   int
	ApproxSaved   int
	Folded        bool
	Bypassed      bool
	Safety        SafetyStats
}

const (
	maxCacheableBytes    = 256 * 1024
	defaultResultCacheMB = 32 * 1024 * 1024
)

// marshalNoEscape marshals without Go's default HTML escaping. json.Marshal rewrites < > & as
// \u003c \u003e \u0026, which can make a pruned HTML payload LARGER than the original on the wire.
func marshalNoEscape(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimRight(buf.Bytes(), "\n"), nil
}

// unmarshalUseNumber keeps numbers as json.Number so large integers (seeds, ids) are not rounded
// through float64 when the payload is re-marshaled.
func unmarshalUseNumber(raw []byte, v any) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	return dec.Decode(v)
}

type pruneResult struct {
	out   string
	stats SafetyStats
}

type resultCache struct {
	mu       sync.Mutex
	m        map[[32]byte]pruneResult
	order    [][32]byte
	max      int
	maxBytes int
	curBytes int
}

func newResultCache(max int) *resultCache {
	return newBoundedResultCache(max, defaultResultCacheMB)
}

func newBoundedResultCache(maxEntries int, maxBytes int) *resultCache {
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

type OptimizationEngine struct {
	folder      *StateFolder
	foldTimeout time.Duration
	cacheMode   string
	keepRecent  int
	safety      SafetyConfig
	cache       *resultCache
}

func NewOptimizationEngine(folder *StateFolder) *OptimizationEngine {
	ms := 1500
	if v := os.Getenv("FOLD_TIMEOUT_MS"); v != "" {
		if parsed, err := strconv.Atoi(v); err == nil && parsed > 0 {
			ms = parsed
		}
	}

	cacheMode := strings.ToLower(strings.TrimSpace(getEnvAny([]string{"STENIX_CACHE_MODE", "STENO_CACHE_MODE"}, "prefix_lock")))
	if cacheMode != "windowed" {
		cacheMode = "prefix_lock"
	}

	keepRecent := 3
	if v := getEnvAny([]string{"STENIX_KEEP_RECENT", "STENO_KEEP_RECENT"}, ""); v != "" {
		if parsed, err := strconv.Atoi(v); err == nil && parsed >= 1 {
			keepRecent = parsed
		}
	}

	return &OptimizationEngine{
		folder:      folder,
		foldTimeout: time.Duration(ms) * time.Millisecond,
		cacheMode:   cacheMode,
		keepRecent:  keepRecent,
		safety:      LoadSafetyConfig(),
		cache:       newResultCache(1024),
	}
}

func (e *OptimizationEngine) pruneString(s string) (string, SafetyStats) {
	if len(s) > maxCacheableBytes || e.cache == nil {
		out, st := pruneContentStringWithSafety(s, e.safety)
		st.HistoryFindings = st.Risky()
		return out, st
	}
	k := sha256.Sum256([]byte("S\x00" + s))
	if r, ok := e.cache.get(k); ok {
		// Seen on an earlier turn: output is identical, report nothing new.
		return r.out, SafetyStats{HistoryFindings: r.stats.Risky()}
	}
	out, st := pruneContentStringWithSafety(s, e.safety)
	e.cache.put(k, pruneResult{out: out, stats: st})
	st.HistoryFindings = st.Risky()
	return out, st
}

func (e *OptimizationEngine) pruneJSONObject(m map[string]any) (any, SafetyStats) {
	if e.cache != nil {
		if raw, err := marshalNoEscape(m); err == nil && len(raw) <= maxCacheableBytes {
			k := sha256.Sum256(append([]byte("J\x00"), raw...))
			if r, ok := e.cache.get(k); ok {
				var cachedObj any
				if unmarshalUseNumber([]byte(r.out), &cachedObj) == nil {
					return cachedObj, SafetyStats{HistoryFindings: r.stats.Risky()}
				}
			}
			pruned, st := pruneAnyWithSafety(m, e.safety)
			if outBytes, err := marshalNoEscape(pruned); err == nil {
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

func (e *OptimizationEngine) Optimize(ctx context.Context, raw []byte) ([]byte, OptimizationStats, error) {
	stats := OptimizationStats{OriginalBytes: len(raw), PrunedBytes: len(raw)}

	var payload map[string]any
	if err := unmarshalUseNumber(raw, &payload); err != nil {
		return raw, stats, err
	}
	if m, ok := payload["model"].(string); ok {
		stats.Model = strings.TrimSpace(m)
	}

	_, hasTools := payload["tools"]
	_, hasMessages := payload["messages"]
	inputItems, hasInputArr := payload["input"].([]any)
	hasResponsesInput := false
	if hasInputArr && len(inputItems) > 0 {
		if _, isObj := inputItems[0].(map[string]any); isObj {
			hasResponsesInput = true
		}
	}
	_, hasContents := payload["contents"]

	// Pass through non-chat JSON endpoints (embeddings, moderations, etc.) untouched.
	if !hasTools && !hasMessages && !hasResponsesInput && !hasContents {
		stats.Bypassed = true
		return raw, stats, nil
	}

	// Stage 1: Canonicalize tool schemas (sorted keys + whitespace trim, preserving JSON Schema structure).
	if tools, ok := payload["tools"].([]any); ok {
		payload["tools"] = canonicalizeTools(tools)
	}

	// Stage 2A: OpenAI Chat Completions & Anthropic Messages API (payload["messages"]).
	if msgs, ok := payload["messages"].([]any); ok {
		cutoff := e.pruneCutoff(len(msgs))
		for i := 0; i < cutoff; i++ {
			msg, ok := msgs[i].(map[string]any)
			if !ok {
				continue
			}
			stats.Safety.Merge(pruneMessageToolOutputs(msg, e.pruneString))
		}

		// Stage 3: Cache-friendly, turn-boundary-safe local semantic folding.
		// Skip folding when risky safety findings exist in history so injected text isn't laundered into user summaries.
		if e.folder != nil && !(e.safety.Mode != SafeModeOff && stats.Safety.HistoryFindings > 0) {
			foldCtx, cancel := context.WithTimeout(ctx, e.foldTimeout)
			compacted, didFold := e.folder.FoldHistory(foldCtx, msgs)
			cancel()
			payload["messages"] = compacted
			stats.Folded = didFold
		}
	}

	// Stage 2B: OpenAI Responses API (payload["input"] as item array).
	if hasResponsesInput {
		cutoff := e.pruneCutoff(len(inputItems))
		for i := 0; i < cutoff; i++ {
			item, ok := inputItems[i].(map[string]any)
			if !ok {
				continue
			}
			if item["type"] == "function_call_output" {
				switch o := item["output"].(type) {
				case string:
					pruned, s := e.pruneString(o)
					item["output"] = pruned
					stats.Safety.Merge(s)
				case []any:
					stats.Safety.Merge(pruneTextBlocks(o, e.pruneString))
				}
			}
		}
	}

	// Stage 2C: Google Gemini native API (payload["contents"]).
	if contents, ok := payload["contents"].([]any); ok {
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
				if fnResp, ok := part["functionResponse"].(map[string]any); ok {
					if respVal, exists := fnResp["response"]; exists {
						switch typed := respVal.(type) {
						case map[string]any:
							p, s := e.pruneJSONObject(typed)
							fnResp["response"] = p
							stats.Safety.Merge(s)
						case string:
							pruned, s := e.pruneString(typed)
							fnResp["response"] = pruned
							stats.Safety.Merge(s)
						}
					}
				}
			}
		}
	}

	out, err := marshalNoEscape(payload)
	if err != nil {
		return raw, stats, err
	}

	stats.PrunedBytes = len(out)
	if stats.OriginalBytes > stats.PrunedBytes {
		stats.ApproxSaved = (stats.OriginalBytes - stats.PrunedBytes) / 4
	}
	return out, stats, nil
}

func (e *OptimizationEngine) pruneCutoff(total int) int {
	// prefix_lock prunes tool outputs deterministically on arrival so historical turns
	// never mutate on later turns and break provider KV/prompt caches.
	if e.cacheMode == "prefix_lock" {
		return total
	}
	if total <= e.keepRecent {
		return 0
	}
	return total - e.keepRecent
}

func pruneMessageToolOutputs(msg map[string]any, prune func(string) (string, SafetyStats)) SafetyStats {
	var stats SafetyStats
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

func pruneTextBlocks(blocks []any, prune func(string) (string, SafetyStats)) SafetyStats {
	var stats SafetyStats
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

// --- Tool Schema Canonicalizer (Lossless & Schema-Safe) ---

func canonicalizeTools(tools []any) []any {
	out := make([]any, 0, len(tools))
	for _, t := range tools {
		out = append(out, canonicalizeSchemaValue(t, false))
	}
	return out
}

func canonicalizeSchemaValue(v any, preserveValues bool) any {
	switch val := v.(type) {
	case map[string]any:
		clean := make(map[string]any, len(val))
		for k, item := range val {
			if item == nil && !preserveValues {
				// Preserve explicit null inside default/const/enum schemas, drop null metadata elsewhere.
				continue
			}
			childPreserve := preserveValues || k == "enum" || k == "default" || k == "const" || k == "examples"
			clean[k] = canonicalizeSchemaValue(item, childPreserve)
		}
		return clean
	case []any:
		clean := make([]any, 0, len(val))
		for _, item := range val {
			clean = append(clean, canonicalizeSchemaValue(item, preserveValues))
		}
		return clean
	case string:
		if preserveValues {
			return val
		}
		return strings.TrimSpace(val)
	default:
		return val
	}
}

// --- Deterministic JSON, HTML & Plain Text Pruners ---

func pruneContentString(s string) string {
	pruned, _ := pruneContentStringWithSafety(s, SafetyConfig{Mode: SafeModeFlag})
	return pruned
}

func pruneContentStringWithSafety(s string, cfg SafetyConfig) (string, SafetyStats) {
	out, st := pruneContentInner(s, cfg)
	if cfg.UntrustedLabel && cfg.Mode != SafeModeOff && strings.TrimSpace(out) != "" {
		out = wrapUntrustedContent(out)
	}
	return out, st
}

func pruneContentInner(s string, cfg SafetyConfig) (string, SafetyStats) {
	var stats SafetyStats
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return s, stats
	}

	if (strings.HasPrefix(trimmed, "{") && strings.HasSuffix(trimmed, "}")) ||
		(strings.HasPrefix(trimmed, "[") && strings.HasSuffix(trimmed, "]")) {
		var parsed any
		if err := unmarshalUseNumber([]byte(trimmed), &parsed); err == nil {
			pruned, ps := pruneAnyWithSafety(parsed, cfg)
			stats.Merge(ps)
			if b, err := marshalNoEscape(pruned); err == nil {
				return string(b), stats
			}
		}
	}

	if looksLikeHTML(trimmed) {
		return pruneHTMLWithSafety(trimmed, cfg)
	}

	out, ts := scanText(prunePlainText(trimmed), cfg)
	stats.Merge(ts)
	return out, stats
}

var htmlTagRe = regexp.MustCompile(`(?i)<(html|body|div|span|p|a|table|main|section|article|form|ul|ol|li|nav|header|footer|button|input|select|textarea|label|img|h[1-6])\b`)

func looksLikeCode(s string) bool {
	for _, m := range []string{"className=", "=> {", "export default", "import {", "```", "#include", "func ("} {
		if strings.Contains(s, m) {
			return true
		}
	}
	return false
}

func looksLikeHTML(s string) bool {
	head := s
	if len(head) > 2048 {
		head = head[:2048]
	}
	lower := strings.ToLower(head)
	if strings.Contains(lower, "<!doctype html") || strings.Contains(lower, "<html") {
		return true
	}
	t := strings.TrimSpace(s)
	if !strings.HasPrefix(t, "<") || looksLikeCode(t) {
		return false
	}
	return len(htmlTagRe.FindAllStringIndex(t, 3)) >= 2
}

func prunePlainText(s string) string {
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

func scanText(s string, cfg SafetyConfig) (string, SafetyStats) {
	var st SafetyStats
	if cfg.Mode == SafeModeOff || s == "" {
		return s, st
	}
	cleaned, inv, susp := inspectAndSanitizeText(s, cfg.Mode == SafeModeSanitize, false)
	st.InvisibleChars += inv
	st.SuspiciousPhrases += susp
	if cfg.Mode == SafeModeSanitize {
		return cleaned, st
	}
	return s, st
}

func pruneAnyWithSafety(v any, cfg SafetyConfig) (any, SafetyStats) {
	var stats SafetyStats
	switch val := v.(type) {
	case map[string]any:
		clean := make(map[string]any, len(val))
		for k, item := range val {
			p, s := pruneAnyWithSafety(item, cfg)
			stats.Merge(s)
			if !isEmpty(p) {
				clean[k] = p
			}
		}
		return clean, stats
	case []any:
		clean := make([]any, 0, len(val))
		for _, item := range val {
			p, s := pruneAnyWithSafety(item, cfg)
			stats.Merge(s)
			if !isEmpty(p) {
				clean = append(clean, p)
			}
		}
		return clean, stats
	case string:
		t := strings.TrimSpace(val)
		t, s := scanText(t, cfg)
		stats.Merge(s)
		return t, stats
	default:
		return val, stats
	}
}

func pruneAny(v any) any {
	switch val := v.(type) {
	case map[string]any:
		clean := make(map[string]any, len(val))
		for k, item := range val {
			if pruned := pruneAny(item); !isEmpty(pruned) {
				clean[k] = pruned
			}
		}
		return clean
	case []any:
		clean := make([]any, 0, len(val))
		for _, item := range val {
			if pruned := pruneAny(item); !isEmpty(pruned) {
				clean = append(clean, pruned)
			}
		}
		return clean
	case string:
		return strings.TrimSpace(val)
	default:
		return val
	}
}

func isEmpty(v any) bool {
	if v == nil {
		return true
	}
	switch val := v.(type) {
	case string:
		return strings.TrimSpace(val) == ""
	case []any:
		return len(val) == 0
	case map[string]any:
		return len(val) == 0
	}
	return false
}

// Container tags whose entire subtree should be discarded.
var containerSkipTags = map[string]bool{
	"script": true, "style": true, "svg": true, "noscript": true,
	"head": true, "iframe": true, "template": true,
}

// Void/empty tags to omit without touching skip stack (they have no closing tag).
var voidSkipTags = map[string]bool{
	"meta": true, "link": true, "base": true, "area": true,
	"embed": true, "param": true, "source": true, "track": true,
	"col": true, "wbr": true,
}

var allowedAttrs = map[string]bool{
	"id": true, "name": true, "href": true, "role": true, "type": true,
	"value": true, "placeholder": true, "aria-label": true, "title": true,
	"alt": true, "disabled": true, "checked": true, "for": true,
	"action": true, "method": true, "selected": true, "readonly": true,
	"required": true,
}

var scannableTextAttrs = map[string]bool{
	"alt": true, "title": true, "aria-label": true, "placeholder": true, "value": true,
}

// Tags whose start implicitly closes an open element of the listed types.
var impliedClose = map[string][]string{
	"li":     {"li"},
	"p":      {"p"},
	"dt":     {"dt", "dd"},
	"dd":     {"dt", "dd"},
	"option": {"option"},
	"td":     {"td", "th"},
	"th":     {"td", "th"},
	"tr":     {"td", "th", "tr"},
	"thead":  {"td", "th", "tr", "thead", "tbody", "tfoot"},
	"tbody":  {"td", "th", "tr", "thead", "tbody", "tfoot"},
	"tfoot":  {"td", "th", "tr", "thead", "tbody", "tfoot"},
}

var blockTags = map[string]bool{
	"div": true, "p": true, "li": true, "ul": true, "ol": true, "tr": true, "table": true,
	"section": true, "article": true, "main": true, "nav": true, "header": true,
	"footer": true, "form": true, "h1": true, "h2": true, "h3": true, "h4": true,
	"h5": true, "h6": true, "br": true,
}

func isSpaceByte(b byte) bool {
	return b == ' ' || b == '\n' || b == '\t' || b == '\r'
}

func escapeText(s string) string {
	s = strings.ReplaceAll(s, "&", "&amp;")
	s = strings.ReplaceAll(s, "<", "&lt;")
	return strings.ReplaceAll(s, ">", "&gt;")
}

func popImplied(stack []htmlSkipFrame, tag string) []htmlSkipFrame {
	closers, ok := impliedClose[tag]
	if !ok {
		return stack
	}
	for len(stack) > 0 {
		top := stack[len(stack)-1].tag
		match := false
		for _, c := range closers {
			if c == top {
				match = true
				break
			}
		}
		if !match {
			break
		}
		stack = stack[:len(stack)-1]
	}
	return stack
}

func isHiddenInput(tag string, attrs []html.Attribute) bool {
	if tag != "input" {
		return false
	}
	for _, a := range attrs {
		if a.Key == "type" && strings.EqualFold(strings.TrimSpace(a.Val), "hidden") {
			return true
		}
	}
	return false
}

type htmlSkipFrame struct {
	tag      string
	isHidden bool
}

func asciiToLower(b []byte) string {
	hasUpper := false
	for _, c := range b {
		if c >= 'A' && c <= 'Z' {
			hasUpper = true
			break
		}
	}
	if !hasUpper {
		return string(b)
	}
	buf := make([]byte, len(b))
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			buf[i] = c + ('a' - 'A')
		} else {
			buf[i] = c
		}
	}
	return string(buf)
}

func readTagAttrs(tok *html.Tokenizer, hasAttr bool) (attrs []html.Attribute, hidden bool, ariaHidden bool) {
	if !hasAttr {
		return nil, false, false
	}
	for hasAttr {
		k, v, more := tok.TagAttr()
		key := asciiToLower(k)
		val := string(v)
		attrs = append(attrs, html.Attribute{Key: key, Val: val})
		switch key {
		case "hidden":
			if !strings.EqualFold(strings.TrimSpace(val), "false") {
				hidden = true
			}
		case "aria-hidden":
			if strings.EqualFold(strings.TrimSpace(val), "true") {
				ariaHidden = true
			}
		case "style":
			if isHiddenStyle(val) {
				hidden = true
			}
		}
		hasAttr = more
	}
	return attrs, hidden, ariaHidden
}

func writeFilteredAttrsSlice(out *bytes.Buffer, attrs []html.Attribute, cfg SafetyConfig, stats *SafetyStats) {
	sanitize := cfg.Mode == SafeModeSanitize
	for _, attr := range attrs {
		key := attr.Key
		if !allowedAttrs[key] && !cfg.KeepAttrs[key] {
			continue
		}
		val := attr.Val
		if cfg.Mode != SafeModeOff && val != "" {
			// Every kept attribute is scanned (href, id, name, action, data-testid... can carry payloads too);
			// the "unusually long" heuristic applies only to free-text attributes.
			cleaned, inv, susp := inspectAndSanitizeText(val, sanitize, scannableTextAttrs[key])
			stats.InvisibleChars += inv
			stats.SuspiciousPhrases += susp
			if sanitize {
				val = cleaned
			}
		}
		// Boolean attributes like disabled/checked/selected/readonly/required can have empty value.
		if len(val) > 0 || key == "disabled" || key == "checked" || key == "selected" || key == "readonly" || key == "required" {
			out.WriteByte(' ')
			out.WriteString(key)
			if len(val) > 0 {
				out.WriteString(`="`)
				out.WriteString(stdhtml.EscapeString(val))
				out.WriteByte('"')
			}
		}
	}
}

func inHiddenSubtree(stack []htmlSkipFrame) bool {
	for _, f := range stack {
		if f.isHidden {
			return true
		}
	}
	return false
}

func pruneHTML(raw string) string {
	out, _ := pruneHTMLWithSafety(raw, SafetyConfig{Mode: SafeModeFlag})
	return out
}

func lastIndex(stack []string, tag string) int {
	for i := len(stack) - 1; i >= 0; i-- {
		if stack[i] == tag {
			return i
		}
	}
	return -1
}

func flushPendingSpace(out *bytes.Buffer, pendingSpace *bool) {
	if *pendingSpace {
		if b := out.Bytes(); len(b) > 0 && !isSpaceByte(b[len(b)-1]) {
			out.WriteByte(' ')
		}
		*pendingSpace = false
	}
}

func pruneHTMLWithSafety(raw string, cfg SafetyConfig) (string, SafetyStats) {
	tok := html.NewTokenizer(strings.NewReader(raw))
	var out bytes.Buffer
	out.Grow(len(raw) / 2)

	var stats SafetyStats
	var skipStack []htmlSkipFrame
	pendingSpace := false
	preDepth := 0
	var openTags []string // visible, written, non-void elements (for implicit-close handling)
	sanitize := cfg.Mode == SafeModeSanitize

	for {
		switch tok.Next() {
		case html.ErrorToken:
			if sanitize && inHiddenSubtree(skipStack) {
				// Unterminated hidden element: fail CLOSED (drop to end of input) instead of re-running
				// in flag mode, which would forward the hidden payload and let a page defeat sanitize
				// just by leaving a hidden tag open.
				stats.Fallbacks++
			}
			res := strings.TrimSpace(out.String())
			return res, stats

		case html.StartTagToken:
			tn, hasAttr := tok.TagName()
			tag := asciiToLower(tn)
			attrs, tagHidden, ariaHidden := readTagAttrs(tok, hasAttr)
			if ariaHidden && cfg.DropAriaHidden {
				tagHidden = true
			}
			skipStack = popImplied(skipStack, tag)

			if containerSkipTags[tag] {
				skipStack = append(skipStack, htmlSkipFrame{tag: tag, isHidden: false})
				continue
			}

			if len(skipStack) > 0 {
				if !htmlVoidTags[tag] {
					skipStack = append(skipStack, htmlSkipFrame{tag: tag, isHidden: false})
				}
				continue
			}

			if cfg.Mode != SafeModeOff && tagHidden {
				stats.HiddenFound++
				if sanitize {
					stats.HiddenDropped++
					if !htmlVoidTags[tag] {
						skipStack = append(skipStack, htmlSkipFrame{tag: tag, isHidden: true})
					}
					continue
				}
			}

			if voidSkipTags[tag] {
				continue
			}

			if isHiddenInput(tag, attrs) && sanitize {
				var scratch bytes.Buffer
				writeFilteredAttrsSlice(&scratch, attrs, cfg, &stats)
				continue
			}

			if blockTags[tag] {
				pendingSpace = false
			} else if preDepth == 0 {
				flushPendingSpace(&out, &pendingSpace)
			}

			if tag == "pre" || tag == "textarea" {
				preDepth++
			}

			out.WriteByte('<')
			out.WriteString(tag)
			writeFilteredAttrsSlice(&out, attrs, cfg, &stats)
			out.WriteByte('>')
			if !htmlVoidTags[tag] {
				openTags = append(openTags, tag)
			}

		case html.SelfClosingTagToken:
			tn, hasAttr := tok.TagName()
			tag := asciiToLower(tn)
			attrs, tagHidden, ariaHidden := readTagAttrs(tok, hasAttr)
			if ariaHidden && cfg.DropAriaHidden {
				tagHidden = true
			}

			if containerSkipTags[tag] || voidSkipTags[tag] || len(skipStack) > 0 {
				continue
			}
			if cfg.Mode != SafeModeOff && tagHidden {
				stats.HiddenFound++
				if sanitize {
					stats.HiddenDropped++
					continue
				}
			}

			if isHiddenInput(tag, attrs) && sanitize {
				var scratch bytes.Buffer
				writeFilteredAttrsSlice(&scratch, attrs, cfg, &stats)
				continue
			}

			if blockTags[tag] {
				pendingSpace = false
			} else if preDepth == 0 {
				flushPendingSpace(&out, &pendingSpace)
			}

			out.WriteByte('<')
			out.WriteString(tag)
			writeFilteredAttrsSlice(&out, attrs, cfg, &stats)
			out.WriteString("/>")

		case html.EndTagToken:
			tn, _ := tok.TagName()
			tag := asciiToLower(tn)
			if len(skipStack) > 0 {
				// Unwind stack to matching open tag so unclosed tags inside hidden subtrees don't leak.
				matched := false
				for idx := len(skipStack) - 1; idx >= 0; idx-- {
					if skipStack[idx].tag == tag {
						skipStack = skipStack[:idx]
						matched = true
						break
					}
				}
				if matched {
					continue
				}
				// No matching frame: if the tag closes a VISIBLE ancestor, a browser would also end the
				// hidden subtree here (implicit close). Do the same, then handle the end tag normally.
				if lastIndex(openTags, tag) < 0 {
					continue
				}
				skipStack = skipStack[:0]
			}
			if i := lastIndex(openTags, tag); i >= 0 {
				openTags = openTags[:i]
			}
			if containerSkipTags[tag] || voidSkipTags[tag] {
				continue
			}
			if blockTags[tag] {
				pendingSpace = false
			}
			if (tag == "pre" || tag == "textarea") && preDepth > 0 {
				preDepth--
			}
			out.WriteString("</" + tag + ">")

		case html.CommentToken:
			if cfg.Mode != SafeModeOff {
				txt := strings.Join(strings.Fields(string(tok.Text())), " ")
				if txt != "" {
					_, s := scanText(txt, SafetyConfig{Mode: SafeModeFlag})
					stats.InvisibleChars += s.InvisibleChars
					stats.SuspiciousPhrases += s.SuspiciousPhrases
				}
			}

		case html.TextToken:
			rawText := string(tok.Text())
			if len(skipStack) > 0 {
				if cfg.Mode != SafeModeOff && inHiddenSubtree(skipStack) {
					_, s := scanText(strings.Join(strings.Fields(rawText), " "), SafetyConfig{Mode: SafeModeFlag})
					stats.InvisibleChars += s.InvisibleChars
					stats.SuspiciousPhrases += s.SuspiciousPhrases
				}
				continue
			}
			if preDepth > 0 {
				txt, s := scanText(rawText, cfg)
				stats.Merge(s)
				out.WriteString(escapeText(txt))
				continue
			}
			txt := strings.Join(strings.Fields(rawText), " ")
			if txt == "" {
				if rawText != "" {
					pendingSpace = true
				}
				continue
			}
			if isSpaceByte(rawText[0]) {
				pendingSpace = true
			}
			txt, s := scanText(txt, cfg)
			stats.Merge(s)
			flushPendingSpace(&out, &pendingSpace)
			out.WriteString(escapeText(txt))
			pendingSpace = isSpaceByte(rawText[len(rawText)-1])
		}
	}
}
