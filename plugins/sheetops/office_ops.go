package sheetops

import (
	"bytes"
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/xuri/excelize/v2"
)

type DiffRowItem struct {
	Key        string  `json:"key"`
	Label      string  `json:"label,omitempty"`
	Status     string  `json:"status"`
	BaseValue  string  `json:"base_value,omitempty"`
	NewValue   string  `json:"new_value,omitempty"`
	HasNumeric bool    `json:"has_numeric,omitempty"`
	Delta      float64 `json:"delta,omitempty"`
}

type WorkbookDiffReport struct {
	BaseSheet      string        `json:"base_sheet"`
	TargetSheet    string        `json:"target_sheet"`
	KeyCol         string        `json:"key_col"`
	ValueCol       string        `json:"value_col"`
	AddedCount     int           `json:"added_count"`
	RemovedCount   int           `json:"removed_count"`
	ChangedCount   int           `json:"changed_count"`
	UnchangedCount int           `json:"unchanged_count"`
	BaseTotal      float64       `json:"base_total"`
	TargetTotal    float64       `json:"target_total"`
	TotalDelta     float64       `json:"total_delta"`
	Items          []DiffRowItem `json:"items"`
	SummaryText    string        `json:"summary_text"`
}

func CompareWorkbooks(baseBytes, targetBytes []byte, sheetHint, keyColHint, valueColHint string) (WorkbookDiffReport, error) {
	baseFile, err := excelize.OpenReader(bytes.NewReader(baseBytes))
	if err != nil {
		return WorkbookDiffReport{}, fmt.Errorf("sheetops: cannot open base workbook: %w", err)
	}
	defer baseFile.Close()

	targetFile, err := excelize.OpenReader(bytes.NewReader(targetBytes))
	if err != nil {
		return WorkbookDiffReport{}, fmt.Errorf("sheetops: cannot open target workbook: %w", err)
	}
	defer targetFile.Close()

	baseSheet := pickSheet(baseFile.GetSheetList(), sheetHint)
	targetSheet := pickSheet(targetFile.GetSheetList(), sheetHint)
	if baseSheet == "" || targetSheet == "" {
		return WorkbookDiffReport{}, fmt.Errorf("sheetops: workbook contains no sheets")
	}

	baseRows, err := baseFile.GetRows(baseSheet)
	if err != nil {
		return WorkbookDiffReport{}, err
	}
	targetRows, err := targetFile.GetRows(targetSheet)
	if err != nil {
		return WorkbookDiffReport{}, err
	}

	keyIdx, keyCol := detectNameColumn(baseRows, keyColHint)
	valIdx, valCol := detectValueColumn(baseRows, valueColHint, keyIdx)
	keyZero := keyIdx - 1
	valZero := valIdx - 1

	type rowEntry struct {
		display string
		normKey string
		val     string
		num     float64
		isNum   bool
	}

	extract := func(rows [][]string) (map[string]rowEntry, []string, float64) {
		m := make(map[string]rowEntry)
		order := make([]string, 0)
		var total float64
		for rIdx, row := range rows {
			if rIdx == 0 {
				continue
			}
			if keyZero < 0 || keyZero >= len(row) {
				continue
			}
			kDisplay := strings.TrimSpace(row[keyZero])
			if kDisplay == "" || rowMatchesKeywords(row, defaultAuditRuleSet().TotalRowKeywords) {
				continue
			}
			kNorm := normalizeHeader(kDisplay)
			v := ""
			if valZero >= 0 && valZero < len(row) {
				v = strings.TrimSpace(row[valZero])
			}
			num, ok := parseLocaleFloat(v)
			if ok {
				total += num
			}
			if _, exists := m[kNorm]; !exists {
				order = append(order, kNorm)
			}
			m[kNorm] = rowEntry{display: kDisplay, normKey: kNorm, val: v, num: num, isNum: ok}
		}
		return m, order, total
	}

	baseMap, baseOrder, baseTotal := extract(baseRows)
	targetMap, targetOrder, targetTotal := extract(targetRows)

	rep := WorkbookDiffReport{
		BaseSheet:   baseSheet,
		TargetSheet: targetSheet,
		KeyCol:      keyCol,
		ValueCol:    valCol,
		BaseTotal:   math.Round(baseTotal*100) / 100,
		TargetTotal: math.Round(targetTotal*100) / 100,
		TotalDelta:  math.Round((targetTotal-baseTotal)*100) / 100,
		Items:       make([]DiffRowItem, 0),
	}

	seen := make(map[string]bool, len(baseMap)+len(targetMap))
	for _, k := range baseOrder {
		seen[k] = true
		b := baseMap[k]
		t, exists := targetMap[k]
		if !exists {
			rep.RemovedCount++
			rep.Items = append(rep.Items, DiffRowItem{
				Key:        b.display,
				Status:     "removed",
				BaseValue:  b.val,
				HasNumeric: b.isNum,
				Delta:      -b.num,
			})
			continue
		}
		if b.isNum && t.isNum {
			diff := math.Round((t.num-b.num)*100) / 100
			if math.Abs(diff) > 0.0001 {
				rep.ChangedCount++
				rep.Items = append(rep.Items, DiffRowItem{
					Key:        b.display,
					Status:     "changed",
					BaseValue:  b.val,
					NewValue:   t.val,
					HasNumeric: true,
					Delta:      diff,
				})
			} else {
				rep.UnchangedCount++
			}
		} else if b.val != t.val {
			rep.ChangedCount++
			rep.Items = append(rep.Items, DiffRowItem{
				Key:       b.display,
				Status:    "changed",
				BaseValue: b.val,
				NewValue:  t.val,
			})
		} else {
			rep.UnchangedCount++
		}
	}

	for _, k := range targetOrder {
		if seen[k] {
			continue
		}
		t := targetMap[k]
		rep.AddedCount++
		rep.Items = append(rep.Items, DiffRowItem{
			Key:        t.display,
			Status:     "added",
			NewValue:   t.val,
			HasNumeric: t.isNum,
			Delta:      t.num,
		})
	}

	rep.SummaryText = fmt.Sprintf(
		"ĐỐI CHIẾU 2 BẢNG TÍNH (%s!%s:%s)\n- Thêm mới: %d dòng\n- Đã xóa: %d dòng\n- Thay đổi: %d dòng\n- Không đổi: %d dòng\n- Tổng bản gốc: %.0f → Bản mới: %.0f (Chênh: %+.0f)",
		baseSheet, keyCol, valCol, rep.AddedCount, rep.RemovedCount, rep.ChangedCount, rep.UnchangedCount, rep.BaseTotal, rep.TargetTotal, rep.TotalDelta,
	)
	return rep, nil
}

func pickSheet(sheets []string, hint string) string {
	if len(sheets) == 0 {
		return ""
	}
	h := strings.TrimSpace(hint)
	if h == "" {
		return sheets[0]
	}
	for _, s := range sheets {
		if strings.EqualFold(strings.TrimSpace(s), h) {
			return s
		}
	}
	hLower := strings.ToLower(h)
	for _, s := range sheets {
		if strings.Contains(strings.ToLower(s), hLower) {
			return s
		}
	}
	return sheets[0]
}

func trimRow(r []string) []string {
	out := make([]string, len(r))
	for i, c := range r {
		out[i] = strings.TrimSpace(c)
	}
	return out
}

func headersEqualNormalized(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if normalizeHeader(a[i]) != normalizeHeader(b[i]) {
			return false
		}
	}
	return true
}

func isEmptyRow(r []string) bool {
	for _, c := range r {
		if strings.TrimSpace(c) != "" {
			return false
		}
	}
	return true
}

func looksLikeLeadingZeroCode(s string) bool {
	return len(s) > 1 && strings.HasPrefix(s, "0") && !strings.HasPrefix(s, "0.") && !strings.HasPrefix(s, "0,")
}

func mapKeysSorted(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
