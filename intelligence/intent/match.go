package intent

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/data/normalization"
)

func (s *Set) hitsBG(masked, keep string, ignore []string) (counts, first []int, phrases [][]string) {
	counts, first, phrases = keywordHits(s.hitDefs(), masked, ignore)
	if masked == keep {
		return counts, first, phrases
	}
	kc, kf, kp := keywordHits(s.hitDefs(), keep, ignore)
	for i, d := range s.defs {
		if r := contracts.RouteKind(d.Route); r != contracts.RouteSQLQuery && r != contracts.RouteCalculation {
			counts[i], first[i], phrases[i] = kc[i], kf[i], kp[i]
		}
	}
	return counts, first, phrases
}

func keywordHits(defs []Def, text string, ignore []string) (counts, first []int, phrases [][]string) {
	type hit struct{ def, start, end int }
	var all []hit
	for i, d := range defs {
		for _, k := range d.Keywords {
			for _, sp := range normalization.PhraseSpans(text, k) {
				all = append(all, hit{i, sp[0], sp[1]})
			}
		}
	}
	for _, p := range ignore {
		for _, sp := range normalization.PhraseSpans(text, p) {
			all = append(all, hit{-1, sp[0], sp[1]})
		}
	}
	counts, first, phrases = make([]int, len(defs)), make([]int, len(defs)), make([][]string, len(defs))
	for i := range first {
		first[i] = len(text)
	}
	for _, h := range all {
		if h.def < 0 {
			continue
		}
		covered := false
		for _, o := range all {
			if o.start <= h.start && h.end <= o.end && o.end-o.start > h.end-h.start {
				covered = true
				break
			}
		}
		if !covered {
			counts[h.def]++
			first[h.def] = min(first[h.def], h.start)
			phrases[h.def] = append(phrases[h.def], text[h.start:h.end])
		}
	}
	return counts, first, phrases
}

func (s *Set) implicitTerm(in contracts.NormalizedInput, res contracts.Resolution) (implicit string, other bool) {
	explicit := false
	for _, sp := range in.SpansOf(contracts.ValueTerm) {
		t := sp.Value.Text
		isDefault := slices.Contains(s.opt.DefaultTerms, t)
		explicit = explicit || isDefault
		if !isDefault && s.opt.Measurable != nil && s.opt.Measurable(t) {
			other = true
		}
	}
	if len(s.opt.DefaultTerms) == 0 || explicit || other || len(res.Entities)+len(res.Ambiguous) == 0 {
		return "", other
	}
	return s.opt.DefaultTerms[0], false
}

func requires(d Def, term string) bool {
	return slices.Contains(d.Terms, term)
}

func hasTerm(d Def, in contracts.NormalizedInput) bool {
	if len(d.Terms) == 0 {
		return true
	}
	for _, sp := range in.SpansOf(contracts.ValueTerm) {
		if slices.Contains(d.Terms, sp.Value.Text) {
			return true
		}
	}
	return false
}

func hitsText(defs []Def, counts []int, phrases [][]string) string {
	var out []string
	for i, d := range defs {
		if counts[i] > 0 {
			out = append(out, fmt.Sprintf("%s [%s]", d.Name, quoteAll(phrases[i])))
		}
	}
	return strings.Join(out, " · ")
}

func quoteAll(phrases []string) string {
	quoted := make([]string, len(phrases))
	for i, p := range phrases {
		quoted[i] = contracts.Quote(p)
	}
	return strings.Join(quoted, ", ")
}

func defNames(defs []Def) string {
	names := make([]string, len(defs))
	for i, d := range defs {
		names[i] = d.Name
	}
	return strings.Join(names, ", ")
}

func refKeys(refs []contracts.EntityRef) []string {
	out := make([]string, len(refs))
	for i, r := range refs {
		out[i] = r.Key
	}
	return out
}

func orAny(types []string) string {
	if len(types) == 0 {
		return "mọi loại"
	}
	return strings.Join(types, "|")
}

func (s *Set) ambiguousHint(res contracts.Resolution) string {
	if len(res.Ambiguous) == 0 {
		return ""
	}
	ms := make([]string, len(res.Ambiguous))
	for i, m := range res.Ambiguous {
		ms[i] = contracts.Quote(m.Mention)
	}
	by := "phạm vi dữ liệu của người hỏi"
	if s.opt.NarrowParentLabel != "" {
		by = s.opt.NarrowParentLabel + " đã nêu hay " + by
	}
	return " — có cụm mơ hồ " + strings.Join(ms, ", ") + " (router có thể gỡ ở S5 bằng " + by + ")"
}

func termFor(d Def, in contracts.NormalizedInput, implicit string) string {
	for _, sp := range in.SpansOf(contracts.ValueTerm) {
		if _, ok := d.MetricByTerm[sp.Value.Text]; ok {
			return sp.Value.Text
		}
	}
	return implicit + " (hiểu ngầm)"
}

func mapKeys(m map[string]string) string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return strings.Join(keys, "|")
}

func originsOf(res contracts.Resolution, cands, clash []contracts.EntityRef, clashSlot string, mentioned int) []Origin {
	mentionOf := func(id string) string {
		for _, m := range res.Ambiguous {
			for _, c := range m.Candidates {
				if c.ID == id {
					return m.Mention
				}
			}
		}
		return ""
	}
	var w Why
	for _, c := range cands {
		w.addOrigin(Origin{ID: c.ID, From: OriginS3, Note: fmt.Sprintf("ứng viên của cụm mơ hồ %s", contracts.Quote(mentionOf(c.ID)))})
	}
	for _, e := range clash {
		why := fmt.Sprintf("khe %s chỉ nhận một thực thể mà câu nêu %d", clashSlot, mentioned)
		if slices.ContainsFunc(res.Entities, func(r contracts.EntityRef) bool { return r.ID == e.ID }) {
			w.addOrigin(Origin{ID: e.ID, From: OriginS4, Note: fmt.Sprintf("thực thể rõ %s ở S3, S4 gộp vào danh sách vì %s", contracts.Quote(e.Mention), why)})
		} else {
			w.addOrigin(Origin{ID: e.ID, From: OriginS3, Note: fmt.Sprintf("ứng viên của cụm mơ hồ %s, S4 giữ trong danh sách vì %s", contracts.Quote(mentionOf(e.ID)), why)})
		}
	}
	return w.Origins
}
