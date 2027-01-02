package traces

import (
	"encoding/json"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/luannt2002/eais/pkg/guardrails"
)

var defaultTraceDLP, _ = guardrails.NewDLPGuard(guardrails.DLPProfileVNStandard, nil)

const (
	TraceMaxBytes  = 65504
	maxRedactDepth = 8
	maxRedactSlice = 50
	maxRedactKeys  = 100
	maxRedactStr   = 1000
	maxJSONStrScan = 200000
)

var (
	sensitiveTraceKeyRe = regexp.MustCompile(`(?i)(?:^|_)(?:password|passwd|pwd|secret|token|api_?key|auth|authorization|cookie|session|credential|private_?key|signing|smtp|otp|cvv|cccd|passport|pin)(?:$|_)`)
	promptBlockRe       = regexp.MustCompile(`(?is)<(?:internal_guard|defense_reminder|luat_bat_bien|huong_dan_nghiep_vu)[^>]*>.*?</(?:internal_guard|defense_reminder|luat_bat_bien|huong_dan_nghiep_vu)>`)
	opaqueTokenRe       = regexp.MustCompile(`\b[A-Za-z0-9_\-+/=]{40,}\b`)
)

func IsSensitiveTraceKey(key string) bool {
	return sensitiveTraceKeyRe.MatchString(strings.TrimSpace(key))
}

func PrecutWhitespace(s string, maxBytes int) string {
	if maxBytes <= 0 || len(s) <= maxBytes {
		return s
	}
	cut := maxBytes
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	windowStart := cut - 128
	if windowStart < 0 {
		windowStart = 0
	}
	for i := cut; i > windowStart; {
		r, w := utf8.DecodeLastRuneInString(s[:i])
		if w == 0 {
			break
		}
		if unicode.IsSpace(r) {
			return strings.TrimRightFunc(s[:i], unicode.IsSpace)
		}
		i -= w
	}
	return s[:cut]
}

func RedactValueSecrets(s string, secrets map[string]string) string {
	if s == "" || len(secrets) == 0 {
		return s
	}
	type pair struct {
		name string
		val  string
	}
	pairs := make([]pair, 0, len(secrets))
	for k, v := range secrets {
		if len(v) >= 6 {
			pairs = append(pairs, pair{name: k, val: v})
		}
	}
	slices.SortFunc(pairs, func(a, b pair) int {
		if len(b.val) != len(a.val) {
			return len(b.val) - len(a.val)
		}
		return strings.Compare(a.name, b.name)
	})
	out := s
	for _, p := range pairs {
		out = strings.ReplaceAll(out, p.val, "{{secrets."+p.name+"}}")
	}
	return out
}

func RedactTraceText(s string, secrets map[string]string) string {
	return redactTraceText(s, secrets, 0)
}

func redactTraceText(s string, secrets map[string]string, depth int) string {
	if s == "" {
		return ""
	}
	trimmed := strings.TrimSpace(s)
	if depth < maxRedactDepth && len(trimmed) >= 2 && len(trimmed) <= maxJSONStrScan &&
		((trimmed[0] == '{' && trimmed[len(trimmed)-1] == '}') || (trimmed[0] == '[' && trimmed[len(trimmed)-1] == ']')) {
		var parsed any
		if json.Unmarshal([]byte(trimmed), &parsed) == nil {
			redacted := redactNode(parsed, secrets, depth+1)
			if b, err := json.Marshal(redacted); err == nil {
				return PrecutWhitespace(string(b), maxRedactStr)
			}
		}
	}
	out := promptBlockRe.ReplaceAllString(s, "[REDACTED_PROMPT]")
	out = PrecutWhitespace(out, maxRedactStr*4)
	out = RedactValueSecrets(out, secrets)
	out = Sanitize(out)
	if defaultTraceDLP != nil {
		out, _ = defaultTraceDLP.Scrub(out)
	}
	out = opaqueTokenRe.ReplaceAllString(out, "[REDACTED_TOKEN]")
	return PrecutWhitespace(out, maxRedactStr)
}

func RedactDeep(v any, secrets map[string]string) any {
	return redactNode(v, secrets, 0)
}

func redactNode(v any, secrets map[string]string, depth int) any {
	if v == nil {
		return nil
	}
	if depth >= maxRedactDepth {
		return "[TRUNCATED_DEPTH]"
	}
	switch x := v.(type) {
	case string:
		return redactTraceText(x, secrets, depth)
	case map[string]any:
		out := make(map[string]any, min(len(x), maxRedactKeys))
		count := 0
		for k, val := range x {
			if count >= maxRedactKeys {
				out["_truncated_keys"] = len(x) - count
				break
			}
			count++
			if IsSensitiveTraceKey(k) {
				out[k] = "[REDACTED]"
				continue
			}
			out[k] = redactNode(val, secrets, depth+1)
		}
		return out
	case []any:
		limit := min(len(x), maxRedactSlice)
		out := make([]any, 0, limit+1)
		for i := 0; i < limit; i++ {
			out = append(out, redactNode(x[i], secrets, depth+1))
		}
		if len(x) > limit {
			out = append(out, "[TRUNCATED_ITEMS]")
		}
		return out
	case map[string]string:
		out := make(map[string]string, min(len(x), maxRedactKeys))
		count := 0
		for k, val := range x {
			if count >= maxRedactKeys {
				out["_truncated_keys"] = "[TRUNCATED]"
				break
			}
			count++
			if IsSensitiveTraceKey(k) {
				out[k] = "[REDACTED]"
				continue
			}
			out[k] = redactTraceText(val, secrets, depth+1)
		}
		return out
	case []string:
		limit := min(len(x), maxRedactSlice)
		out := make([]string, 0, limit+1)
		for i := 0; i < limit; i++ {
			out = append(out, redactTraceText(x[i], secrets, depth+1))
		}
		if len(x) > limit {
			out = append(out, "[TRUNCATED_ITEMS]")
		}
		return out
	default:
		return redactReflect(v, secrets, depth)
	}
}

func redactReflect(v any, secrets map[string]string, depth int) any {
	rv := reflect.ValueOf(v)
	for rv.Kind() == reflect.Pointer {
		if rv.IsNil() {
			return nil
		}
		rv = rv.Elem()
	}
	switch rv.Kind() {
	case reflect.Map:
		out := make(map[string]any, min(rv.Len(), maxRedactKeys))
		count := 0
		iter := rv.MapRange()
		for iter.Next() {
			if count >= maxRedactKeys {
				out["_truncated_keys"] = rv.Len() - count
				break
			}
			count++
			k := iter.Key().String()
			if IsSensitiveTraceKey(k) {
				out[k] = "[REDACTED]"
				continue
			}
			out[k] = redactNode(iter.Value().Interface(), secrets, depth+1)
		}
		return out
	case reflect.Slice, reflect.Array:
		limit := min(rv.Len(), maxRedactSlice)
		out := make([]any, 0, limit+1)
		for i := 0; i < limit; i++ {
			out = append(out, redactNode(rv.Index(i).Interface(), secrets, depth+1))
		}
		if rv.Len() > limit {
			out = append(out, "[TRUNCATED_ITEMS]")
		}
		return out
	case reflect.Struct:
		rt := rv.Type()
		out := make(map[string]any, rt.NumField())
		for i := 0; i < rt.NumField(); i++ {
			f := rt.Field(i)
			if !f.IsExported() {
				continue
			}
			if IsSensitiveTraceKey(f.Name) {
				out[f.Name] = "[REDACTED]"
				continue
			}
			out[f.Name] = redactNode(rv.Field(i).Interface(), secrets, depth+1)
		}
		return out
	default:
		return v
	}
}

func EnforceTraceBudget(payload map[string]any, maxBytes int) []byte {
	if maxBytes <= 0 {
		maxBytes = TraceMaxBytes
	}
	b, err := json.Marshal(payload)
	if err == nil && len(b) <= maxBytes {
		return b
	}
	dropOrder := []string{"output_preview", "excerpt", "input", "raw", "events", "sources", "tools_available"}
	cloned := make(map[string]any, len(payload))
	for k, v := range payload {
		cloned[k] = v
	}
	for _, field := range dropOrder {
		delete(cloned, field)
		cloned["_degraded"] = true
		if b, err := json.Marshal(cloned); err == nil && len(b) <= maxBytes {
			return b
		}
	}
	minimal := map[string]any{"_degraded": true, "_truncated": true}
	if id, ok := payload["trace_id"]; ok {
		minimal["trace_id"] = id
	}
	b, _ = json.Marshal(minimal)
	return b
}
