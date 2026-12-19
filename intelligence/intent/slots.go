package intent

import (
	"slices"
	"strings"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/data/normalization"
)

func metricOf(d Def, in contracts.NormalizedInput, implicit string) (metric, rule string) {
	for _, sp := range in.SpansOf(contracts.ValueTerm) {
		if m, ok := d.MetricByTerm[sp.Value.Text]; ok {
			return m, ""
		}
	}
	if implicit != "" {
		if m, ok := d.MetricByTerm[implicit]; ok {
			return m, "+default_term:" + implicit
		}
	}
	return "", ""
}

func (s *Set) fill(top Def, in contracts.NormalizedInput, res contracts.Resolution, now time.Time, implicit string, w *Why) Result {
	it := contracts.Intent{Name: top.Name, Confidence: 1, Slots: map[string]contracts.Slot{}, Rule: "intent:rules"}
	var candidates []contracts.EntityRef
	var unclear Unclear
	clashSlot, clashMentioned := "", 0
	for _, sd := range top.Slots {
		switch sd.From {
		case "entity":
			cands, cs, cm := s.fillEntitySlot(&it, sd, res, &unclear, w)
			candidates = append(candidates, cands...)
			if cs != "" {
				clashSlot, clashMentioned = cs, cm
			}
		case "period":
			fillPeriodSlot(&it, sd, in, now, &unclear, w)
		}
	}
	fillMetricSlot(&it, top, in, implicit, w)
	if len(unclear.Entities) > 0 {
		candidates = nil
	}
	w.Origins = originsOf(res, candidates, unclear.Entities, clashSlot, clashMentioned)
	w.reason("luật %s", it.Rule)
	return Result{Intent: it, Candidates: candidates, Unclear: unclear}
}

func (s *Set) fillEntitySlot(it *contracts.Intent, sd SlotDef, res contracts.Resolution, unclear *Unclear, w *Why) (candidates []contracts.EntityRef, clashSlot string, clashMentioned int) {
	for _, a := range res.Ambiguous {
		for _, c := range a.Candidates {
			if hasType(sd.Types, c.Type) {
				candidates = append(candidates, c)
			}
		}
	}
	if clash, mentioned := clashing(res, sd.Types); len(clash) > 0 {
		it.Missing = append(it.Missing, sd.Name)
		unclear.Entities = append(unclear.Entities, clash...)
		w.reason("khe %s thiếu: câu nêu %d thực thể khác nhau cùng loại (%s) cho khe chỉ nhận một — không lấy thực thể nhắc đầu", sd.Name, len(mentioned), contracts.Brief(refKeys(mentioned), 6, "thực thể"))
		if dropped := slices.DeleteFunc(slices.Clone(mentioned), func(e contracts.EntityRef) bool {
			return slices.ContainsFunc(clash, func(c contracts.EntityRef) bool { return c.ID == e.ID })
		}); len(dropped) > 0 {
			w.reason("hỏi lại chỉ liệt kê ứng viên của bí danh mơ hồ (%s): thực thể rõ %s chỉ góp vào việc đếm chủ thể, không phải thứ người hỏi cần chọn (D-OP-11 = b)", contracts.Brief(refKeys(clash), 6, "thực thể"), contracts.Brief(refKeys(dropped), 6, "thực thể"))
		}
		return candidates, sd.Name, len(mentioned)
	}
	if e, ok := firstOfTypes(res.Entities, sd.Types); ok {
		ref := e
		it.Slots[sd.Name] = contracts.Slot{Name: sd.Name, Entity: &ref}
		w.reason("khe %s ← %s (thực thể rõ đầu tiên đúng loại)", sd.Name, e.Key)
		return candidates, "", 0
	}
	if sd.Required {
		it.Missing = append(it.Missing, sd.Name)
		w.reason("khe %s thiếu: không có thực thể rõ đúng loại (%s)%s", sd.Name, orAny(sd.Types), s.ambiguousHint(res))
	}
	return candidates, "", 0
}

func fillPeriodSlot(it *contracts.Intent, sd SlotDef, in contracts.NormalizedInput, now time.Time, unclear *Unclear, w *Why) {
	ps := distinctPeriods(in)
	if len(ps) > 1 || len(in.InvalidDates) > 0 {
		it.Missing = append(it.Missing, sd.Name)
		if len(ps) > 1 {
			unclear.Periods = ps
		}
		unclear.Invalid = in.InvalidDates
		w.reason("khe %s thiếu: câu nêu %d mốc thời gian khác nhau và %d ngày hỏng — không lấy mốc nhắc đầu, không rơi về ngày mặc định", sd.Name, len(ps), len(in.InvalidDates))
		return
	}
	if len(ps) == 1 {
		v := ps[0].Value
		it.Slots[sd.Name] = contracts.Slot{Name: sd.Name, Value: &v, Text: ps[0].Raw}
		w.reason("khe %s ← %s (mốc %s trong câu)", sd.Name, contracts.Quote(v.Text), contracts.Quote(ps[0].Raw))
		return
	}
	if v, ok := defaultPeriod(sd.Default, now); ok {
		it.Slots[sd.Name] = contracts.Slot{Name: sd.Name, Value: &v, Text: sd.Default}
		w.reason("khe %s ← %s (câu không nêu mốc: mặc định %s của pack)", sd.Name, v.Text, sd.Default)
		return
	}
	if sd.Required {
		it.Missing = append(it.Missing, sd.Name)
		w.reason("khe %s thiếu: câu không nêu mốc và pack không có mặc định", sd.Name)
	}
}

func fillMetricSlot(it *contracts.Intent, top Def, in contracts.NormalizedInput, implicit string, w *Why) {
	if m, rule := metricOf(top, in, implicit); m != "" {
		it.Slots["metric"] = contracts.Slot{Name: "metric", Text: m}
		it.Rule += rule
		w.reason("chỉ số %s (theo thuật ngữ %s của ý định %s)", m, termFor(top, in, implicit), top.Name)
	}
	if top.Derived != "" {
		it.Slots["metric"] = contracts.Slot{Name: "metric", Text: top.Derived}
		w.reason("chỉ số dẫn xuất %s (ý định %s khai)", top.Derived, top.Name)
	}
	if len(top.MetricByTerm) > 0 || top.Derived != "" {
		if _, ok := it.Slots["metric"]; !ok {
			it.Missing = append(it.Missing, "metric")
			w.reason("chỉ số thiếu: ý định %s chọn chỉ số theo thuật ngữ mà câu không có thuật ngữ nào trong %s", top.Name, mapKeys(top.MetricByTerm))
		}
	}
}

func firstOfTypes(es []contracts.EntityRef, types []string) (contracts.EntityRef, bool) {
	for _, e := range es {
		if hasType(types, e.Type) {
			return e, true
		}
	}
	return contracts.EntityRef{}, false
}

func clashing(res contracts.Resolution, types []string) (list, mentioned []contracts.EntityRef) {
	var uniq []contracts.EntityRef
	count := map[string]int{}
	seen := map[string]struct{}{}
	viable := map[string]struct{}{}
	for _, e := range res.Entities {
		if _, dup := seen[e.ID]; hasType(types, e.Type) && !dup {
			seen[e.ID] = struct{}{}
			uniq = append(uniq, e)
			count[e.Type]++
		}
	}
	for _, m := range res.Ambiguous {
		if m.Type == "" || !hasType(types, m.Type) || slices.ContainsFunc(m.Candidates, func(c contracts.EntityRef) bool { _, ok := seen[c.ID]; return ok }) {
			continue
		}
		count[m.Type]++
		for _, c := range m.Candidates {
			viable[c.ID] = struct{}{}
			if _, dup := seen[c.ID]; !dup {
				seen[c.ID] = struct{}{}
				uniq = append(uniq, c)
			}
		}
	}
	var out []contracts.EntityRef
	for _, e := range uniq {
		if count[e.Type] > 1 {
			out = append(out, e)
		}
	}
	mentioned = slices.Clone(out)
	if slices.ContainsFunc(out, func(e contracts.EntityRef) bool { _, ok := viable[e.ID]; return ok }) {
		out = slices.DeleteFunc(out, func(e contracts.EntityRef) bool { _, ok := viable[e.ID]; return !ok })
	}
	return out, mentioned
}

func distinctPeriods(in contracts.NormalizedInput) []contracts.Span {
	var out []contracts.Span
	for _, sp := range in.SpansOf(contracts.ValuePeriod, contracts.ValueDate) {
		if !slices.ContainsFunc(out, func(o contracts.Span) bool { return o.Value.Text == sp.Value.Text }) {
			out = append(out, sp)
		}
	}
	var kept []contracts.Span
	for _, a := range out {
		enclosing := slices.ContainsFunc(out, func(b contracts.Span) bool {
			return b.Value.Text != a.Value.Text && covers(a.Value.Text, b.Value.Text) && adjacent(in.Raw, a, b)
		})
		if !enclosing {
			kept = append(kept, a)
		}
	}
	return kept
}

var nestingWordSet = map[string]struct{}{
	"trong": {},
	"thuoc": {},
	"cua":   {},
	"vao":   {},
}

func covers(outer, inner string) bool {
	of, ot, _ := strings.Cut(outer, "/")
	if ot == "" {
		ot = of
	}
	inf, it, _ := strings.Cut(inner, "/")
	if it == "" {
		it = inf
	}
	return of <= inf && it <= ot
}

func adjacent(raw string, a, b contracts.Span) bool {
	if b.Start < a.Start {
		a, b = b, a
	}
	if a.End < 0 || a.End > b.Start || b.Start > len(raw) {
		return false
	}
	gap := strings.TrimSpace(raw[a.End:b.Start])
	if gap == "" {
		return true
	}
	_, ok := nestingWordSet[normalization.Fold(gap)]
	return ok
}

func hasType(types []string, t string) bool {
	return len(types) == 0 || slices.Contains(types, t)
}

func firstPeriod(in contracts.NormalizedInput) (contracts.Span, bool) {
	sp := in.SpansOf(contracts.ValuePeriod, contracts.ValueDate)
	if len(sp) == 0 {
		return contracts.Span{}, false
	}
	return sp[0], true
}

func defaultPeriod(def string, now time.Time) (contracts.Value, bool) {
	d := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	switch def {
	case "today":
		return contracts.Value{Kind: contracts.ValueDate, Text: d.Format("2006-01-02")}, true
	case "this_month":
		from := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
		to := from.AddDate(0, 1, -1)
		return contracts.Value{Kind: contracts.ValuePeriod, Text: from.Format("2006-01-02") + "/" + to.Format("2006-01-02")}, true
	}
	return contracts.Value{}, false
}
