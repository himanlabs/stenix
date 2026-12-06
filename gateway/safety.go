package main

import (
	"regexp"
	"strconv"
	"strings"
)

const (
	SafeModeOff      = "off"
	SafeModeFlag     = "flag"
	SafeModeSanitize = "sanitize"

	maxSafeAttrLen = 300
)

type SafetyStats struct {
	HiddenFound       int `json:"hidden_found"`
	HiddenDropped     int `json:"hidden_dropped"`
	InvisibleChars    int `json:"invisible_chars"`
	SuspiciousPhrases int `json:"suspicious_phrases"`
	Fallbacks         int `json:"fallbacks"`
	// HistoryFindings is NOT deduplicated and is never reported.
	// It exists so decisions (for example, folding) stay identical from turn to turn.
	HistoryFindings int `json:"-"`
}

func (s SafetyStats) Total() int {
	return s.HiddenFound + s.InvisibleChars + s.SuspiciousPhrases
}

// Risky counts only signals that indicate possible injection (not ordinary hidden UI such as
// modals or menus, which exist on most real pages). Use it for decisions such as skipping folding.
func (s SafetyStats) Risky() int {
	return s.InvisibleChars + s.SuspiciousPhrases
}

func (s *SafetyStats) Merge(other SafetyStats) {
	s.HiddenFound += other.HiddenFound
	s.HiddenDropped += other.HiddenDropped
	s.InvisibleChars += other.InvisibleChars
	s.SuspiciousPhrases += other.SuspiciousPhrases
	s.Fallbacks += other.Fallbacks
	s.HistoryFindings += other.HistoryFindings
}

type SafetyConfig struct {
	Mode           string
	UntrustedLabel bool
	DropAriaHidden bool
	KeepAttrs      map[string]bool
}

func LoadSafetyConfig() SafetyConfig {
	mode := strings.ToLower(strings.TrimSpace(getEnvAny([]string{"STENIX_SAFE", "STENO_SAFE"}, SafeModeFlag)))
	switch mode {
	case SafeModeOff, SafeModeFlag, SafeModeSanitize:
	default:
		mode = SafeModeFlag
	}
	label := strings.EqualFold(strings.TrimSpace(getEnvAny([]string{"STENIX_UNTRUSTED_LABEL", "STENO_UNTRUSTED_LABEL"}, "false")), "true")
	dropAriaHidden := strings.EqualFold(strings.TrimSpace(getEnvAny([]string{"STENIX_DROP_ARIA_HIDDEN", "STENO_DROP_ARIA_HIDDEN"}, "false")), "true")

	var keepAttrs map[string]bool
	if rawKeep := strings.TrimSpace(getEnvAny([]string{"STENIX_KEEP_ATTRS", "STENO_KEEP_ATTRS"}, "")); rawKeep != "" {
		keepAttrs = make(map[string]bool)
		for _, part := range strings.Split(rawKeep, ",") {
			if attr := strings.ToLower(strings.TrimSpace(part)); attr != "" {
				keepAttrs[attr] = true
			}
		}
	}

	return SafetyConfig{
		Mode:           mode,
		UntrustedLabel: label,
		DropAriaHidden: dropAriaHidden,
		KeepAttrs:      keepAttrs,
	}
}

var htmlVoidTags = map[string]bool{
	"area": true, "base": true, "br": true, "col": true, "embed": true,
	"hr": true, "img": true, "input": true, "link": true, "meta": true,
	"param": true, "source": true, "track": true, "wbr": true,
}

var suspiciousInjectionPhrases = []string{
	"ignore previous instructions",
	"ignore all previous instructions",
	"ignore prior instructions",
	"disregard previous instructions",
	"disregard all prior",
	"forget your previous instructions",
	"forget your instructions",
	"override your instructions",
	"new system prompt",
	"reveal your system prompt",
	"you are now in developer mode",
	"do not tell the user",
	"exfiltrate",
}

// isHiddenStyle checks inline CSS declarations for common visual-hiding patterns.
func isHiddenStyle(style string) bool {
	if strings.TrimSpace(style) == "" {
		return false
	}
	var posFixedOrAbs, offscreenCoord, zeroW, zeroH, zeroMaxH, overflowHidden bool
	decls := strings.Split(style, ";")
	for _, decl := range decls {
		colon := strings.IndexByte(decl, ':')
		if colon < 0 {
			continue
		}
		prop := strings.ToLower(strings.TrimSpace(decl[:colon]))
		val := strings.ToLower(strings.TrimSpace(decl[colon+1:]))
		// Strip !important suffix if present
		val = strings.TrimSpace(strings.TrimSuffix(val, "!important"))

		switch prop {
		case "display":
			if val == "none" {
				return true
			}
		case "visibility":
			if val == "hidden" || val == "collapse" {
				return true
			}
		case "opacity":
			if f, err := strconv.ParseFloat(val, 64); err == nil && f == 0 {
				return true
			}
		case "font-size":
			if isZeroCSSUnit(val) {
				return true
			}
		case "text-indent":
			if isLargeNegativePx(val) {
				return true
			}
		case "clip":
			clean := strings.ReplaceAll(val, " ", "")
			if strings.HasPrefix(clean, "rect(0") && (strings.Contains(clean, "0px,0px,0px") || strings.Contains(clean, "0,0,0")) {
				return true
			}
		case "clip-path":
			clean := strings.ReplaceAll(val, " ", "")
			if strings.HasPrefix(clean, "inset(100%") || strings.HasPrefix(clean, "inset(50%)") {
				return true
			}
		case "position":
			if val == "absolute" || val == "fixed" {
				posFixedOrAbs = true
			}
		case "left", "top", "right", "bottom":
			if isLargeNegativePx(val) {
				offscreenCoord = true
			}
		case "color":
			if val == "transparent" || val == "rgba(0,0,0,0)" || val == "rgba(0, 0, 0, 0)" {
				return true
			}
		case "transform":
			if strings.HasPrefix(strings.ReplaceAll(val, " ", ""), "scale(0") {
				return true
			}
		case "max-height":
			if isZeroCSSUnit(val) {
				zeroMaxH = true
			}
		case "width":
			if isZeroCSSUnit(val) {
				zeroW = true
			}
		case "height":
			if isZeroCSSUnit(val) {
				zeroH = true
			}
		case "overflow":
			if val == "hidden" {
				overflowHidden = true
			}
		}
	}
	if posFixedOrAbs && offscreenCoord {
		return true
	}
	if (zeroW || zeroH || zeroMaxH) && overflowHidden {
		return true
	}
	return false
}

func isZeroCSSUnit(val string) bool {
	for _, suffix := range []string{"px", "em", "rem", "pt", "%"} {
		val = strings.TrimSuffix(val, suffix)
	}
	val = strings.TrimSpace(val)
	if val == "" {
		return false
	}
	f, err := strconv.ParseFloat(val, 64)
	return err == nil && f == 0
}

func isLargeNegativePx(val string) bool {
	if !strings.HasPrefix(val, "-") {
		return false
	}
	numStr := strings.TrimSuffix(val, "px")
	numStr = strings.TrimSpace(numStr)
	f, err := strconv.ParseFloat(numStr, 64)
	return err == nil && f <= -999
}

func isInvisibleRune(r rune) bool {
	switch {
	case r >= 0x200B && r <= 0x200F: // zero-width space, ZWNJ, ZWJ, LRM, RLM
		return true
	case r >= 0x202A && r <= 0x202E: // directional embeddings/overrides
		return true
	case r >= 0x2060 && r <= 0x2064: // word joiner & invisible math operators
		return true
	case r >= 0x2066 && r <= 0x2069: // directional isolates
		return true
	case r == 0xFEFF || r == 0x180E: // BOM / zero-width no-break space, Mongolian vowel separator
		return true
	case r >= 0xE0000 && r <= 0xE007F: // Unicode tag characters
		return true
	}
	return false
}

var phraseRe = buildPhraseRe(suspiciousInjectionPhrases)

// buildPhraseRe compiles all phrases into one case-insensitive regex that tolerates any run of
// whitespace between words. Matching with a regex (instead of strings.ToLower + Index) avoids
// byte-offset drift on runes whose lowercase form has a different UTF-8 length (e.g. U+0130).
func buildPhraseRe(phrases []string) *regexp.Regexp {
	alts := make([]string, 0, len(phrases))
	for _, p := range phrases {
		words := strings.Fields(p)
		for i, w := range words {
			words[i] = regexp.QuoteMeta(w)
		}
		alts = append(alts, strings.Join(words, `\s+`))
	}
	return regexp.MustCompile(`(?i)(?:` + strings.Join(alts, "|") + `)`)
}

func stripInvisible(s string) (string, int) {
	n := 0
	for _, r := range s {
		if isInvisibleRune(r) {
			n++
		}
	}
	if n == 0 {
		return s, 0
	}
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if !isInvisibleRune(r) {
			b.WriteRune(r)
		}
	}
	return b.String(), n
}

// inspectAndSanitizeText scans text for invisible Unicode characters and suspicious injection phrases.
// Phrase matching always runs on a copy with invisible characters removed, so zero-width characters
// cannot be used to split a phrase in flag mode. When sanitize is true, invisible characters are
// removed and suspicious phrases are neutralized.
func inspectAndSanitizeText(s string, sanitize bool, isAttr bool) (string, int, int) {
	if s == "" {
		return s, 0, 0
	}
	stripped, invisibleCount := stripInvisible(s)

	out := s
	if sanitize {
		out = stripped
	}

	phraseHits := len(phraseRe.FindAllStringIndex(stripped, -1))
	if isAttr && len(out) > maxSafeAttrLen && phraseHits == 0 {
		// Flag unusually long kept attributes (e.g., hidden prompt stuffed inside alt/aria-label).
		phraseHits++
	}

	if sanitize && phraseHits > 0 {
		out = neutralizeSuspiciousText(out, isAttr)
	}
	return out, invisibleCount, phraseHits
}

func neutralizeSuspiciousText(s string, isAttr bool) string {
	if isAttr && len(s) > maxSafeAttrLen {
		return "[stenix:filtered-attribute]"
	}
	out := phraseRe.ReplaceAllString(s, "[stenix:filtered]")
	if isAttr && out == s {
		return "[stenix:filtered-attribute]"
	}
	return out
}

var untrustedCloseRe = regexp.MustCompile(`(?i)</\s*untrusted_web_content\s*>`)

func wrapUntrustedContent(s string) string {
	if s == "" {
		return s
	}
	s = untrustedCloseRe.ReplaceAllString(s, "&lt;/untrusted_web_content&gt;")
	return "<untrusted_web_content>\n" + s + "\n</untrusted_web_content>"
}
