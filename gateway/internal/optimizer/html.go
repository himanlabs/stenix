package optimizer

import (
	"bytes"
	stdhtml "html"
	"regexp"
	"strings"

	"golang.org/x/net/html"

	"stenix/internal/config"
	"stenix/internal/model"
)

var (
	htmlTagRe = regexp.MustCompile(`(?i)<(html|body|div|span|p|a|table|main|section|article|form|ul|ol|li|nav|header|footer|button|input|select|textarea|label|img|h[1-6])\b`)

	htmlVoidTags = map[string]bool{
		"area": true, "base": true, "br": true, "col": true, "embed": true,
		"hr": true, "img": true, "input": true, "link": true, "meta": true,
		"param": true, "source": true, "track": true, "wbr": true,
	}

	containerSkipTags = map[string]bool{
		"script": true, "style": true, "svg": true, "noscript": true,
		"head": true, "iframe": true, "template": true,
	}

	voidSkipTags = map[string]bool{
		"meta": true, "link": true, "base": true, "area": true,
		"embed": true, "param": true, "source": true, "track": true,
		"col": true, "wbr": true,
	}

	allowedAttrs = map[string]bool{
		"id": true, "name": true, "href": true, "role": true, "type": true,
		"value": true, "placeholder": true, "aria-label": true, "title": true,
		"alt": true, "disabled": true, "checked": true, "for": true,
		"action": true, "method": true, "selected": true, "readonly": true,
		"required": true,
	}

	scannableTextAttrs = map[string]bool{
		"alt": true, "title": true, "aria-label": true, "placeholder": true, "value": true,
	}

	booleanAttrs = map[string]bool{
		"disabled": true, "checked": true, "selected": true, "readonly": true, "required": true,
	}

	impliedClose = map[string][]string{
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

	blockTags = map[string]bool{
		"div": true, "p": true, "li": true, "ul": true, "ol": true, "tr": true, "table": true,
		"section": true, "article": true, "main": true, "nav": true, "header": true,
		"footer": true, "form": true, "h1": true, "h2": true, "h3": true, "h4": true,
		"h5": true, "h6": true, "br": true,
	}
)

type htmlSkipFrame struct {
	tag      string
	isHidden bool
}

// LooksLikeHTML distinguishes real HTML pages/fragments from JSX/code snippets or prose.
func LooksLikeHTML(s string) bool {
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

func looksLikeCode(s string) bool {
	for _, m := range []string{"className=", "=> {", "export default", "import {", "```", "#include", "func ("} {
		if strings.Contains(s, m) {
			return true
		}
	}
	return false
}

// PruneHTMLWithSafety strips boilerplate DOM tags and attributes, enforces fail-closed hidden
// subtree dropping in sanitize mode, scans all kept attributes/text/comments, and preserves
// inline spacing and <pre>/<textarea> indentation.
func PruneHTMLWithSafety(raw string, cfg config.SafetyConfig) (string, model.SafetyStats) {
	tok := html.NewTokenizer(strings.NewReader(raw))
	var out bytes.Buffer
	out.Grow(len(raw) / 2)

	var stats model.SafetyStats
	var skipStack []htmlSkipFrame
	var openTags []string
	pendingSpace := false
	preDepth := 0
	sanitize := cfg.Mode == config.SafeModeSanitize

	for {
		switch tok.Next() {
		case html.ErrorToken:
			if sanitize && inHiddenSubtree(skipStack) {
				stats.Fallbacks++
			}
			return strings.TrimSpace(out.String()), stats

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
			if cfg.Mode != config.SafeModeOff && tagHidden {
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
			if cfg.Mode != config.SafeModeOff && tagHidden {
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
				var matched bool
				skipStack, matched = unwindSkipStack(skipStack, tag)
				if matched || lastIndex(openTags, tag) < 0 {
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
			if cfg.Mode != config.SafeModeOff {
				if txt := strings.Join(strings.Fields(string(tok.Text())), " "); txt != "" {
					_, s := scanText(txt, config.SafetyConfig{Mode: config.SafeModeFlag})
					stats.InvisibleChars += s.InvisibleChars
					stats.SuspiciousPhrases += s.SuspiciousPhrases
				}
			}

		case html.TextToken:
			rawText := string(tok.Text())
			if len(skipStack) > 0 {
				if cfg.Mode != config.SafeModeOff && inHiddenSubtree(skipStack) {
					_, s := scanText(strings.Join(strings.Fields(rawText), " "), config.SafetyConfig{Mode: config.SafeModeFlag})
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

func unwindSkipStack(stack []htmlSkipFrame, tag string) ([]htmlSkipFrame, bool) {
	for idx := len(stack) - 1; idx >= 0; idx-- {
		if stack[idx].tag == tag {
			return stack[:idx], true
		}
	}
	return stack, false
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
			if IsHiddenStyle(val) {
				hidden = true
			}
		}
		hasAttr = more
	}
	return attrs, hidden, ariaHidden
}

func writeFilteredAttrsSlice(out *bytes.Buffer, attrs []html.Attribute, cfg config.SafetyConfig, stats *model.SafetyStats) {
	sanitize := cfg.Mode == config.SafeModeSanitize
	for _, attr := range attrs {
		key := attr.Key
		if !allowedAttrs[key] && !cfg.KeepAttrs[key] {
			continue
		}
		val := attr.Val
		if cfg.Mode != config.SafeModeOff && val != "" {
			cleaned, inv, susp := InspectAndSanitizeText(val, sanitize, scannableTextAttrs[key])
			stats.InvisibleChars += inv
			stats.SuspiciousPhrases += susp
			if sanitize {
				val = cleaned
			}
		}
		if len(val) > 0 || booleanAttrs[key] {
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

func inHiddenSubtree(stack []htmlSkipFrame) bool {
	for _, f := range stack {
		if f.isHidden {
			return true
		}
	}
	return false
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

func lastIndex(stack []string, tag string) int {
	for i := len(stack) - 1; i >= 0; i-- {
		if stack[i] == tag {
			return i
		}
	}
	return -1
}

func isSpaceByte(b byte) bool {
	return b == ' ' || b == '\n' || b == '\t' || b == '\r'
}

func escapeText(s string) string {
	s = strings.ReplaceAll(s, "&", "&amp;")
	s = strings.ReplaceAll(s, "<", "&lt;")
	return strings.ReplaceAll(s, ">", "&gt;")
}

func flushPendingSpace(out *bytes.Buffer, pendingSpace *bool) {
	if *pendingSpace {
		if b := out.Bytes(); len(b) > 0 && !isSpaceByte(b[len(b)-1]) {
			out.WriteByte(' ')
		}
		*pendingSpace = false
	}
}
