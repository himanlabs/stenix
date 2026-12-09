package optimizer

import (
	"regexp"
	"strconv"
	"strings"

	"stenix/internal/config"
	"stenix/internal/model"
)

const maxSafeAttrLen = 300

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

var (
	phraseRe         = buildPhraseRe(suspiciousInjectionPhrases)
	untrustedCloseRe = regexp.MustCompile(`(?i)</\s*untrusted_web_content\s*>`)
)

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

// IsHiddenStyle detects inline CSS declarations commonly used to hide elements visually.
func IsHiddenStyle(style string) bool {
	if strings.TrimSpace(style) == "" {
		return false
	}
	var posFixedOrAbs, offscreenCoord, zeroW, zeroH, zeroMaxH, overflowHidden bool
	for _, decl := range strings.Split(style, ";") {
		colon := strings.IndexByte(decl, ':')
		if colon < 0 {
			continue
		}
		prop := strings.ToLower(strings.TrimSpace(decl[:colon]))
		val := strings.ToLower(strings.TrimSpace(decl[colon+1:]))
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
	return (posFixedOrAbs && offscreenCoord) || ((zeroW || zeroH || zeroMaxH) && overflowHidden)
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
	f, err := strconv.ParseFloat(strings.TrimSpace(strings.TrimSuffix(val, "px")), 64)
	return err == nil && f <= -999
}

func isInvisibleRune(r rune) bool {
	switch {
	case r >= 0x200B && r <= 0x200F:
		return true
	case r >= 0x202A && r <= 0x202E:
		return true
	case r >= 0x2060 && r <= 0x2064:
		return true
	case r >= 0x2066 && r <= 0x2069:
		return true
	case r == 0xFEFF || r == 0x180E:
		return true
	case r >= 0xE0000 && r <= 0xE007F:
		return true
	}
	return false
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

// InspectAndSanitizeText scans text for invisible Unicode characters and suspicious phrases.
// Phrase matching always runs on an invisible-stripped copy so zero-width chars cannot evade flag mode.
func InspectAndSanitizeText(s string, sanitize bool, isFreeTextAttr bool) (string, int, int) {
	if s == "" {
		return s, 0, 0
	}
	stripped, invisibleCount := stripInvisible(s)

	out := s
	if sanitize {
		out = stripped
	}

	phraseHits := len(phraseRe.FindAllStringIndex(stripped, -1))
	if isFreeTextAttr && len(out) > maxSafeAttrLen && phraseHits == 0 {
		phraseHits++
	}

	if sanitize && phraseHits > 0 {
		out = neutralizeSuspiciousText(out, isFreeTextAttr)
	}
	return out, invisibleCount, phraseHits
}

func neutralizeSuspiciousText(s string, isFreeTextAttr bool) string {
	if isFreeTextAttr && len(s) > maxSafeAttrLen {
		return "[stenix:filtered-attribute]"
	}
	out := phraseRe.ReplaceAllString(s, "[stenix:filtered]")
	if isFreeTextAttr && out == s {
		return "[stenix:filtered-attribute]"
	}
	return out
}

func scanText(s string, cfg config.SafetyConfig) (string, model.SafetyStats) {
	var st model.SafetyStats
	if cfg.Mode == config.SafeModeOff || s == "" {
		return s, st
	}
	cleaned, inv, susp := InspectAndSanitizeText(s, cfg.Mode == config.SafeModeSanitize, false)
	st.InvisibleChars += inv
	st.SuspiciousPhrases += susp
	if cfg.Mode == config.SafeModeSanitize {
		return cleaned, st
	}
	return s, st
}

// WrapUntrustedContent wraps untrusted text deterministically while escaping inner closing tags.
func WrapUntrustedContent(s string) string {
	if s == "" {
		return s
	}
	s = untrustedCloseRe.ReplaceAllString(s, "&lt;/untrusted_web_content&gt;")
	return "<untrusted_web_content>\n" + s + "\n</untrusted_web_content>"
}
