package evidence

import (
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/data/normalization"
)

func KnowledgePart(raw string, keywords []string) string {
	var clauses []string
	start := 0
	for i := 0; i < len(raw); i++ {
		if strings.IndexByte(",;.?!", raw[i]) >= 0 && (i+1 == len(raw) || raw[i+1] == ' ' || raw[i+1] == '\n') {
			clauses = append(clauses, raw[start:i+1])
			start = i + 1
		}
	}
	clauses = append(clauses, raw[start:])
	var kept []string
	n := 0
	for _, c := range clauses {
		if c = strings.TrimSpace(c); c == "" {
			continue
		}
		n++
		if slices.ContainsFunc(keywords, func(k string) bool { return normalization.ContainsPhrase(c, k) }) {
			kept = append(kept, c)
		}
	}
	if len(kept) == 0 || len(kept) == n {
		return ""
	}
	return strings.Join(kept, " ")
}

func KnowledgeTopic(in contracts.NormalizedInput) string {
	b := []byte(in.Raw)
	for _, s := range in.Spans {
		if s.Kind == contracts.ValueTerm || s.Start < 0 || s.End > len(b) || s.Start >= s.End {
			continue
		}
		for i := s.Start; i < s.End; i++ {
			b[i] = ' '
		}
	}
	return string(b)
}

func ExpandAbbr(eng *normalization.Engine, in contracts.NormalizedInput, now time.Time) contracts.NormalizedInput {
	in = CanonCodes(eng, in, now)
	var b strings.Builder
	last := 0
	for _, sp := range in.Spans {
		def, ok := eng.Term(sp.Value.Text)
		if sp.Kind != contracts.ValueTerm || !strings.HasPrefix(sp.Rule, "abbr:") || !ok || def.Label == "" || sp.Start < last || sp.End > len(in.Raw) {
			continue
		}
		b.WriteString(in.Raw[last:sp.Start] + def.Label)
		last = sp.End
	}
	if last == 0 {
		return in
	}
	return eng.Normalize(b.String()+in.Raw[last:], normalization.Options{Now: now})
}

func CanonCodes(eng *normalization.Engine, in contracts.NormalizedInput, now time.Time) contracts.NormalizedInput {
	var b strings.Builder
	last := 0
	for _, sp := range in.Spans {
		if sp.Kind != contracts.ValueCode || !strings.HasPrefix(sp.Rule, "code:") || sp.Value.Text == "" || sp.Value.Text == sp.Raw ||
			sp.Start < last || sp.End > len(in.Raw) {
			continue
		}
		b.WriteString(in.Raw[last:sp.Start] + sp.Value.Text)
		last = sp.End
	}
	if last == 0 {
		return in
	}
	return eng.Normalize(b.String()+in.Raw[last:], normalization.Options{Now: now})
}

var RefLabels = []string{"điều", "khoản", "điểm", "mục", "chương", "phụ lục", "thông tư", "nghị định", "quyết định"}

var DocLabels = []string{"bảng", "hình", "biểu đồ", "sơ đồ"}

var refPattern, refNext = RefRegexps(RefLabels)
var (
	docRefPattern, docRefNext = RefRegexps(append(slices.Clone(RefLabels), DocLabels...))
	foldedDocLabels           = buildFoldedLabelSet(DocLabels)
)

func buildFoldedLabelSet(names []string) map[string]struct{} {
	out := make(map[string]struct{}, len(names))
	for _, l := range names {
		out[normalization.Fold(l)] = struct{}{}
	}
	return out
}

func RefRegexps(names []string) (*regexp.Regexp, *regexp.Regexp) {
	var alt []string
	for _, l := range names {
		alt = append(alt, regexp.QuoteMeta(l), regexp.QuoteMeta(normalization.Fold(l)))
	}
	labels := strings.Join(alt, "|")
	return regexp.MustCompile(`(?i)(?:^|[^\p{L}\p{N}])((` + labels + `)(?:\s+(?:số|so))?\s+(\d+(?:[./]\d+)*))`),
		regexp.MustCompile(`(?i)^(?:` + labels + `|của|cua)(?:[^\p{L}\p{N}]|$)`)
}

type SectionRef struct {
	Key string
	Num [2]int
}

func SectionRefs(in contracts.NormalizedInput, docs bool) []SectionRef {
	pattern, next := refPattern, refNext
	if docs {
		pattern, next = docRefPattern, docRefNext
	}
	var out []SectionRef
	for _, m := range pattern.FindAllStringSubmatchIndex(in.Raw, -1) {
		ns, ne := m[6], m[7]
		rest := strings.TrimLeft(in.Raw[ne:], " ")
		label := normalization.Fold(strings.ToLower(in.Raw[m[4]:m[5]]))
		_, isDocLabel := foldedDocLabels[label]
		named := docs && isDocLabel && strings.ContainsAny(in.Raw[ns:ne], "./")
		if r, _ := utf8.DecodeRuneInString(rest); rest != "" && (unicode.IsLetter(r) || unicode.IsDigit(r)) && !next.MatchString(rest) && !named {
			continue
		}
		num := false
		for _, sp := range in.Spans {
			if sp.End <= ns || sp.Start >= ne {
				continue
			}
			if num = (sp.Kind == contracts.ValueNumber || sp.Kind == contracts.ValueCode) && sp.Start >= ns && sp.End <= ne; !num {
				break
			}
		}
		if num {
			out = append(out, SectionRef{Key: label + " " + in.Raw[ns:ne], Num: [2]int{ns, ne}})
		}
	}
	return out
}
