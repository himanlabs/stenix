package optimizer

import (
	"bytes"
	"encoding/json"
	"strings"

	"stenix/internal/config"
	"stenix/internal/model"
)

// MarshalNoEscape serializes JSON without Go's default HTML escaping (< > & -> \u003c etc.),
// preventing pruned HTML payloads from expanding on the wire.
func MarshalNoEscape(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimRight(buf.Bytes(), "\n"), nil
}

// UnmarshalUseNumber preserves numeric literals as json.Number so large 64-bit IDs/seeds are not rounded.
func UnmarshalUseNumber(raw []byte, v any) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	return dec.Decode(v)
}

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
				// Preserve explicit null inside default/const/enum/examples schemas; drop null metadata elsewhere.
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

func pruneAnyWithSafety(v any, cfg config.SafetyConfig) (any, model.SafetyStats) {
	var stats model.SafetyStats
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
		t, s := scanText(strings.TrimSpace(val), cfg)
		stats.Merge(s)
		return t, stats
	default:
		return val, stats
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
