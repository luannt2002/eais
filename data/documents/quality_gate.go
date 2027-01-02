package documents

import (
	"fmt"
	"slices"
	"strings"
)

func KeepPublished(docs, prev []Document) {
	type docVerKey struct {
		id  string
		ver int
	}
	prevApproved := make(map[docVerKey]Document, len(prev))
	for _, d := range prev {
		if d.Status == "" || d.Status == StatusApproved {
			prevApproved[docVerKey{id: d.ID, ver: d.Version}] = d
		}
	}
	for i := range docs {
		if docs[i].Hold == "" {
			continue
		}
		if old, ok := prevApproved[docVerKey{id: docs[i].ID, ver: docs[i].Version}]; ok &&
			strings.TrimSpace(old.Body) == strings.TrimSpace(docs[i].Body) {
			docs[i].Hold = ""
			docs[i].Status = StatusApproved
		}
	}
}

func applyTableQualityGates(docs []Document) {
	byID := make(map[string][]int)
	for i := range docs {
		if docs[i].Status == StatusApproved {
			if hasEmptyMarkdownTableCell(docs[i].Body) {
				docs[i].Hold = "bảng có ô rỗng"
				docs[i].Status = StatusNeedsReview
			} else if hasMalformedMarkdownTable(docs[i].Body) {
				docs[i].Hold = "bảng thiếu dòng phân cách tiêu đề"
				docs[i].Status = StatusNeedsReview
			}
		}
		if docs[i].Version > 0 {
			byID[docs[i].ID] = append(byID[docs[i].ID], i)
		}
	}
	for _, idxs := range byID {
		if len(idxs) < 2 {
			continue
		}
		slices.SortFunc(idxs, func(a, b int) int {
			return docs[a].Version - docs[b].Version
		})
		for k := 1; k < len(idxs); k++ {
			cur := &docs[idxs[k]]
			if cur.Status != StatusApproved || cur.Hold != "" {
				continue
			}
			prevCols := markdownTableHeaders(docs[idxs[k-1]].Body)
			curCols := markdownTableHeaders(cur.Body)
			if len(prevCols) == 0 || len(curCols) == 0 {
				continue
			}
			var missing []string
			for _, col := range prevCols {
				if !slices.Contains(curCols, col) && !slices.Contains(cur.RemovedColumns, col) {
					missing = append(missing, col)
				}
			}
			if len(missing) > 0 {
				cur.Hold = fmt.Sprintf("bảng mất cột so với v%d: %s", docs[idxs[k-1]].Version, strings.Join(missing, ", "))
				cur.Status = StatusNeedsReview
			}
		}
	}
}

func isPipeRow(line string) bool {
	t := strings.TrimSpace(line)
	return strings.HasPrefix(t, "|") && strings.HasSuffix(t, "|") && strings.Count(t, "|") >= 3
}

func isSeparatorRow(line string) bool {
	if !isPipeRow(line) {
		return false
	}
	t := strings.TrimSpace(line)
	cells := strings.Split(t[1:len(t)-1], "|")
	for _, c := range cells {
		s := strings.TrimSpace(c)
		if s == "" || strings.Trim(s, "-:") != "" {
			return false
		}
	}
	return len(cells) >= 2
}

func hasMalformedMarkdownTable(body string) bool {
	lines := strings.Split(body, "\n")
	for i := 0; i < len(lines); i++ {
		if !isPipeRow(lines[i]) {
			continue
		}
		end := i
		hasSep := false
		for end < len(lines) && isPipeRow(lines[end]) {
			if isSeparatorRow(lines[end]) {
				hasSep = true
			}
			end++
		}
		if end-i >= 2 && !hasSep {
			return true
		}
		i = end - 1
	}
	return false
}

func markdownTableHeaders(body string) []string {
	lines := strings.Split(body, "\n")
	for i := 0; i+1 < len(lines); i++ {
		if !isPipeRow(lines[i]) || !isSeparatorRow(lines[i+1]) {
			continue
		}
		hdr := strings.TrimSpace(lines[i])
		raw := strings.Split(hdr[1:len(hdr)-1], "|")
		out := make([]string, 0, len(raw))
		for _, c := range raw {
			if t := strings.TrimSpace(c); t != "" {
				out = append(out, t)
			}
		}
		return out
	}
	return nil
}
