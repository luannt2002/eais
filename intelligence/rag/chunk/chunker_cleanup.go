package chunk

import (
	"strings"
	"unicode/utf8"
)

const minParagraphRunes = 240

func coalesceTinyParagraphs(in []Item) []Item {
	if len(in) <= 10 {
		return in
	}
	out := make([]Item, 0, len(in))
	for i := 0; i < len(in); i++ {
		cur := in[i]
		if cur.Table || cur.Tail != "" || utf8.RuneCountInString(cur.Text) >= minParagraphRunes {
			out = append(out, cur)
			continue
		}
		if i+1 < len(in) && !in[i+1].Table && in[i+1].Tail == "" && in[i+1].Path == cur.Path &&
			utf8.RuneCountInString(cur.Text)+1+utf8.RuneCountInString(in[i+1].Text) <= MaxGroup {
			in[i+1].Text = cur.Text + "\n" + in[i+1].Text
			in[i+1].Seq = cur.Seq
			continue
		}
		if len(out) > 0 && !out[len(out)-1].Table && out[len(out)-1].Tail == "" && out[len(out)-1].Path == cur.Path &&
			utf8.RuneCountInString(out[len(out)-1].Text)+1+utf8.RuneCountInString(cur.Text) <= MaxGroup {
			out[len(out)-1].Text += "\n" + cur.Text
			continue
		}
		out = append(out, cur)
	}
	return out
}

func isDecorativeRule(line string) bool {
	if utf8.RuneCountInString(line) < 3 {
		return false
	}
	for _, r := range line {
		if !strings.ContainsRune("_-=*─━—–.… ", r) {
			return false
		}
	}
	return strings.TrimSpace(line) != ""
}

func isOrphanHeading(it Item) bool {
	if it.Table || it.Tail != "" || strings.Contains(it.Text, "\n") {
		return false
	}
	t := strings.TrimSpace(it.Text)
	if strings.HasPrefix(t, "|") {
		return false
	}
	n := utf8.RuneCountInString(t)
	if n == 0 || n >= 45 {
		return false
	}
	last, _ := utf8.DecodeLastRuneInString(t)
	return !strings.ContainsRune(".?!;:", last)
}

func mergeOrphanHeadings(in []Item) []Item {
	if len(in) < 2 {
		return in
	}
	out := make([]Item, 0, len(in))
	for i := 0; i < len(in); i++ {
		if !isOrphanHeading(in[i]) {
			out = append(out, in[i])
			continue
		}
		j := i
		var prefix strings.Builder
		prefix.WriteString(in[i].Text)
		for j+1 < len(in) && isOrphanHeading(in[j+1]) && in[j+1].Path == in[i].Path &&
			utf8.RuneCountInString(prefix.String())+1+utf8.RuneCountInString(in[j+1].Text) <= MaxGroup {
			j++
			prefix.WriteByte('\n')
			prefix.WriteString(in[j].Text)
		}
		if j+1 < len(in) && !in[j+1].Table && in[j+1].Path == in[i].Path &&
			utf8.RuneCountInString(prefix.String())+1+utf8.RuneCountInString(in[j+1].Text) <= MaxGroup {
			merged := in[j+1]
			merged.Seq = in[i].Seq
			merged.Text = prefix.String() + "\n" + merged.Text
			out = append(out, merged)
			i = j + 1
			continue
		}
		if len(in) > 10 && j > i {
			coalesced := in[i]
			coalesced.Text = prefix.String()
			out = append(out, coalesced)
			i = j
			continue
		}
		if len(in) > 10 && len(out) > 0 && !out[len(out)-1].Table && out[len(out)-1].Path == in[i].Path &&
			utf8.RuneCountInString(in[i].Text) < 35 &&
			utf8.RuneCountInString(out[len(out)-1].Text)+1+utf8.RuneCountInString(in[i].Text) <= MaxGroup {
			out[len(out)-1].Text += "\n" + in[i].Text
			continue
		}
		for k := i; k <= j; k++ {
			out = append(out, in[k])
		}
		i = j
	}
	return out
}
