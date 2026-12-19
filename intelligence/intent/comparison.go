package intent

import (
	"slices"
	"strings"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/data/normalization"
)

func (s *Set) comparison(matched []Def, text string, in contracts.NormalizedInput, res contracts.Resolution, now time.Time, implicit string, w *Why) (Result, bool) {
	cs, ce, ok := s.comparisonScope(text)
	if !ok {
		return Result{}, false
	}
	named, derived, metrics, first := s.collectComparisonDefs(matched, text[cs:ce], in, implicit)
	if len(named) == 0 {
		return Result{}, false
	}
	distinct := make(map[string]struct{}, len(named))
	for _, d := range named {
		distinct[metrics[d.Name]] = struct{}{}
	}
	if len(derived) > 0 && s.derivedCoversAll(derived, distinct) {
		return Result{}, false
	}
	if len(named) == 2 && len(distinct) == 2 {
		return s.buildComparisonPair(matched, named[0], named[1], metrics, first, in, res, now, implicit, w), true
	}
	if len(derived) == 0 && len(distinct) < 3 {
		return Result{}, false
	}
	names := make([]string, 0, len(derived)+len(named))
	for _, d := range slices.Concat(derived, named) {
		names = append(names, d.Name)
	}
	w.reason("câu có dấu hiệu so sánh nhưng các chỉ số nêu (%s) không thành đúng một cặp hai chỉ số khác nhau — không chọn cặp thay người hỏi, hỏi lại", strings.Join(names, ", "))
	return Result{Ambiguous: names}, true
}

func (s *Set) collectComparisonDefs(matched []Def, scope string, in contracts.NormalizedInput, implicit string) (named, derived []Def, metrics map[string]string, first map[string]int) {
	matchedSet := make(map[string]struct{}, len(matched))
	for _, m := range matched {
		matchedSet[m.Name] = struct{}{}
	}
	counts, firsts, _ := keywordHits(s.hitDefs(), scope, s.ignorePhrases)
	metrics, first = map[string]string{}, map[string]int{}
	for i, d := range s.defs {
		if counts[i] == 0 {
			continue
		}
		if _, ok := matchedSet[d.Name]; !ok {
			continue
		}
		first[d.Name] = firsts[i]
		switch m, _ := metricOf(d, in, implicit); {
		case d.Derived != "":
			derived = append(derived, d)
		case !d.Weak && contracts.RouteKind(d.Route) == contracts.RouteSQLQuery && m != "":
			named = append(named, d)
			metrics[d.Name] = m
		}
	}
	return named, derived, metrics, first
}

func (s *Set) derivedCoversAll(derived []Def, distinct map[string]struct{}) bool {
	if s.opt.DerivedOperands == nil {
		return true
	}
	for m := range distinct {
		covered := slices.ContainsFunc(derived, func(d Def) bool {
			l, r, ok := s.opt.DerivedOperands(d.Derived)
			return ok && (m == l || m == r)
		})
		if !covered {
			return false
		}
	}
	return true
}

func (s *Set) buildComparisonPair(matched []Def, left, right Def, metrics map[string]string, first map[string]int, in contracts.NormalizedInput, res contracts.Resolution, now time.Time, implicit string, w *Why) Result {
	if first[right.Name] < first[left.Name] {
		left, right = right, left
	}
	r := s.fill(left, in, res, now, implicit, w)
	r.Intent.Slots["compare_metric"] = contracts.Slot{Name: "compare_metric", Text: metrics[right.Name]}
	r.Intent.Rule += "+compare:" + right.Name
	r.Compare = right.Name
	w.reason("câu so sánh: %s so với %s (hai chỉ số khác nhau trong cùng mệnh đề kèm dấu hiệu so sánh) — phép tính hiệu theo thứ tự nhắc, không phải câu mơ hồ", left.Name, right.Name)
	for _, d := range matched {
		if d.Name != left.Name && d.Name != right.Name {
			w.reject("%s: khớp đủ nhưng không phải vế của phép so sánh %s so với %s", d.Name, left.Name, right.Name)
		}
	}
	return r
}

func (s *Set) comparisonScope(text string) (start, end int, ok bool) {
	counts, _, _ := keywordHits(s.hitDefs(), text, s.ignorePhrases)
	for i, d := range s.defs {
		if d.Derived != "" && counts[i] > 0 {
			return 0, len(text), true
		}
	}
	for _, c := range clauseSpans(text) {
		if s.comparing(text[c[0]:c[1]]) {
			return c[0], c[1], true
		}
	}
	return 0, 0, false
}

func (s *Set) comparing(text string) bool {
	return slices.ContainsFunc(s.opt.ComparisonMarkers, func(m string) bool { return normalization.ContainsPhrase(text, m) })
}
