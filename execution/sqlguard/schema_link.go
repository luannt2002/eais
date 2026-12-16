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
	isoDateRE  = regexp.MustCompile(`\b(\d{4}-\d{2}-\d{2})\b`)
	relDaysRE  = regexp.MustCompile(`(?i)\b(\d{1,3})\s*(?:ngày|ngay|days?)\b`)
	identColRE = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]*$`)
)

type DateRange struct {
	Label string `json:"label"`
	From  string `json:"from"`
	To    string `json:"to"`
}

func ResolveDateRange(text string, now time.Time) (DateRange, bool) {
	loc, err := time.LoadLocation("Asia/Ho_Chi_Minh")
	if err != nil {
		loc = time.FixedZone("ICT", 7*3600)
	}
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
	case strings.Contains(low, "hôm nay") || strings.Contains(low, "hom nay") || strings.Contains(low, "today"):
		return DateRange{Label: "hôm nay", From: fmtTS(dayStart(t)), To: fmtTS(dayEnd(t))}, true
	case strings.Contains(low, "hôm qua") || strings.Contains(low, "hom qua") || strings.Contains(low, "yesterday"):
		y := t.AddDate(0, 0, -1)
		return DateRange{Label: "hôm qua", From: fmtTS(dayStart(y)), To: fmtTS(dayEnd(y))}, true
	case strings.Contains(low, "tháng này") || strings.Contains(low, "thang nay") || strings.Contains(low, "this month"):
		first := time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, loc)
		return DateRange{Label: "tháng này", From: fmtTS(first), To: fmtTS(dayEnd(t))}, true
	case strings.Contains(low, "tháng trước") || strings.Contains(low, "thang truoc") || strings.Contains(low, "last month"):
		firstThis := time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, loc)
		firstPrev := firstThis.AddDate(0, -1, 0)
		lastPrev := firstThis.AddDate(0, 0, -1)
		return DateRange{Label: "tháng trước", From: fmtTS(firstPrev), To: fmtTS(dayEnd(lastPrev))}, true
	}
	return DateRange{}, false
}

func SelectRelevantTables(snap SchemaSnapshot, question string, maxTables int) SchemaSnapshot {
	if maxTables <= 0 {
		maxTables = 8
	}
	if len(snap.Tables) <= maxTables {
		return snap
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
	"tuan nay", "7 ngày gần nhất",
	"tuần này", "7 ngày gần nhất",
)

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
