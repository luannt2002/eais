package chunk

import (
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/luannt2002/eais/data/normalization"
)

type Item struct {
	Seq, HSeq                int
	Text, Header, Path, Tail string
	Table                    bool
}

var (
	HeadingRe                   = regexp.MustCompile(`^(#{1,6})\s+(\S.*)$`)
	SyntheticPartitionHeadingRe = regexp.MustCompile(`—\s+\d+\.\.\d+\s+\(\d+/\d+\)$`)
)

var markerRes = []*regexp.Regexp{
	regexp.MustCompile(`^\d{1,3}[.)]\s`),
	regexp.MustCompile(`^[a-zđ]\)\s`),
	regexp.MustCompile(`^\([ivx]+\)\s`),
	regexp.MustCompile(`^[-*•–]\s`),
	regexp.MustCompile(`^\+\s`),
}

func markerRank(line string) int {
	for i, re := range markerRes {
		if re.MatchString(line) {
			return i + 1
		}
	}
	return 0
}

const (
	ChunkerVersion = "v2-coalesce240"
	MaxGroup       = 1000
	MaxTableRows   = 60
	MaxTableRunes  = 8000
)

func ParseBody(body string) []Item {
	lines := strings.Split(body, "\n")

	delimAfter := func(i int, h string) bool {
		if i >= len(lines) {
			return false
		}
		l := strings.TrimSpace(lines[i])
		return IsTableSeparator(l) && len(Cells(l)) == len(Cells(h))
	}
	var out []Item
	var stack []string
	path := ""
	join := func(s []string) string {
		return strings.Join(slices.DeleteFunc(slices.Clone(s), func(x string) bool { return x == "" }), " › ")
	}

	pend, pendOut, pendLevel, pendText, pendPath := -1, 0, 0, "", ""
	flush := func(level int) {
		if pend >= 0 && level <= pendLevel && !SyntheticPartitionHeadingRe.MatchString(pendText) && !slices.ContainsFunc(out[pendOut:], func(it Item) bool { return !it.Table }) {
			out = slices.Insert(out, pendOut, Item{Seq: pend, Text: pendText, Path: pendPath})
		}
	}
	for n := 0; n < len(lines); n++ {
		line := strings.TrimSpace(lines[n])
		if m := HeadingRe.FindStringSubmatch(line); m != nil {
			level := len(m[1])
			flush(level)
			for len(stack) < level-1 {
				stack = append(stack, "")
			}
			stack = append(stack[:level-1], strings.TrimSpace(m[2]))
			path = join(stack)
			pend, pendOut, pendLevel, pendText, pendPath = n, len(out), level, stack[level-1], join(stack[:level-1])
			continue
		}
		switch {
		case line == "" || isDecorativeRule(line) || (IsTableSeparator(line) && !delimAfter(n+1, line)):
			continue
		case !strings.HasPrefix(line, "|") || !delimAfter(n+1, line):
			if g, last := groupList(lines, n, line, path); g != nil {
				out, n = append(out, g...), last
				continue
			}
			out = append(out, Item{Seq: n, Text: line, Path: path})
			continue
		}
		var tbl []Item
		tbl, n = parseTable(lines, n, line, path, delimAfter)
		out = append(out, tbl...)
	}
	flush(0)
	attachTableLeadIns(lines, out)
	return coalesceTinyParagraphs(mergeOrphanHeadings(out))
}

func parseTable(lines []string, start int, header, path string, delimAfter func(int, string) bool) ([]Item, int) {
	var out []Item
	hseq, rows, n := start, 0, start+1
	for n+1 < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[n+1]), "|") {
		n++
		row := strings.TrimSpace(lines[n])
		if delimAfter(n+1, row) && longDelim(lines[n+1]) {
			if rows == 0 {
				out = append(out, Item{Seq: hseq, HSeq: hseq, Header: header, Path: path, Table: true})
			}
			header, hseq, rows = row, n, 0
			n++
			continue
		}
		out = append(out, Item{Seq: n, HSeq: hseq, Text: row, Header: header, Path: path, Table: true})
		rows++
	}
	if rows == 0 {
		out = append(out, Item{Seq: hseq, HSeq: hseq, Header: header, Path: path, Table: true})
	}
	return out, n
}

func attachTableLeadIns(lines []string, out []Item) {
	tableByHseq := make(map[int][]Item)
	for _, r := range out {
		if r.Table && r.Text != "" {
			tableByHseq[r.HSeq] = append(tableByHseq[r.HSeq], r)
		}
	}
	for i := range out {
		it := &out[i]
		if it.Table || strings.Contains(it.Text, "\n") || (!strings.HasSuffix(it.Text, ":") && !strings.HasSuffix(it.Text, "：")) {
			continue
		}
		h := it.Seq + 1
		for h < len(lines) && strings.TrimSpace(lines[h]) == "" {
			h++
		}
		rows := tableByHseq[h]
		if len(rows) == 0 {
			continue
		}
		var b strings.Builder
		b.WriteString("\n")
		b.WriteString(rows[0].Header)
		for _, r := range rows {
			b.WriteString("\n")
			b.WriteString(r.Text)
		}
		tail := b.String()
		if utf8.RuneCountInString(it.Text+tail) <= MaxGroup {
			it.Tail, it.HSeq = tail, h
		}
	}
}

func groupList(lines []string, n int, lead, path string) ([]Item, int) {
	if !strings.HasSuffix(lead, ":") && !strings.HasSuffix(lead, "：") {
		return nil, n
	}
	leadRank, rank := markerRank(lead), 0
	var kids []int
	for j := n + 1; j < len(lines); j++ {
		l := strings.TrimSpace(lines[j])
		if l == "" {
			continue
		}
		r := markerRank(l)
		if rank == 0 {
			if r <= leadRank {
				break
			}
			rank = r
		}
		if r < rank {
			break
		}
		kids = append(kids, j)
	}
	if len(kids) == 0 {
		return nil, n
	}
	type block struct {
		Seq  int
		Text string
	}
	var blocks []block
	for _, j := range kids {
		l := strings.TrimSpace(lines[j])
		if markerRank(l) == rank {
			blocks = append(blocks, block{j, l})
		} else {
			blocks[len(blocks)-1].Text += "\n" + l
		}
	}
	var out []Item
	seq, text := n, lead
	for _, b := range blocks {
		if text != lead && utf8.RuneCountInString(text)+1+utf8.RuneCountInString(b.Text) > MaxGroup {
			out = append(out, Item{Seq: seq, Text: text, Path: path})
			seq, text = b.Seq, lead
		}
		text += "\n" + b.Text
	}
	return append(out, Item{Seq: seq, Text: text, Path: path}), kids[len(kids)-1]
}

func longDelim(line string) bool {
	for _, c := range Cells(line) {
		if len(strings.Trim(c, ":")) < 3 {
			return false
		}
	}
	return true
}

func Cells(row string) []string {
	row = strings.TrimPrefix(strings.TrimSpace(row), "|")
	if strings.HasSuffix(row, "|") && !strings.HasSuffix(row, "\\|") {
		row = row[:len(row)-1]
	}
	var out []string
	var b strings.Builder
	for i := 0; i < len(row); i++ {
		switch {
		case row[i] == '\\' && i+1 < len(row) && row[i+1] == '|':
			b.WriteByte('|')
			i++
		case row[i] == '|':
			out = append(out, strings.TrimSpace(b.String()))
			b.Reset()
		default:
			b.WriteByte(row[i])
		}
	}
	return append(out, strings.TrimSpace(b.String()))
}

func ColumnName(c string) string { return strings.Join(strings.Fields(normalization.NFC(c)), " ") }

func IsTableSeparator(line string) bool {
	if !strings.HasPrefix(line, "|") {
		return false
	}
	for _, c := range Cells(line) {
		c = strings.TrimSuffix(strings.TrimPrefix(c, ":"), ":")
		if c == "" || strings.Trim(c, "-") != "" {
			return false
		}
	}
	return true
}
