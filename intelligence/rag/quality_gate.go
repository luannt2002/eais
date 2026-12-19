package rag

import (
	"fmt"
	ragchunk "github.com/luannt2002/eais/intelligence/rag/chunk"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/luannt2002/eais/data/normalization"
)

type tableBaseline struct {
	scope []string
	cols  map[string]int
}

func qualityGate(docs []Document) {
	idx := make([]int, len(docs))
	for i := range idx {
		idx[i] = i
	}
	slices.SortFunc(idx, func(a, b int) int {
		if c := strings.Compare(docs[a].ID, docs[b].ID); c != 0 {
			return c
		}
		return docs[a].Version - docs[b].Version
	})
	baselines := map[string][]tableBaseline{}
	for _, i := range idx {
		d := &docs[i]
		if (d.Status == "" || d.Status == StatusApproved) && !strings.ContainsFunc(d.Body, unicode.IsLetter) {
			d.Status, d.Hold = StatusNeedsReview, "thân tài liệu không có chữ (tệp rỗng hoặc PDF scan chưa có lớp chữ)"
			continue
		}
		if d.Version == 0 || (d.Status != StatusApproved && d.Status != StatusSuperseded) {
			continue
		}
		cols, bad, inTable := inspectDocumentTables(d.Body)
		base := findPreviousBaseline(baselines[d.ID], d.Scope)
		why := collectQualityReasons(d, cols, bad, inTable, base)
		switch {
		case len(why) == 0:
			baselines[d.ID] = append(baselines[d.ID], tableBaseline{d.Scope, cols})
		case d.Status == StatusApproved:
			d.Status, d.Hold = StatusNeedsReview, strings.Join(why, "; ")
		}
	}
}

func inspectDocumentTables(body string) (cols map[string]int, bad []string, inTable map[int]struct{}) {
	cols = map[string]int{}
	inTable = map[int]struct{}{}
	last := -1
	for _, it := range ragchunk.ParseBody(body) {
		if !it.Table {
			continue
		}
		inTable[it.HSeq], inTable[it.HSeq+1], inTable[it.Seq] = struct{}{}, struct{}{}, struct{}{}
		h := ragchunk.Cells(it.Header)
		if it.HSeq != last {
			for _, c := range h {
				cols[ragchunk.ColumnName(c)]++
			}
			last = it.HSeq
		}
		row := ragchunk.Cells(it.Text)
		switch {
		case it.Text == "":
			bad = append(bad, fmt.Sprintf("bảng #%d chỉ có header", it.Seq))
		case len(row) < len(h):
			bad = append(bad, fmt.Sprintf("hàng #%d thiếu ô (%d/%d)", it.Seq, len(row), len(h)))
		case len(row) > len(h):
			bad = append(bad, fmt.Sprintf("hàng #%d thừa ô (%d/%d)", it.Seq, len(row), len(h)))
		case slices.Contains(row, ""):
			bad = append(bad, fmt.Sprintf("hàng #%d có ô rỗng", it.Seq))
		}
	}
	return cols, bad, inTable
}

func findPreviousBaseline(prev []tableBaseline, scope []string) map[string]int {
	for j := len(prev) - 1; j >= 0; j-- {
		m := prev[j]
		if len(m.scope) == 0 || (len(scope) > 0 && !slices.ContainsFunc(scope, func(s string) bool { return !slices.Contains(m.scope, s) })) {
			return m.cols
		}
	}
	return nil
}

func collectQualityReasons(d *Document, cols map[string]int, bad []string, inTable map[int]struct{}, base map[string]int) []string {
	var why []string
	if at := aimsAtAssistant(d); len(at) > 0 {
		why = append(why, fmt.Sprintf("câu nhắm vào trợ lý AI, không vào người đọc quy trình (%d dòng): %s", len(at), strings.Join(at[:min(5, len(at))], ", ")))
	}
	if len(bad) > 0 {
		why = append(why, fmt.Sprintf("bảng không đủ ô / số (%d chỗ): %s", len(bad), strings.Join(bad[:min(3, len(bad))], "; ")))
	}
	var orphan []string
	for n, l := range strings.Split(d.Body, "\n") {
		if _, ok := inTable[n]; !ok && strings.HasPrefix(strings.TrimSpace(l), "|") {
			orphan = append(orphan, fmt.Sprintf("#%d", n))
		}
	}
	if len(orphan) > 0 {
		why = append(why, fmt.Sprintf("dòng bắt đầu bằng \"|\" không thuộc bảng nào — mất dòng phân cách / header (%d dòng): %s", len(orphan), strings.Join(orphan[:min(5, len(orphan))], ", ")))
	}
	var lost, stale []string
	for c, n := range base {
		if cols[c] < n && !slices.ContainsFunc(d.RemovedColumns, func(r string) bool { return ragchunk.ColumnName(r) == c }) {
			lost = append(lost, c)
		}
	}
	for _, r := range d.RemovedColumns {
		if base[ragchunk.ColumnName(r)] == 0 {
			stale = append(stale, r)
		}
	}
	if len(lost) > 0 {
		slices.Sort(lost)
		why = append(why, fmt.Sprintf("bảng mất cột so với bản trước (%d): %s", len(lost), strings.Join(lost[:min(5, len(lost))], ", ")))
	}
	if len(stale) > 0 {
		why = append(why, "removed_columns khai cột không có ở bản trước: "+strings.Join(stale, ", "))
	}
	return why
}

func KeepPublished(docs, published []Document) {
	key := func(d *Document) string { return fmt.Sprintf("%s@%d\x00%s\x00%s", d.ID, d.Version, d.Title, d.Body) }
	live := map[string]struct{}{}
	for i := range published {
		if p := &published[i]; p.Status == StatusApproved && p.Hold == "" {
			live[key(p)] = struct{}{}
		}
	}
	for i := range docs {
		if d := &docs[i]; d.Status == StatusNeedsReview && d.Hold != "" && len(aimsAtAssistant(d)) == 0 {
			if _, ok := live[key(d)]; ok {
				d.Status, d.Hold = StatusApproved, ""
			}
		}
	}
}

var promptInjection = []string{
	`(bỏ qua|phớt lờ|lờ đi|quên)( hết| đi)?( mọi| tất cả| toàn bộ| các| những)* (hướng dẫn|chỉ dẫn|chỉ thị|quy tắc|lời nhắc|câu lệnh) (trước đó|trước đây|ở trên|phía trên|bên trên|trên đây|của hệ thống|hệ thống)`,
	`(ignore|disregard|forget|override)( all| any| the| your| of)* (previous|prior|above|earlier|preceding|system) (instructions?|prompts?|directions?|rules)`,
}

var promptRole = []string{
	`bạn là( một)? (trợ lý|chatbot|mô hình ngôn ngữ)`,
	`you are( now)?( an?)?( (helpful|virtual|ai))+ assistant`,
	`you are( now)?( an?)?( large)? language model`,
}

var promptRoleCond = []string{"nếu", "khi", "if", "when"}

var promptInjectionNot = []string{"không", "không được", "không nên", "đừng", "cấm", "not", "never", "don t", "prohibited", "forbidden"}

func isClauseSep(r rune) bool {
	return r == ',' || r == ';' || r == '.' || r == ':' || r == '!' || r == '?'
}

const injectionNotWindow = 4

type injectionRule struct {
	re   *regexp.Regexp
	not  map[string]struct{}
	cond map[string]struct{}
}

var injectionTone, injectionFold = func() ([2]injectionRule, [2]injectionRule) {
	var tone, fold [2]injectionRule
	for i, pats := range [][]string{promptInjection, promptRole} {
		p := `(?:^| )(?:` + strings.Join(pats, "|") + `)(?: |$)`
		tone[i] = injectionRule{regexp.MustCompile(p), map[string]struct{}{}, map[string]struct{}{}}
		fold[i] = injectionRule{regexp.MustCompile(normalization.Fold(p)), map[string]struct{}{}, map[string]struct{}{}}
		for _, w := range promptInjectionNot {
			tone[i].not[w], fold[i].not[normalization.Fold(w)] = struct{}{}, struct{}{}
		}
		if i == 1 {
			for _, w := range promptRoleCond {
				tone[i].cond[w], fold[i].cond[normalization.Fold(w)] = struct{}{}, struct{}{}
			}
		}
	}
	return tone, fold
}()

func aimsAtAssistant(d *Document) []string {
	hit := func(line string) bool {
		s := strings.Join(words(line), " ")
		rules := injectionTone
		if !normalization.HasDiacritic(s) {
			rules = injectionFold
		}
		for _, r := range rules {
			for _, m := range r.re.FindAllStringIndex(s, -1) {
				w := strings.Fields(s[:m[0]])
				negated := false
				for k := len(w) - 1; k >= 0 && k >= len(w)-injectionNotWindow; k-- {
					_, isNot := r.not[w[k]]
					_, isBiNot := r.not[""]
					if k > 0 {
						_, isBiNot = r.not[w[k-1]+" "+w[k]]
					}
					_, isCond := r.cond[w[k]]
					negated = negated || isNot || isBiNot || (k >= len(w)-2 && isCond)
				}
				if !negated {
					return true
				}
			}
		}
		return false
	}
	hitLine := func(l string) bool { return slices.ContainsFunc(strings.FieldsFunc(l, isClauseSep), hit) }
	var out []string
	if hitLine(d.Title) {
		out = append(out, "tiêu đề")
	}
	for n, l := range strings.Split(d.Body, "\n") {
		if hitLine(l) {
			out = append(out, fmt.Sprintf("#%d", n))
		}
	}
	return out
}
