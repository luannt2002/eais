package sheetops

import (
	"bytes"
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/xuri/excelize/v2"
)

type AggregateGroupItem struct {
	Group    string  `json:"group"`
	RowCount int     `json:"row_count"`
	Total    float64 `json:"total"`
	SharePct float64 `json:"share_pct"`
}

type AggregateReport struct {
	Sheet      string               `json:"sheet"`
	GroupCol   string               `json:"group_col"`
	ValueCol   string               `json:"value_col"`
	GroupCount int                  `json:"group_count"`
	TotalRows  int                  `json:"total_rows"`
	GrandTotal float64              `json:"grand_total"`
	Items      []AggregateGroupItem `json:"items"`
	SummaryTxt string               `json:"summary_text"`
}

func AggregateWorkbook(xlsxBytes []byte, sheetHint, groupColHint, valueColHint string) (AggregateReport, []byte, error) {
	f, err := excelize.OpenReader(bytes.NewReader(xlsxBytes))
	if err != nil {
		return AggregateReport{}, nil, fmt.Errorf("sheetops: cannot open workbook for aggregate: %w", err)
	}
	defer f.Close()

	sh := pickSheet(f.GetSheetList(), sheetHint)
	if sh == "" {
		return AggregateReport{}, nil, fmt.Errorf("sheetops: workbook contains no sheets")
	}
	rows, err := f.GetRows(sh)
	if err != nil {
		return AggregateReport{}, nil, err
	}
	gIdx, gCol := detectNameColumn(rows, groupColHint)
	vIdx, vCol := detectValueColumn(rows, valueColHint, gIdx)
	gZero := gIdx - 1
	vZero := vIdx - 1

	type acc struct {
		label string
		count int
		sum   float64
	}
	groups := make(map[string]*acc)
	var grandTotal float64
	var totalRows int
	totalKeywords := defaultAuditRuleSet().TotalRowKeywords

	for rIdx := 1; rIdx < len(rows); rIdx++ {
		r := rows[rIdx]
		if gZero < 0 || gZero >= len(r) {
			continue
		}
		if rowMatchesKeywords(r, totalKeywords) {
			continue
		}
		lbl := strings.TrimSpace(r[gZero])
		if lbl == "" {
			continue
		}
		norm := normalizeHeader(lbl)
		entry, ok := groups[norm]
		if !ok {
			entry = &acc{label: lbl}
			groups[norm] = entry
		}
		entry.count++
		totalRows++
		if vZero >= 0 && vZero < len(r) {
			if num, okNum := parseLocaleFloat(strings.TrimSpace(r[vZero])); okNum {
				entry.sum += num
				grandTotal += num
			}
		}
	}

	items := make([]AggregateGroupItem, 0, len(groups))
	for _, entry := range groups {
		pct := 0.0
		if grandTotal != 0 {
			pct = math.Round((entry.sum/grandTotal)*10000) / 100
		}
		items = append(items, AggregateGroupItem{
			Group:    entry.label,
			RowCount: entry.count,
			Total:    math.Round(entry.sum*100) / 100,
			SharePct: pct,
		})
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].Total != items[j].Total {
			return items[i].Total > items[j].Total
		}
		return items[i].Group < items[j].Group
	})

	rep := AggregateReport{
		Sheet:      sh,
		GroupCol:   gCol,
		ValueCol:   vCol,
		GroupCount: len(items),
		TotalRows:  totalRows,
		GrandTotal: math.Round(grandTotal*100) / 100,
		Items:      items,
	}

	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("TỔNG HỢP THEO NHÓM (%s!%s → %s)\n", sh, gCol, vCol))
	sb.WriteString(fmt.Sprintf("- Số nhóm: %d · Tổng dòng: %d · Tổng cộng: %.0f\n", rep.GroupCount, rep.TotalRows, rep.GrandTotal))
	limit := len(items)
	if limit > 15 {
		limit = 15
	}
	for i := 0; i < limit; i++ {
		it := items[i]
		sb.WriteString(fmt.Sprintf("%d. %s: %.0f (%d dòng, %.1f%%)\n", i+1, it.Group, it.Total, it.RowCount, it.SharePct))
	}
	rep.SummaryTxt = strings.TrimSpace(sb.String())

	out := excelize.NewFile()
	defer out.Close()
	const outSheet = "TongHopNhom"
	_ = out.SetSheetName(out.GetSheetName(0), outSheet)
	headerStyle, _ := out.NewStyle(&excelize.Style{
		Font: &excelize.Font{Bold: true},
		Fill: excelize.Fill{Type: "pattern", Color: []string{"F1F5F9"}, Pattern: 1},
	})
	numStyle, _ := out.NewStyle(&excelize.Style{NumFmt: 3})
	headers := []string{"STT", "Nhóm phân loại", "Số dòng", "Tổng cộng", "Tỷ trọng (%)"}
	for i, h := range headers {
		c, _ := excelize.CoordinatesToCellName(i+1, 1)
		_ = out.SetCellStr(outSheet, c, h)
		_ = out.SetCellStyle(outSheet, c, c, headerStyle)
	}
	for idx, it := range items {
		rNum := idx + 2
		_ = out.SetCellInt(outSheet, fmt.Sprintf("A%d", rNum), int64(idx+1))
		_ = out.SetCellStr(outSheet, fmt.Sprintf("B%d", rNum), it.Group)
		_ = out.SetCellInt(outSheet, fmt.Sprintf("C%d", rNum), int64(it.RowCount))
		_ = out.SetCellFloat(outSheet, fmt.Sprintf("D%d", rNum), it.Total, -1, 64)
		_ = out.SetCellStyle(outSheet, fmt.Sprintf("D%d", rNum), fmt.Sprintf("D%d", rNum), numStyle)
		_ = out.SetCellFloat(outSheet, fmt.Sprintf("E%d", rNum), it.SharePct, 2, 64)
	}
	if len(items) > 0 {
		totRow := len(items) + 2
		_ = out.SetCellStr(outSheet, fmt.Sprintf("B%d", totRow), "TỔNG CỘNG")
		_ = out.SetCellFormula(outSheet, fmt.Sprintf("C%d", totRow), fmt.Sprintf("SUM(C2:C%d)", totRow-1))
		_ = out.SetCellFormula(outSheet, fmt.Sprintf("D%d", totRow), fmt.Sprintf("SUM(D2:D%d)", totRow-1))
		_ = out.SetCellStyle(outSheet, fmt.Sprintf("D%d", totRow), fmt.Sprintf("D%d", totRow), numStyle)
	}
	_ = out.SetColWidth(outSheet, "B", "B", 34)
	_ = out.SetColWidth(outSheet, "D", "D", 18)
	buf, err := out.WriteToBuffer()
	if err != nil {
		return AggregateReport{}, nil, err
	}
	return rep, buf.Bytes(), nil
}
