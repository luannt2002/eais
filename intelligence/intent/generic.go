package intent

import (
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/data/normalization"
)

func (s *Set) inRange(metric string, v contracts.Value) bool {
	return s.opt.ValueInRange == nil || s.opt.ValueInRange(metric, v)
}

func (s *Set) generic(in contracts.NormalizedInput, res contracts.Resolution, implicit string) (Def, bool, string) {
	raw := in.Raw
	if !slices.ContainsFunc(s.opt.FocusMarkers, func(m string) bool { return len(normalization.PhraseSpans(raw, m)) > 0 }) {
		return Def{}, false, "câu không có cụm xác nhận"
	}
	gen, term, errMsg := s.findUniqueWeakIntent(in, implicit)
	if errMsg != "" {
		return Def{}, false, errMsg
	}
	metric := gen.MetricByTerm[term]
	own, other := s.collectMetricWords(term, metric)
	covered := make([]bool, len(raw))
	s.markCoveredSpans(covered, in, res, gen, metric)
	s.markCoveredMarkers(covered, in, res, own, other)
	bad, meaning := firstUnexplainedWord(raw, covered, own)
	if bad != "" {
		return Def{}, false, fmt.Sprintf("chữ %s chưa được giải thích (không phải tên, mốc, lượng, thuật ngữ, cụm xác nhận, từ trung tính hay mảnh từ khoá của ý định riêng)", contracts.Quote(bad))
	}
	if !meaning {
		return gen, false, "câu không nêu nghĩa số liệu nào (không có mảnh từ khoá của ý định riêng)"
	}
	return gen, true, "mọi chữ còn lại được giải thích (tên, mốc, lượng, thuật ngữ, cụm xác nhận, mảnh từ khoá của ý định riêng)"
}

func (s *Set) findUniqueWeakIntent(in contracts.NormalizedInput, implicit string) (Def, string, string) {
	var gen []Def
	term := ""
	for _, sp := range in.SpansOf(contracts.ValueTerm) {
		for _, d := range s.defs {
			if d.Weak && slices.Contains(d.Terms, sp.Value.Text) && !slices.ContainsFunc(gen, func(g Def) bool { return g.Name == d.Name }) {
				gen, term = append(gen, d), sp.Value.Text
			}
		}
	}
	if len(gen) == 0 && implicit != "" {
		for _, d := range s.defs {
			if d.Weak && slices.Contains(d.Terms, implicit) {
				gen, term = append(gen, d), implicit
			}
		}
	}
	if len(gen) != 1 || gen[0].MetricByTerm[term] == "" {
		return Def{}, "", fmt.Sprintf("không có đúng một ý định yếu đòi thuật ngữ của câu (có %d)", len(gen))
	}
	return gen[0], term, ""
}

func (s *Set) collectMetricWords(term, metric string) (own, other []string) {
	for _, d := range s.defs {
		if d.Weak || len(d.Terms) == 0 || contracts.RouteKind(d.Route) == contracts.RouteRAG {
			continue
		}
		for _, k := range d.Keywords {
			if d.MetricByTerm[term] == metric {
				own = append(own, strings.Fields(k)...)
			} else {
				other = append(other, strings.Fields(k)...)
			}
		}
	}
	return own, other
}

func (s *Set) markCoveredSpans(covered []bool, in contracts.NormalizedInput, res contracts.Resolution, gen Def, metric string) {
	raw := in.Raw
	cover := func(st, en int) {
		for i := max(st, 0); i < en && i < len(covered); i++ {
			covered[i] = true
		}
	}
	types := make([]string, 0, len(res.Entities))
	for _, e := range res.Entities {
		cover(e.Start, e.End)
		types = append(types, e.Type)
	}
	for _, m := range res.Ambiguous {
		cover(m.Start, m.End)
	}
	for _, sp := range in.Spans {
		switch sp.Kind {
		case contracts.ValueDate, contracts.ValuePeriod:
			cover(sp.Start, sp.End)
			if ws, we, ok := normalization.PeriodWordBefore(raw, sp.Start); ok {
				cover(ws, we)
			}
		case contracts.ValueTerm:
			if slices.Contains(gen.Terms, sp.Value.Text) || slices.Contains(types, sp.Value.Text) {
				cover(sp.Start, sp.End)
			}
		case contracts.ValueQuantity:
			if s.opt.QuantityFits != nil && s.opt.QuantityFits(metric, sp.Value) && (!strings.Contains(sp.Rule, "unit_from_term") || s.inRange(metric, sp.Value)) {
				cover(sp.Start, sp.End)
			}
		case contracts.ValueNumber:
			if s.inRange(metric, sp.Value) {
				cover(sp.Start, sp.End)
			}
		case contracts.ValueCode:
			cover(sp.Start, sp.End)
		}
	}
}

func (s *Set) markCoveredMarkers(covered []bool, in contracts.NormalizedInput, res contracts.Resolution, own, other []string) {
	raw := in.Raw
	cover := func(st, en int) {
		for i := max(st, 0); i < en && i < len(covered); i++ {
			covered[i] = true
		}
	}
	for _, p := range slices.Concat(s.opt.FocusMarkers, s.cues) {
		for _, sp := range normalization.PhraseSpans(raw, p) {
			cover(sp[0], sp[1])
		}
	}
	rawBG := maskRanges(raw, s.backgroundRanges(raw))
	for _, r := range s.premiseRanges(in, res, rawBG) {
		cover(r[0], r[1])
	}
	whole := func(w string, list []string) bool {
		return slices.ContainsFunc(list, func(c string) bool {
			sp := normalization.PhraseSpans(w, c)
			return len(sp) > 0 && sp[0][0] == 0 && sp[0][1] == len(w)
		})
	}
	neutral := slices.Clone(s.opt.NeutralWords)
	for _, m := range s.opt.FocusMarkers {
		neutral = append(neutral, strings.Fields(m)...)
	}
	for _, p := range neutral {
		if whole(p, other) && !whole(p, own) {
			continue
		}
		for _, sp := range normalization.PhraseSpans(raw, p) {
			cover(sp[0], sp[1])
		}
	}
}

func firstUnexplainedWord(raw string, covered []bool, own []string) (bad string, meaning bool) {
	for i := 0; i < len(raw); {
		r, n := utf8.DecodeRuneInString(raw[i:])
		if covered[i] || !(unicode.IsLetter(r) || unicode.IsDigit(r)) {
			i += n
			continue
		}
		j := i
		for j < len(raw) && !covered[j] {
			rr, m := utf8.DecodeRuneInString(raw[j:])
			if !unicode.IsLetter(rr) && !unicode.IsDigit(rr) {
				break
			}
			j += m
		}
		if !slices.ContainsFunc(own, func(c string) bool {
			return slices.ContainsFunc(normalization.PhraseSpans(raw, c), func(sp [2]int) bool { return sp[0] == i && sp[1] == j })
		}) {
			return raw[i:j], false
		}
		meaning = true
		i = j
	}
	return "", meaning
}
