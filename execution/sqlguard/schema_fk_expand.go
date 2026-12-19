package sqlguard

import (
	"strings"
	"time"
)

var (
	explicitOpPhrases = []string{
		"left join", "inner join", "group by", "ilike", "like ", "is null", "deleted =", "deleted=",
		"order by", "limit ", "=", "chua '", `chua "`, "ban ghi",
	}
	implicitTimeSkipPhrases = []string{
		"chua '", `chua "`, "ilike", "like ", "id =", "id=", "left join", "chua co ban ghi",
		"moi nhat", "gan nhat", "cuoi cung", "dau tien",
	}
)

func hasImplicitTimeSkip(q string) bool {
	return hasAnyPhrase(foldVietnameseASCII(q), implicitTimeSkipPhrases)
}

func resolveTurnTimeRange(cur, prevTimeText string, prevCleared bool, now time.Time) (DateRange, bool, bool) {
	lowCur := strings.ToLower(cur)
	if strings.Contains(lowCur, "now()") || strings.Contains(lowCur, "current_date") || strings.Contains(lowCur, "interval ") {
		return DateRange{}, false, false
	}
	dr, hasDate := ResolveDateRange(cur, now)
	if hasNoTimeFilterIntent(cur) {
		return DateRange{}, false, true
	}
	if !hasDate && !prevCleared && strings.TrimSpace(prevTimeText) != "" {
		dr, hasDate = ResolveDateRange(prevTimeText, now)
	}
	return dr, hasDate, prevCleared && !hasDate
}

func hasExplicitQueryScope(q, cur string, snap SchemaSnapshot) bool {
	if !hasAnyPhrase(foldVietnameseASCII(cur), explicitOpPhrases) {
		return false
	}
	lowQ, lowCur := strings.ToLower(q), strings.ToLower(cur)
	for _, t := range snap.Tables {
		if name := strings.ToLower(strings.TrimSpace(t.Name)); name != "" && (containsWholeIdent(lowCur, name) || containsWholeIdent(lowQ, name)) {
			return true
		}
	}
	return false
}

func expandFKPathForMissingAttrs(snap SchemaSnapshot, startTable, lowQ string) []string {
	colsByTable := make(map[string]map[string]struct{}, len(snap.Tables))
	for _, t := range snap.Tables {
		m := make(map[string]struct{}, len(t.Columns))
		for _, c := range t.Columns {
			m[strings.ToLower(c.Name)] = struct{}{}
		}
		colsByTable[strings.ToLower(t.Name)] = m
	}
	startLow := strings.ToLower(startTable)
	startCols := colsByTable[startLow]
	var needed []string
	for _, t := range snap.Tables {
		tLow := strings.ToLower(t.Name)
		if tLow == startLow {
			continue
		}
		for c := range colsByTable[tLow] {
			if _, inStart := startCols[c]; !inStart && len(c) >= 4 && containsWholeIdent(lowQ, c) {
				needed = append(needed, tLow)
				break
			}
		}
	}
	if len(needed) == 0 {
		return []string{startTable}
	}
	adj := make(map[string][]string)
	for _, r := range snap.Relationships {
		f, to := strings.ToLower(r.FromTable), strings.ToLower(r.ToTable)
		adj[f] = append(adj[f], to)
		adj[to] = append(adj[to], f)
	}
	keep := map[string]struct{}{startLow: {}}
	for _, target := range needed {
		prev, vis, queue := map[string]string{}, map[string]struct{}{startLow: {}}, []string{startLow}
		for len(queue) > 0 {
			cur := queue[0]
			queue = queue[1:]
			if cur == target {
				for p := cur; p != ""; p = prev[p] {
					keep[p] = struct{}{}
				}
				break
			}
			for _, nb := range adj[cur] {
				if _, seen := vis[nb]; !seen {
					vis[nb] = struct{}{}
					prev[nb] = cur
					queue = append(queue, nb)
				}
			}
		}
	}
	out := make([]string, 0, len(keep))
	for k := range keep {
		out = append(out, k)
	}
	return out
}
