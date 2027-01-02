package traces

import (
	"encoding/json"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/luannt2002/eais/core/contracts"
)

const Masked = "[REDACTED]"

const maxErrorRunes = 500

const secretKeyWords = `password|passwd|pwd|secret|token|api[_\-]?key|apikey|access[_\-]?key|private[_\-]?key|credential|mật khẩu|mat khau`

var secretMasks = []struct {
	re         *regexp.Regexp
	repl       string
	value      *valueMask
	needSub    string
	needsDigit bool
	skipUUID   bool
}{

	{re: regexp.MustCompile(`(?s)-----BEGIN [A-Z ]*PRIVATE KEY-----.*?(?:-----END [A-Z ]*PRIVATE KEY-----|$)`), repl: Masked, needSub: "BEGIN"},

	{re: regexp.MustCompile(`(?i)\b([a-z][a-z0-9+.\-]*://[^\s/:@]*):[^\s/@]+@`), repl: "${1}:" + Masked + "@", needSub: "://"},

	{re: regexp.MustCompile(`(?i)(authorization["']?\s*[:=]\s*["']?)(?:(?:bearer|basic|token)\s+)?[^\s"',;]+`), repl: "${1}" + Masked},
	{re: regexp.MustCompile(`(?i)\b(bearer)\s+[A-Za-z0-9._~+/=\-]{8,}`), repl: "${1} " + Masked},

	{value: newValueMask(`(?i)\b[a-z0-9_.\-]*(?:`+secretKeyWords+`)[a-z0-9_.\-]*["']?\s*[:=]\s*`, `[^\s"',;&]+`, false)},

	{value: newValueMask(`(?i)\b(?:set-)?cookies?["']?\s*[:=]\s*`, `[^\r\n]+`, true)},

	{re: regexp.MustCompile(`\b(?:sk-[A-Za-z0-9_\-]{16,}|gh[pousr]_[A-Za-z0-9]{20,}|github_pat_[A-Za-z0-9_]{20,}|xox[abprs]-[A-Za-z0-9\-]{10,}|AKIA[0-9A-Z]{16}|AIza[0-9A-Za-z_\-]{30,}|eyJ[A-Za-z0-9_\-]{8,}\.[A-Za-z0-9_\-]{8,}\.[A-Za-z0-9_\-]{8,})`), repl: Masked},
	{re: regexp.MustCompile(`(?:\+84[\s.\-]?|\b0)[35789](?:[\s.\-]?\d){8}\b`), repl: Masked, needsDigit: true},
	{re: regexp.MustCompile(`\b0\d{11}\b`), repl: Masked, needsDigit: true, skipUUID: true},
	{re: regexp.MustCompile(`(?i)\b(?:stk|số\s*tài\s*khoản|tài\s*khoản|iban|vietcombank|vcb|techcombank|tcb|bidv|vietinbank|agribank|mbbank|mb\s*bank|acb|vpbank|tpbank|sacombank|hdbank|vib|ocb|msb|shb|seabank|eximbank|lpbank)[:\s#-]*[0-9][0-9\s-]{7,18}[0-9]\b`), repl: Masked, needsDigit: true},
	{re: regexp.MustCompile(`\b\d{4}[\s\-]\d{4}[\s\-]\d{4}[\s\-]\d{2,4}\b`), repl: Masked, needsDigit: true},
}

var uuidPrefixRe = regexp.MustCompile(`[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-$`)

const (
	quotedEscaped = `"(?:[^"\\]|\\[\s\S])*"?|'(?:[^'\\]|\\[\s\S])*'?`
	quotedRaw     = `"[^"]*"?|'[^']*'?`
)

type valueMask struct {
	escaped, raw *regexp.Regexp
	line         bool
}

func newValueMask(prefix, bare string, line bool) *valueMask {
	return &valueMask{
		escaped: regexp.MustCompile(prefix + `(?P<v>` + quotedEscaped + `|` + bare + `)`),
		raw:     regexp.MustCompile(prefix + `(?P<v>` + quotedRaw + `|` + bare + `)`),
		line:    line,
	}
}

type span struct {
	start, end int
	line       bool
}

func sequentialSpans(s string, ms []*valueMask) []span {
	cur := s
	lo, hi := make([]int, len(s)), make([]int, len(s))
	for i := range s {
		lo[i], hi[i] = i, i+1
	}
	var out []span
	for _, line := range []bool{false, true} {
		for _, m := range ms {
			if m.line != line {
				continue
			}
			v := 2 * m.raw.SubexpIndex("v")
			var b strings.Builder
			var nlo, nhi []int
			last := 0
			for _, x := range m.raw.FindAllStringSubmatchIndex(cur, -1) {
				a, e := x[v], x[v+1]
				if e <= a {
					continue
				}
				olo, ohi := lo[a], hi[a]
				for p := a; p < e; p++ {
					olo, ohi = min(olo, lo[p]), max(ohi, hi[p])
				}
				if line {
					out = append(out, span{olo, ohi, false})
				}
				tok := Masked
				if q := cur[a]; q == '"' || q == '\'' {
					tok = string(q) + Masked + string(q)
				}
				b.WriteString(cur[last:a])
				b.WriteString(tok)
				nlo, nhi = append(nlo, lo[last:a]...), append(nhi, hi[last:a]...)
				for range len(tok) {
					nlo, nhi = append(nlo, olo), append(nhi, ohi)
				}
				last = e
			}
			b.WriteString(cur[last:])
			cur, lo, hi = b.String(), append(nlo, lo[last:]...), append(nhi, hi[last:]...)
		}
	}
	return out
}

func maskValues(s string, ms ...*valueMask) string {
	spans := sequentialSpans(s, ms)
	for _, m := range ms {
		for _, re := range []*regexp.Regexp{m.escaped, m.raw} {
			v := 2 * re.SubexpIndex("v")
			for _, x := range re.FindAllStringSubmatchIndex(s, -1) {
				if x[v+1] > x[v] {
					q := s[x[v]]
					spans = append(spans, span{x[v], x[v+1], m.line && q != '"' && q != '\''})
				}
			}
		}
	}
	if len(spans) == 0 {
		return s
	}
	sort.Slice(spans, func(i, j int) bool { return spans[i].start < spans[j].start })
	var b strings.Builder
	last := 0
	for i := 0; i < len(spans); {
		cur := spans[i]
		for i++; ; i++ {
			if cur.line {
				if j := strings.IndexAny(s[cur.end:], "\r\n"); j >= 0 {
					cur.end += j
				} else {
					cur.end = len(s)
				}
			}
			if i >= len(spans) || spans[i].start >= cur.end {
				break
			}
			cur.end = max(cur.end, spans[i].end)
			cur.line = cur.line || spans[i].line
		}
		b.WriteString(s[last:cur.start])
		if q := s[cur.start]; q == '"' || q == '\'' {
			b.WriteByte(q)
			b.WriteString(Masked)
			b.WriteByte(q)
		} else {
			b.WriteString(Masked)
		}
		last = cur.end
	}
	return b.String() + s[last:]
}

func hasMinDigits(s string, min int) bool {
	n := 0
	for i := 0; i < len(s); i++ {
		if s[i] >= '0' && s[i] <= '9' {
			n++
			if n >= min {
				return true
			}
		}
	}
	return false
}

func replaceSkipUUID(s string, re *regexp.Regexp, repl string) string {
	locs := re.FindAllStringIndex(s, -1)
	if len(locs) == 0 {
		return s
	}
	var b strings.Builder
	last := 0
	for _, loc := range locs {
		if loc[0] >= 24 && uuidPrefixRe.MatchString(s[loc[0]-24:loc[0]]) {
			continue
		}
		b.WriteString(s[last:loc[0]])
		b.WriteString(repl)
		last = loc[1]
	}
	if last == 0 {
		return s
	}
	b.WriteString(s[last:])
	return b.String()
}

func Sanitize(s string) string {
	if !utf8.ValidString(s) {
		s = strings.ToValidUTF8(s, "\uFFFD")
	}
	s = strings.ReplaceAll(s, "\x00", "")
	hasLongNum := hasMinDigits(s, 8)
	hasKV := strings.ContainsAny(s, ":=")
	for i := 0; i < len(secretMasks); i++ {
		if secretMasks[i].value == nil {
			if (secretMasks[i].needsDigit && !hasLongNum) || (secretMasks[i].needSub != "" && !strings.Contains(s, secretMasks[i].needSub)) {
				continue
			}
			if secretMasks[i].skipUUID {
				s = replaceSkipUUID(s, secretMasks[i].re, secretMasks[i].repl)
				continue
			}
			s = secretMasks[i].re.ReplaceAllString(s, secretMasks[i].repl)
			continue
		}

		var ms []*valueMask
		for ; i < len(secretMasks) && secretMasks[i].value != nil; i++ {
			ms = append(ms, secretMasks[i].value)
		}
		i--
		if hasKV {
			s = maskValues(s, ms...)
		}
	}
	return s
}

func RedactedSpans(s string) [][2]int {
	if s == "" {
		return nil
	}
	hasLongNum := hasMinDigits(s, 8)
	hasKV := strings.ContainsAny(s, ":=")
	var out [][2]int
	for _, sm := range secretMasks {
		if sm.re != nil {
			if (sm.needsDigit && !hasLongNum) || (sm.needSub != "" && !strings.Contains(s, sm.needSub)) {
				continue
			}
			for _, loc := range sm.re.FindAllStringIndex(s, -1) {
				if len(loc) == 2 && loc[1] > loc[0] {
					if sm.skipUUID && loc[0] >= 24 && uuidPrefixRe.MatchString(s[loc[0]-24:loc[0]]) {
						continue
					}
					out = append(out, [2]int{loc[0], loc[1]})
				}
			}
			continue
		}
		if sm.value != nil && hasKV {
			for _, re := range []*regexp.Regexp{sm.value.escaped, sm.value.raw} {
				v := 2 * re.SubexpIndex("v")
				for _, x := range re.FindAllStringSubmatchIndex(s, -1) {
					if x[v+1] > x[v] {
						out = append(out, [2]int{x[v], x[v+1]})
					}
				}
			}
		}
	}
	return out
}

func SanitizeError(err error) (fault, msg string) {
	if err == nil {
		return "", ""
	}
	fault = contracts.FaultOf(err)
	if fault == "" {
		fault = contracts.FaultCode
	}
	msg = Sanitize(err.Error())
	if r := []rune(msg); len(r) > maxErrorRunes {
		msg = string(r[:maxErrorRunes]) + "…"
	}
	return fault, msg
}

func SanitizeRecord(r Record) (Record, error) {
	b, err := json.Marshal(r)
	if err != nil {
		return Record{}, err
	}
	var out Record
	if err := json.Unmarshal(b, &out); err != nil {
		return Record{}, err
	}
	sanitizeWalk(reflect.ValueOf(&out).Elem())
	if out.Steps == nil {
		out.Steps = []Step{}
	}
	if out.Spans == nil {
		out.Spans = []Span{}
	}
	return out, nil
}

func sanitizeWalk(v reflect.Value) {
	switch v.Kind() {
	case reflect.String:
		if v.CanSet() {
			v.SetString(Sanitize(v.String()))
		}
	case reflect.Struct:
		for i := range v.NumField() {
			if v.Type().Field(i).IsExported() {
				sanitizeWalk(v.Field(i))
			}
		}
	case reflect.Slice, reflect.Array:
		for i := range v.Len() {
			sanitizeWalk(v.Index(i))
		}
	case reflect.Map:
		if v.Type().Key().Kind() != reflect.String || v.Type().Elem().Kind() != reflect.String {
			return
		}
		for _, k := range v.MapKeys() {
			key, val := k.String(), v.MapIndex(k).String()
			clean := Sanitize(val)
			if Sanitize(key+"="+val) != key+"="+val && clean == val {
				clean = Masked
			}
			nk, nv := reflect.New(k.Type()).Elem(), reflect.New(v.Type().Elem()).Elem()
			nk.SetString(Sanitize(key))
			nv.SetString(clean)
			v.SetMapIndex(k, reflect.Value{})
			v.SetMapIndex(nk, nv)
		}
	}
}
