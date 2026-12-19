package rag

import (
	"context"
	"fmt"
	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/data/normalization"
	ragchunk "github.com/luannt2002/eais/intelligence/rag/chunk"
	"maps"
	"slices"
	"strconv"
	"strings"
	"sync"
)

func (ix *MemoryIndex) extend(ctx context.Context, query string, df map[string]int, seen int, ok func(*chunk) bool, cs []*chunk,
	out []contracts.Evidence) ([]*chunk, []contracts.Evidence) {
	kq, has := contracts.KnowledgeQueryFrom(ctx)
	if !has || (kq.AdjacentChunks <= 0 && (kq.TableSlots <= 0 || !kq.WholeTables)) || len(cs) == 0 {
		return cs, out
	}
	in := map[*chunk]struct{}{}
	for _, c := range cs {
		in[c] = struct{}{}
	}

	floor := out[len(out)-1].Confidence
	var lines []string
	if n := kq.AdjacentChunks; n > 0 {
		var ncs []*chunk
		near := func(c *chunk, d int) *chunk {
			p := c.pos + d
			if p < 0 || p >= len(ix.chunks) {
				return nil
			}
			x := &ix.chunks[p]
			if _, seen := in[x]; seen || x.doc != c.doc || x.path != c.path || x.label != "" || x.whole != nil || !ok(x) {
				return nil
			}
			return x
		}
		budget := max(len(cs), 2*n)
		for i, c := range cs {
			if c.label != "" || c.whole != nil || budget <= 0 {
				continue
			}
			var before, after []*chunk
			for d := 1; d <= n && budget > 0; d++ {
				x := near(c, -d)
				if x == nil {
					break
				}
				before, in[x], budget = append([]*chunk{x}, before...), struct{}{}, budget-1
			}
			for d := 1; d <= n && budget > 0; d++ {
				x := near(c, d)
				if x == nil {
					break
				}
				after, in[x], budget = append(after, x), struct{}{}, budget-1
			}
			for _, x := range before {
				ncs = append(ncs, x)
				lines = append(lines, fmt.Sprintf("%s: đoạn kề trước %s (cùng mục)", evidenceID(x.doc, x.seq), out[i].ID))
			}
			for _, x := range after {
				ncs = append(ncs, x)
				lines = append(lines, fmt.Sprintf("%s: đoạn kề sau %s (cùng mục)", evidenceID(x.doc, x.seq), out[i].ID))
			}
		}
		for _, x := range ncs {
			cs, out = append(cs, x), append(out, evidenceOf(x, floor))
		}
	}
	if n := kq.TableSlots; n > 0 && kq.WholeTables {
		have := map[*wholeTable]struct{}{}
		for _, c := range cs {
			if c.whole != nil {
				have[c.whole] = struct{}{}
			}
		}
		q := slices.Sorted(maps.Keys(queryTerms(query)))
		best := map[*wholeTable]*chunk{}
		score := map[*wholeTable]float64{}
		for i := range ix.chunks {
			c := &ix.chunks[i]
			if _, exists := have[c.whole]; exists || c.label == "" || c.whole == nil || c.whole.text == "" || !labelAsked(c.label, query) || !ok(c) {
				continue
			}
			if s := idfScore(c, q, df, seen); best[c.whole] == nil || s > score[c.whole] {
				best[c.whole], score[c.whole] = c, s
			}
		}
		tabs := slices.Collect(maps.Keys(best))
		slices.SortFunc(tabs, func(a, b *wholeTable) int {
			if score[a] != score[b] {
				if score[a] > score[b] {
					return -1
				}
				return 1
			}
			if c := strings.Compare(best[a].doc.ID, best[b].doc.ID); c != 0 {
				return c
			}
			return a.seq - b.seq
		})
		for _, t := range tabs[:min(n, len(tabs))] {
			c := best[t]
			cs, out = append(cs, c), append(out, evidenceOf(c, floor))
			lines = append(lines, fmt.Sprintf("%s: thêm bảng — hàng «%s» khớp chỉ tiêu câu hỏi nêu, điểm từ khoá %.2f", evidenceID(c.doc, c.seq), c.label, score[t]))
		}
	}
	report(ctx).Added = strings.Join(lines, "\n")
	return cs, out
}

func labelAsked(label, query string) bool {
	if i := strings.IndexAny(label, "(0123456789,:"); i >= 0 {
		label = label[:i]
	}
	var w []string
	for _, x := range strings.Fields(label) {
		if f := normalization.Fold(strings.ToLower(x)); f == "tai" || f == "o" {
			break
		}
		w = append(w, x)
	}
	return len(w) >= 2 && normalization.ContainsPhrase(query, strings.Join(w, " "))
}

const commonMinDocs = 3

var romanValues = map[byte]int{'I': 1, 'V': 5, 'X': 10, 'L': 50, 'C': 100, 'D': 500, 'M': 1000}

func sectionRef(word, label string) string {
	switch {
	case label[0] >= '0' && label[0] <= '9':
		if label = strings.TrimLeft(label, "0"); label == "" {
			label = "0"
		}
	case strings.Trim(label, "IVXLCDM") == "":
		n := 0
		for i := range len(label) {
			if v := romanValues[label[i]]; i+1 < len(label) && v < romanValues[label[i+1]] {
				n -= v
			} else {
				n += v
			}
		}
		label = strconv.Itoa(n)
	default:
		label = strings.ToLower(label)
	}
	return strings.ToLower(normalization.NFC(word)) + " " + label
}

type lazySections struct {
	once     sync.Once
	prefixes map[*Document]map[string]int
	occurs   map[*Document]map[string]struct{}
	subs     map[*Document]map[string]struct{}
	items    map[*Document]map[string]map[string]struct{}
}

func (ix *MemoryIndex) sectionsOf() *lazySections {
	s := ix.sections
	s.once.Do(func() {
		s.prefixes, s.occurs = map[*Document]map[string]int{}, map[*Document]map[string]struct{}{}
		s.subs, s.items = map[*Document]map[string]struct{}{}, map[*Document]map[string]map[string]struct{}{}
		for _, d := range ix.docs {
			ps, oc, sub, its := map[string]int{}, map[string]struct{}{}, map[string]struct{}{}, map[string]map[string]struct{}{}
			cur := ""
			for _, l := range strings.Split(d.Body, "\n") {
				trimmed := strings.TrimSpace(l)
				if h := ragchunk.HeadingRe.FindStringSubmatch(trimmed); h != nil {
					cur = ""
					if ms := findNumberedRefs(h[2]); len(ms) > 0 && ms[0].start == 0 {
						cur = sectionRef(ms[0].word, ms[0].label)
						ps[strings.Fields(cur)[0]]++
					}
				} else if num, ok := parseItemNo(trimmed); ok && cur != "" {
					if its[cur] == nil {
						its[cur] = map[string]struct{}{}
					}
					its[cur][strings.Fields(sectionRef("x", num))[1]] = struct{}{}
				}
			}
			text := normalization.NFC(d.Title + "\n" + d.Body)
			for _, m := range findNumberedRefs(text) {
				oc[sectionRef(m.word, m.label)] = struct{}{}
			}
			for _, m := range findNumberedRanges(text) {
				a, _ := strconv.Atoi(m.lo)
				b, _ := strconv.Atoi(m.hi)
				for n := a; n <= b && b-a <= 500; n++ {
					oc[sectionRef(m.word, strconv.Itoa(n))] = struct{}{}
				}
			}
			for _, m := range findSubRefs(text) {
				if p := strings.Fields(sectionRef(m.w2, m.label))[0]; ps[p] > 0 {
					sub[strings.Fields(sectionRef(m.w1, m.n1))[0]+" "+p] = struct{}{}
				}
			}
			s.prefixes[d], s.occurs[d], s.subs[d], s.items[d] = ps, oc, sub, its
		}
	})
	return s
}

func (ix *MemoryIndex) missingSections(query string, vis map[*Document]struct{}) string {
	q := normalization.NFC(query)
	allCaps := strings.ToUpper(q) == q
	sec := ix.sectionsOf()
	var refs []string

	for _, m := range findSubRefs(q) {
		if allCaps && (q[m.labelStart] < '0' || q[m.labelStart] > '9') {
			continue
		}
		child, parent := sectionRef(m.w1, m.n1), sectionRef(m.w2, m.label)
		c, p := strings.Fields(child), strings.Fields(parent)[0]
		known, listed, has := false, false, false
		for d, sub := range sec.subs {
			if _, ok := vis[d]; ok {
				_, isSub := sub[c[0]+" "+p]
				_, hasItem := sec.items[d][parent][c[1]]
				known = known || isSub
				listed = listed || len(sec.items[d][parent]) > 0
				has = has || hasItem
			}
		}
		if known && listed && !has {
			refs = append(refs, child+" "+parent)
			q = q[:m.start] + strings.Repeat(" ", m.end-m.start) + q[m.end:]
		}
	}
	for _, m := range findNumberedRefs(q) {
		if allCaps && (m.label[0] < '0' || m.label[0] > '9') {
			continue
		}
		ref := sectionRef(m.word, m.label)
		p, n := strings.Fields(ref)[0], 0
		for d, ps := range sec.prefixes {
			if _, ok := vis[d]; ok {
				n += ps[p]
			}
		}
		if n < 2 {
			continue
		}
		for d, oc := range sec.occurs {
			if _, ok := vis[d]; ok {
				if _, found := oc[ref]; found {
					return ""
				}
			}
		}
		refs = append(refs, ref)
	}
	slices.Sort(refs)
	return strings.Join(slices.Compact(refs), ", ")
}

func widen(ctx context.Context, cs []*chunk, out []contracts.Evidence) []contracts.Evidence {
	if kq, ok := contracts.KnowledgeQueryFrom(ctx); !ok || !kq.WholeTables {
		return out
	}
	res, lines, at := make([]contracts.Evidence, 0, len(out)), []string{}, map[*wholeTable]int{}
	for i, c := range cs {
		t := c.whole
		j, seen := at[t]
		switch {
		case t == nil:
			res = append(res, out[i])
			continue
		case t.text == "":
			res = append(res, out[i])
			if !seen {
				lines = append(lines, fmt.Sprintf("bảng %s: %d hàng / %d ký tự, vượt trần %d hàng / %d ký tự — không mở rộng, giữ từng hàng đã chấm:",
					evidenceID(c.doc, t.seq), t.rows, t.runes, ragchunk.MaxTableRows, ragchunk.MaxTableRunes))
			}
		case !seen:
			e := out[i]
			e.ID, e.Text = evidenceID(c.doc, t.seq), t.text
			res = append(res, e)
			lines = append(lines, fmt.Sprintf("%s: mở rộng thành cả bảng (%d hàng, %d ký tự) từ đoạn đã chấm:", e.ID, t.rows, t.runes))
		}
		if !seen {
			j = len(lines) - 1
			at[t] = j
		}
		lines[j] += fmt.Sprintf(" #%d", c.seq)
	}
	report(ctx).Tables = strings.Join(lines, "\n")
	return res
}
