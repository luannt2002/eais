package sqlguard

import (
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

var (
	isoDateRE = regexp.MustCompile(`\b(\d{4}-\d{2}-\d{2})\b`)
	relDaysRE = regexp.MustCompile(`(?i)\b(\d{1,3})\s*(?:ngày|ngay|days?|d)\b`)
	defaultTZ = loadDefaultLocation()
)

func isASCIIIdent(s string) bool {
	if len(s) == 0 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		letter := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c == '_'
		digit := c >= '0' && c <= '9'
		if i == 0 && !letter {
			return false
		}
		if !letter && !digit {
			return false
		}
	}
	return true
}

func loadDefaultLocation() *time.Location {
	if loc, err := time.LoadLocation("Asia/Ho_Chi_Minh"); err == nil {
		return loc
	}
	return time.FixedZone("ICT", 7*3600)
}

type DateRange struct {
	Label string `json:"label"`
	From  string `json:"from"`
	To    string `json:"to"`
}

func ResolveDateRange(text string, now time.Time) (DateRange, bool) {
	loc := defaultTZ
	t := now.In(loc)
	dayStart := func(d time.Time) time.Time {
		return time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, loc)
	}
	dayEnd := func(d time.Time) time.Time {
		return time.Date(d.Year(), d.Month(), d.Day(), 23, 59, 59, 0, loc)
	}
	fmtTS := func(x time.Time) string { return x.Format("2006-01-02 15:04:05-07:00") }

	if dates := isoDateRE.FindAllString(text, 2); len(dates) == 2 {
		d1, e1 := time.ParseInLocation("2006-01-02", dates[0], loc)
		d2, e2 := time.ParseInLocation("2006-01-02", dates[1], loc)
		if e1 == nil && e2 == nil {
			if d2.Before(d1) {
				d1, d2 = d2, d1
			}
			return DateRange{
				Label: dates[0] + " .. " + dates[1],
				From:  fmtTS(dayStart(d1)),
				To:    fmtTS(dayEnd(d2)),
			}, true
		}
	}

	low := strings.ToLower(strings.TrimSpace(text))
	low = teencodeDateReplacer.Replace(low)
	if m := relDaysRE.FindStringSubmatch(low); len(m) == 2 {
		if n, err := strconv.Atoi(m[1]); err == nil && n > 0 && n <= 366 {
			from := dayStart(t.AddDate(0, 0, -n))
			return DateRange{Label: fmt.Sprintf("%d ngày gần nhất", n), From: fmtTS(from), To: fmtTS(dayEnd(t))}, true
		}
	}
	switch {
	case strings.Contains(low, "tháng trước") || strings.Contains(low, "thang truoc") || strings.Contains(low, "last month"):
		firstThis := time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, loc)
		firstPrev := firstThis.AddDate(0, -1, 0)
		lastPrev := firstThis.AddDate(0, 0, -1)
		return DateRange{Label: "tháng trước", From: fmtTS(firstPrev), To: fmtTS(dayEnd(lastPrev))}, true
	case strings.Contains(low, "tháng này") || strings.Contains(low, "thang nay") || strings.Contains(low, "this month"):
		first := time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, loc)
		return DateRange{Label: "tháng này", From: fmtTS(first), To: fmtTS(dayEnd(t))}, true
	case strings.Contains(low, "quý này") || strings.Contains(low, "quy nay") || strings.Contains(low, "this quarter"):
		qMonth := ((int(t.Month())-1)/3)*3 + 1
		first := time.Date(t.Year(), time.Month(qMonth), 1, 0, 0, 0, 0, loc)
		return DateRange{Label: "quý này", From: fmtTS(first), To: fmtTS(dayEnd(t))}, true
	case strings.Contains(low, "tuần này") || strings.Contains(low, "tuan nay") || strings.Contains(low, "this week"):
		offset := (int(t.Weekday()) + 6) % 7
		first := dayStart(t.AddDate(0, 0, -offset))
		return DateRange{Label: "tuần này", From: fmtTS(first), To: fmtTS(dayEnd(t))}, true
	case strings.Contains(low, "hôm qua") || strings.Contains(low, "hom qua") || strings.Contains(low, "yesterday"):
		y := t.AddDate(0, 0, -1)
		return DateRange{Label: "hôm qua", From: fmtTS(dayStart(y)), To: fmtTS(dayEnd(y))}, true
	case strings.Contains(low, "hôm nay") || strings.Contains(low, "hom nay") || strings.Contains(low, "today"):
		return DateRange{Label: "hôm nay", From: fmtTS(dayStart(t)), To: fmtTS(dayEnd(t))}, true
	}
	return DateRange{}, false
}

func SelectRelevantTables(snap SchemaSnapshot, question string, maxTables int) SchemaSnapshot {
	if maxTables <= 0 {
		maxTables = 8
	}
	if len(snap.Tables) <= 1 {
		return snap
	}
	lowQ := strings.ToLower(question)
	var exactMatches []string
	for _, tbl := range snap.Tables {
		if name := strings.ToLower(strings.TrimSpace(tbl.Name)); name != "" && containsWholeIdent(lowQ, name) {
			exactMatches = append(exactMatches, tbl.Name)
		}
	}
	if len(exactMatches) == 1 {
		return FilterSchema(snap, expandFKPathForMissingAttrs(snap, exactMatches[0], lowQ))
	}
	if len(exactMatches) >= 2 {
		keep := make(map[string]struct{}, len(exactMatches)+2)
		for _, name := range exactMatches {
			keep[strings.ToLower(name)] = struct{}{}
			for _, exp := range expandFKPathForMissingAttrs(snap, name, lowQ) {
				keep[strings.ToLower(exp)] = struct{}{}
			}
		}
		for _, rel := range snap.Relationships {
			f, t := strings.ToLower(rel.FromTable), strings.ToLower(rel.ToTable)
			if _, okF := keep[f]; okF {
				keep[t] = struct{}{}
			}
		}
		names := make([]string, 0, len(keep))
		for k := range keep {
			names = append(names, k)
		}
		slices.Sort(names)
		return FilterSchema(snap, names)
	}
	tokens := tokenizeQuestion(question)
	type scoredTable struct {
		tbl   TableSchema
		score int
	}
	scored := make([]scoredTable, 0, len(snap.Tables))
	for _, tbl := range snap.Tables {
		s := 0
		blob := strings.ToLower(tbl.Name + " " + tbl.Description)
		for _, col := range tbl.Columns {
			blob += " " + strings.ToLower(col.Name+" "+col.Description)
		}
		for _, tok := range tokens {
			if strings.Contains(blob, tok) {
				s += 2
			}
			if strings.Contains(strings.ToLower(tbl.Name), tok) {
				s += 4
			}
		}
		scored = append(scored, scoredTable{tbl: tbl, score: s})
	}
	sort.SliceStable(scored, func(i, j int) bool {
		if scored[i].score != scored[j].score {
			return scored[i].score > scored[j].score
		}
		return scored[i].tbl.Name < scored[j].tbl.Name
	})

	if len(snap.Tables) <= maxTables {
		if scored[0].score == 0 {
			return snap
		}
		minScore := max(4, scored[0].score/2)
		keep := make(map[string]struct{}, len(scored))
		for _, st := range scored {
			if st.score >= minScore {
				keep[strings.ToLower(st.tbl.Name)] = struct{}{}
			}
		}
		if len(keep) == 0 {
			keep[strings.ToLower(scored[0].tbl.Name)] = struct{}{}
		}
		if len(keep) > 1 && len(scored) > 1 && scored[0].score < 2*scored[1].score {
			for _, rel := range snap.Relationships {
				f := strings.ToLower(rel.FromTable)
				t := strings.ToLower(rel.ToTable)
				if _, ok := keep[f]; ok {
					keep[t] = struct{}{}
				} else if _, ok := keep[t]; ok {
					keep[f] = struct{}{}
				}
			}
		}
		names := make([]string, 0, len(keep))
		for k := range keep {
			names = append(names, k)
		}
		slices.Sort(names)
		return FilterSchema(snap, names)
	}

	keep := make(map[string]struct{}, maxTables)
	for i := 0; i < len(scored) && len(keep) < maxTables; i++ {
		keep[strings.ToLower(scored[i].tbl.Name)] = struct{}{}
	}
	for _, rel := range snap.Relationships {
		if len(keep) >= maxTables+2 {
			break
		}
		f := strings.ToLower(rel.FromTable)
		t := strings.ToLower(rel.ToTable)
		if _, ok := keep[f]; ok {
			keep[t] = struct{}{}
		} else if _, ok := keep[t]; ok {
			keep[f] = struct{}{}
		}
	}
	names := make([]string, 0, len(keep))
	for k := range keep {
		names = append(names, k)
	}
	slices.Sort(names)
	return FilterSchema(snap, names)
}

var teencodeDateReplacer = strings.NewReplacer(
	"hnay", "hôm nay",
	"hqua", "hôm qua",
	"ngay", "ngày",
)

func filterBusinessRules(rules []string, allTables []TableSchema, allowed map[string]struct{}) []string {
	var out []string
	for _, r := range rules {
		low := strings.ToLower(r)
		keep := true
		for _, tbl := range allTables {
			name := strings.ToLower(strings.TrimSpace(tbl.Name))
			if name != "" && strings.Contains(low, name) {
				if _, ok := allowed[name]; !ok {
					keep = false
					break
				}
			}
		}
		if keep {
			out = append(out, r)
		}
	}
	return out
}

func filterVerifiedExamples(examples []VerifiedSQLExample, allowed map[string]struct{}) []VerifiedSQLExample {
	var out []VerifiedSQLExample
	for _, ex := range examples {
		tbls := extractTables(strings.ToLower(ex.SQL))
		if len(tbls) == 0 {
			continue
		}
		allOK := true
		for _, t := range tbls {
			if _, ok := allowed[t]; !ok {
				allOK = false
				break
			}
		}
		if allOK {
			out = append(out, ex)
		}
	}
	return out
}

func checkSemanticGuardrails(sql string, usedTables []string, snap SchemaSnapshot) error {
	if err := validateQualifiedColumns(sql, snap); err != nil {
		return err
	}
	low := strings.ToLower(sql)
	hasDeleted := make(map[string]struct{}, len(snap.Tables))
	for _, tbl := range snap.Tables {
		for _, c := range tbl.Columns {
			if strings.EqualFold(c.Name, "deleted") {
				hasDeleted[strings.ToLower(tbl.Name)] = struct{}{}
				break
			}
		}
	}
	for _, t := range usedTables {
		if _, ok := hasDeleted[strings.ToLower(t)]; ok && !strings.Contains(low, "deleted") {
			return fmt.Errorf("%w: query on table %s must filter (deleted = false OR deleted IS NULL)", ErrMissingSoftDelete, t)
		}
	}
	if len(usedTables) >= 2 && containsWholeIdent(low, "join") && strings.Contains(low, "count(") && !strings.Contains(low, "distinct") {
		for _, rel := range snap.Relationships {
			if strings.Contains(strings.ToLower(rel.Kind), "1-n") || strings.Contains(strings.ToLower(rel.Kind), "many") {
				return ErrMissingCountDistinct
			}
		}
	}
	if (strings.Contains(low, "current_date") || strings.Contains(low, "date_trunc(")) && !strings.Contains(low, "+07") && !strings.Contains(low, "ho_chi_minh") {
		return ErrMissingTimezone
	}
	return nil
}

func containsWholeIdent(text, ident string) bool {
	isIdent := func(b byte) bool {
		return (b >= 'a' && b <= 'z') || (b >= '0' && b <= '9') || b == '_'
	}
	for off := 0; ; {
		idx := strings.Index(text[off:], ident)
		if idx < 0 {
			return false
		}
		pos := off + idx
		leftOK := pos == 0 || !isIdent(text[pos-1])
		rightPos := pos + len(ident)
		rightOK := rightPos == len(text) || !isIdent(text[rightPos])
		if leftOK && rightOK {
			return true
		}
		off = pos + 1
	}
}

func tokenizeQuestion(q string) []string {
	parts := strings.Fields(strings.ToLower(q))
	seen := make(map[string]struct{}, len(parts))
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		clean := strings.Trim(p, `.,?!:;()"'`)
		if len(clean) >= 2 {
			if _, ok := seen[clean]; !ok {
				seen[clean] = struct{}{}
				out = append(out, clean)
			}
		}
	}
	return out
}
