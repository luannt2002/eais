package parse

import (
	"fmt"
	"strings"
)

func collapseTwoRowHeader(rows [][]string) [][]string {
	if len(rows) < 2 {
		return rows
	}
	r0, r1 := rows[0], rows[1]
	if len(r0) != len(r1) {
		return rows
	}
	r0Filled, r1FillsEmpty, r1Overlaps := 0, 0, 0
	for i := range r0 {
		a := strings.TrimSpace(r0[i])
		b := strings.TrimSpace(r1[i])
		if a != "" {
			r0Filled++
		}
		if a == "" && b != "" {
			r1FillsEmpty++
		}
		if a != "" && b != "" {
			r1Overlaps++
		}
	}
	if r0Filled >= 2 && r1FillsEmpty >= 2 && r1Overlaps == 0 {
		merged := make([]string, len(r0))
		for i := range r0 {
			if a := strings.TrimSpace(r0[i]); a != "" {
				merged[i] = a
			} else {
				merged[i] = strings.TrimSpace(r1[i])
			}
		}
		out := make([][]string, 0, len(rows)-1)
		out = append(out, merged)
		out = append(out, rows[2:]...)
		return out
	}
	return rows
}

func renderMultiTableCSV(title string, rows [][]string, maxRows, maxWords int) string {
	rows = collapseTwoRowHeader(rows)
	normalizeHeader := func(r []string) []string {
		out := make([]string, len(r))
		for i, h := range r {
			if strings.TrimSpace(h) == "" {
				out[i] = fmt.Sprintf("Col%d", i+1)
			} else {
				out[i] = h
			}
		}
		return out
	}

	var sections []string
	curSection := ""
	curHeader := normalizeHeader(rows[0])
	var curBody [][]string

	flush := func() {
		if len(curBody) == 0 {
			return
		}
		secTitle := title
		if curSection != "" {
			secTitle = curSection
		}
		sections = append(sections, renderSectionTable(secTitle, curSection != "", curHeader, curBody, maxRows, maxWords))
		curBody = nil
	}

	for i := 1; i < len(rows); i++ {
		row := rows[i]
		if banner := singleNonEmptyCell(row); banner != "" {
			if isOrphanContinuation(banner) && len(curBody) > 0 {
				appendToLastRow(curBody[len(curBody)-1], banner)
				continue
			}
			if isSectionBanner(banner, i+1 < len(rows) && isSubTableHeader(rows[i+1])) {
				flush()
				curSection = banner
				continue
			}
			if len(curBody) > 0 {
				appendToLastRow(curBody[len(curBody)-1], banner)
				continue
			}
		}
		if isSubTableHeader(row) && len(curBody) > 0 {
			flush()
			curHeader = normalizeHeader(row)
			continue
		}
		curBody = append(curBody, row)
	}
	flush()
	if len(sections) == 0 {
		return PartitionMarkdownTable(title, curHeader, rows[1:], maxRows, maxWords)
	}
	if len(sections) == 1 && curSection == "" {
		return sections[0]
	}
	return "# " + title + "\n\n" + strings.Join(sections, "\n\n")
}

func renderSectionTable(sectionTitle string, isSubSection bool, header []string, data [][]string, maxRows, maxWords int) string {
	if !isSubSection {
		return PartitionMarkdownTable(sectionTitle, header, data, maxRows, maxWords)
	}
	batches := buildTableBatches(data, maxRows, maxWords)
	sep := strings.Repeat("|---", len(header)) + "|"
	hdr := "| " + strings.Join(header, " | ") + " |"
	var b strings.Builder
	b.WriteString("## " + sectionTitle + "\n")
	if len(batches) <= 1 {
		b.WriteString(hdr + "\n" + sep + "\n")
		for _, row := range data {
			b.WriteString("| " + strings.Join(row, " | ") + " |\n")
		}
		return b.String()
	}
	for i, bt := range batches {
		end := bt.start + len(bt.rows) - 1
		fmt.Fprintf(&b, "\n### %s — %d..%d (%d/%d)\n", sectionTitle, bt.start, end, i+1, len(batches))
		b.WriteString(hdr + "\n" + sep + "\n")
		for _, row := range bt.rows {
			b.WriteString("| " + strings.Join(row, " | ") + " |\n")
		}
	}
	return b.String()
}

func singleNonEmptyCell(row []string) string {
	found := ""
	for _, c := range row {
		if t := strings.TrimSpace(c); t != "" {
			if found != "" {
				return ""
			}
			found = t
		}
	}
	return found
}

func isOrphanContinuation(s string) bool {
	return strings.HasPrefix(s, "-") || strings.HasPrefix(s, "•") || strings.HasPrefix(s, "*") || strings.HasPrefix(s, "+")
}

func isSectionBanner(s string, followedByHeader bool) bool {
	if followedByHeader {
		return true
	}
	low := strings.ToLower(s)
	return strings.HasPrefix(low, "bước ") || strings.HasPrefix(low, "buoc ") ||
		strings.HasPrefix(low, "chương ") || strings.HasPrefix(low, "phần ") ||
		strings.HasPrefix(low, "i/") || strings.HasPrefix(low, "ii/") || strings.HasPrefix(low, "iii/") || strings.HasPrefix(low, "iv/") ||
		strings.HasPrefix(low, "bảng giá") || strings.HasPrefix(low, "bang gia")
}

func isSubTableHeader(row []string) bool {
	nonEmpty := 0
	first := ""
	for _, c := range row {
		if t := strings.TrimSpace(c); t != "" {
			if first == "" {
				first = strings.ToLower(t)
			}
			nonEmpty++
		}
	}
	if nonEmpty < 3 {
		return false
	}
	return first == "stt" || first == "no" || first == "no." || first == "mã" || first == "ma"
}

func appendToLastRow(row []string, note string) {
	for i := len(row) - 1; i >= 0; i-- {
		if strings.TrimSpace(row[i]) != "" {
			row[i] = row[i] + " ; " + note
			return
		}
	}
	if len(row) > 0 {
		row[0] = note
	}
}
