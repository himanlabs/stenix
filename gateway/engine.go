package main

import (
	"bytes"
	"context"
	"encoding/json"
	stdhtml "html"
	"os"
	"strconv"
	"strings"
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

type OptimizationEngine struct {
	folder      *StateFolder
	foldTimeout time.Duration
	cacheMode   string
	keepRecent  int
	safety      SafetyConfig
}

func NewOptimizationEngine(folder *StateFolder) *OptimizationEngine {
	ms := 1500
	if v := os.Getenv("FOLD_TIMEOUT_MS"); v != "" {
		if parsed, err := strconv.Atoi(v); err == nil && parsed > 0 {
			ms = parsed
		}
	}

	cacheMode := strings.ToLower(strings.TrimSpace(getEnv("STENO_CACHE_MODE", "prefix_lock")))
	if cacheMode != "windowed" {
		cacheMode = "prefix_lock"
	}

	keepRecent := 3
	if v := os.Getenv("STENO_KEEP_RECENT"); v != "" {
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
	}
}

func (e *OptimizationEngine) Optimize(ctx context.Context, raw []byte) ([]byte, OptimizationStats, error) {
	stats := OptimizationStats{OriginalBytes: len(raw), PrunedBytes: len(raw)}

	var payload map[string]any
	if err := json.Unmarshal(raw, &payload); err != nil {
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
			stats.Safety.Merge(pruneMessageToolOutputs(msg, e.safety))
		}

		// Stage 3: Cache-friendly, turn-boundary-safe local semantic folding.
		if e.folder != nil {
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
				if outStr, ok := item["output"].(string); ok {
					pruned, s := pruneContentStringWithSafety(outStr, e.safety)
					item["output"] = pruned
					stats.Safety.Merge(s)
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
							fnResp["response"] = pruneAny(typed)
						case string:
							pruned, s := pruneContentStringWithSafety(typed, e.safety)
							fnResp["response"] = pruned
							stats.Safety.Merge(s)
						}
					}
				}
			}
		}
	}

	out, err := json.Marshal(payload)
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

func pruneMessageToolOutputs(msg map[string]any, cfg SafetyConfig) SafetyStats {
	var stats SafetyStats
	role, _ := msg["role"].(string)
	switch role {
	case "tool":
		if content, ok := msg["content"].(string); ok {
			pruned, s := pruneContentStringWithSafety(content, cfg)
			msg["content"] = pruned
			stats.Merge(s)
		} else if blocks, ok := msg["content"].([]any); ok {
			stats.Merge(pruneTextBlocks(blocks, cfg))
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
					pruned, s := pruneContentStringWithSafety(c, cfg)
					block["content"] = pruned
					stats.Merge(s)
				case []any:
					stats.Merge(pruneTextBlocks(c, cfg))
				}
			}
		}
	}
	return stats
}

func pruneTextBlocks(blocks []any, cfg SafetyConfig) SafetyStats {
	var stats SafetyStats
	for _, b := range blocks {
		block, ok := b.(map[string]any)
		if !ok {
			continue
		}
		if block["type"] == "text" {
			if txt, ok := block["text"].(string); ok {
				pruned, s := pruneContentStringWithSafety(txt, cfg)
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
	var stats SafetyStats
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return s, stats
	}

	if (strings.HasPrefix(trimmed, "{") && strings.HasSuffix(trimmed, "}")) ||
		(strings.HasPrefix(trimmed, "[") && strings.HasSuffix(trimmed, "]")) {
		var parsed any
		if err := json.Unmarshal([]byte(trimmed), &parsed); err == nil {
			if b, err := json.Marshal(pruneAny(parsed)); err == nil {
				out := string(b)
				if cfg.Mode != SafeModeOff {
					cleaned, inv, _ := inspectAndSanitizeText(out, cfg.Mode == SafeModeSanitize, false)
					stats.InvisibleChars += inv
					if cfg.Mode == SafeModeSanitize && inv > 0 {
						out = cleaned
					}
				}
				return out, stats
			}
		}
	}

	if looksLikeHTML(trimmed) {
		return pruneHTMLWithSafety(trimmed, cfg)
	}

	out := prunePlainText(trimmed)
	if cfg.Mode != SafeModeOff {
		cleaned, inv, _ := inspectAndSanitizeText(out, cfg.Mode == SafeModeSanitize, false)
		stats.InvisibleChars += inv
		if cfg.Mode == SafeModeSanitize && inv > 0 {
			out = cleaned
		}
	}
	return out, stats
}

func looksLikeHTML(s string) bool {
	if !strings.Contains(s, "<") || !strings.Contains(s, ">") {
		return false
	}
	lower := strings.ToLower(s)
	markers := []string{
		"<!doctype html", "<html", "<body", "<div", "<table",
		"<main", "<section", "<article", "<form", "<ul", "<ol", "<nav", "<header", "<footer",
	}
	for _, m := range markers {
		if strings.Contains(lower, m) {
			return true
		}
	}
	return false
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
	"alt": true, "title": true, "aria-label": true, "placeholder": true,
}

type htmlSkipFrame struct {
	tag      string
	isHidden bool
}

func readTagAttrs(tok *html.Tokenizer, hasAttr bool) ([]html.Attribute, bool) {
	if !hasAttr {
		return nil, false
	}
	var attrs []html.Attribute
	isHidden := false
	for hasAttr {
		k, v, more := tok.TagAttr()
		key := strings.ToLower(string(k))
		val := string(v)
		attrs = append(attrs, html.Attribute{Key: key, Val: val})
		switch key {
		case "hidden":
			if !strings.EqualFold(strings.TrimSpace(val), "false") {
				isHidden = true
			}
		case "aria-hidden":
			if strings.EqualFold(strings.TrimSpace(val), "true") {
				isHidden = true
			}
		case "style":
			if isHiddenStyle(val) {
				isHidden = true
			}
		}
		hasAttr = more
	}
	return attrs, isHidden
}

func writeFilteredAttrsSlice(out *bytes.Buffer, attrs []html.Attribute, cfg SafetyConfig, stats *SafetyStats) {
	sanitize := cfg.Mode == SafeModeSanitize
	for _, attr := range attrs {
		key := attr.Key
		if !allowedAttrs[key] {
			continue
		}
		val := attr.Val
		if cfg.Mode != SafeModeOff && scannableTextAttrs[key] && val != "" {
			cleaned, inv, susp := inspectAndSanitizeText(val, sanitize, true)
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

func pruneHTMLWithSafety(raw string, cfg SafetyConfig) (string, SafetyStats) {
	tok := html.NewTokenizer(strings.NewReader(raw))
	var out bytes.Buffer
	out.Grow(len(raw) / 2)

	var stats SafetyStats
	var skipStack []htmlSkipFrame
	sanitize := cfg.Mode == SafeModeSanitize

	for {
		switch tok.Next() {
		case html.ErrorToken:
			res := strings.TrimSpace(out.String())
			if cfg.UntrustedLabel && cfg.Mode != SafeModeOff && res != "" {
				res = wrapUntrustedContent(res)
			}
			return res, stats

		case html.StartTagToken:
			tn, hasAttr := tok.TagName()
			tag := strings.ToLower(string(tn))
			attrs, tagHidden := readTagAttrs(tok, hasAttr)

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
				stats.HiddenDropped++
				if sanitize {
					if !htmlVoidTags[tag] {
						skipStack = append(skipStack, htmlSkipFrame{tag: tag, isHidden: true})
					}
					continue
				}
			}

			if voidSkipTags[tag] {
				continue
			}

			out.WriteByte('<')
			out.WriteString(tag)
			writeFilteredAttrsSlice(&out, attrs, cfg, &stats)
			out.WriteByte('>')

		case html.SelfClosingTagToken:
			tn, hasAttr := tok.TagName()
			tag := strings.ToLower(string(tn))
			attrs, tagHidden := readTagAttrs(tok, hasAttr)

			if containerSkipTags[tag] || voidSkipTags[tag] || len(skipStack) > 0 {
				continue
			}
			if cfg.Mode != SafeModeOff && tagHidden {
				stats.HiddenDropped++
				if sanitize {
					continue
				}
			}

			out.WriteByte('<')
			out.WriteString(tag)
			writeFilteredAttrsSlice(&out, attrs, cfg, &stats)
			out.WriteString("/>")

		case html.EndTagToken:
			tn, _ := tok.TagName()
			tag := strings.ToLower(string(tn))
			if len(skipStack) > 0 {
				// Unwind stack to matching open tag so unclosed tags inside hidden subtrees don't leak.
				for idx := len(skipStack) - 1; idx >= 0; idx-- {
					if skipStack[idx].tag == tag {
						skipStack = skipStack[:idx]
						break
					}
				}
				continue
			}
			if containerSkipTags[tag] || voidSkipTags[tag] {
				continue
			}
			out.WriteString("</" + tag + ">")

		case html.CommentToken:
			if cfg.Mode != SafeModeOff {
				txt := strings.Join(strings.Fields(string(tok.Text())), " ")
				if txt != "" {
					_, inv, susp := inspectAndSanitizeText(txt, false, false)
					stats.InvisibleChars += inv
					stats.SuspiciousPhrases += susp
				}
			}

		case html.TextToken:
			txt := strings.Join(strings.Fields(string(tok.Text())), " ")
			if txt == "" {
				continue
			}
			if len(skipStack) > 0 {
				if cfg.Mode != SafeModeOff && inHiddenSubtree(skipStack) {
					_, inv, susp := inspectAndSanitizeText(txt, false, false)
					stats.InvisibleChars += inv
					stats.SuspiciousPhrases += susp
				}
				continue
			}
			if cfg.Mode != SafeModeOff {
				cleaned, inv, susp := inspectAndSanitizeText(txt, sanitize, false)
				stats.InvisibleChars += inv
				stats.SuspiciousPhrases += susp
				if sanitize {
					txt = cleaned
				}
			}
			out.WriteString(txt)
		}
	}
}
