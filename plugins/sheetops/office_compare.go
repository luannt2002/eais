package sheetops

import (
	"fmt"
	"strings"

	"github.com/xuri/excelize/v2"
)

type ScenarioRow struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Before int64  `json:"before"`
	After  int64  `json:"after"`
	Delta  int64  `json:"delta"`
	Locked bool   `json:"locked,omitempty"`
}

type ScenarioColumn struct {
	Label       string        `json:"label"`
	TargetTotal int64         `json:"target_total"`
	AfterTotal  int64         `json:"after_total"`
	Discrepancy int64         `json:"discrepancy"`
	Rows        []ScenarioRow `json:"rows"`
}

func BuildScenarioComparisonXLSX(title string, scenarios []ScenarioColumn) ([]byte, error) {
	if len(scenarios) == 0 {
		return nil, fmt.Errorf("sheetops: no scenarios provided for comparison")
	}
	f := excelize.NewFile()
	defer f.Close()
	const sheet = "SoSanhPhuongAn"
	_ = f.SetSheetName(f.GetSheetName(0), sheet)

	headerStyle, _ := f.NewStyle(&excelize.Style{
		Font: &excelize.Font{Bold: true},
		Fill: excelize.Fill{Type: "pattern", Color: []string{"F1F5F9"}, Pattern: 1},
	})
	numStyle, _ := f.NewStyle(&excelize.Style{NumFmt: 3})

	docTitle := strings.TrimSpace(title)
	if docTitle == "" {
		docTitle = "BẢNG SO SÁNH PHƯƠNG ÁN"
	}
	_ = f.SetCellStr(sheet, "A1", docTitle)

	headers := []string{"STT", "Hạng mục", "Trước điều chỉnh"}
	for _, sc := range scenarios {
		lbl := strings.TrimSpace(sc.Label)
		if lbl == "" {
			lbl = "PA"
		}
		headers = append(headers, lbl+" (Sau)", lbl+" (Chênh)")
	}
	for cIdx, h := range headers {
		cell, _ := excelize.CoordinatesToCellName(cIdx+1, 3)
		_ = f.SetCellStr(sheet, cell, h)
		_ = f.SetCellStyle(sheet, cell, cell, headerStyle)
	}

	rowOrder := make([]string, 0)
	rowMeta := make(map[string]ScenarioRow)
	scLookup := make([]map[string]ScenarioRow, len(scenarios))
	for sIdx, sc := range scenarios {
		m := make(map[string]ScenarioRow, len(sc.Rows))
		for _, r := range sc.Rows {
			k := r.ID
			if strings.TrimSpace(k) == "" {
				k = r.Name
			}
			m[k] = r
			if _, seen := rowMeta[k]; !seen {
				rowMeta[k] = r
				rowOrder = append(rowOrder, k)
			}
		}
		scLookup[sIdx] = m
	}

	rNum := 4
	for idx, k := range rowOrder {
		meta := rowMeta[k]
		sttCell, _ := excelize.CoordinatesToCellName(1, rNum)
		nameCell, _ := excelize.CoordinatesToCellName(2, rNum)
		beforeCell, _ := excelize.CoordinatesToCellName(3, rNum)
		_ = f.SetCellInt(sheet, sttCell, int64(idx+1))
		label := meta.Name
		if meta.Locked {
			label += " (Khóa)"
		}
		_ = f.SetCellStr(sheet, nameCell, label)
		_ = f.SetCellInt(sheet, beforeCell, meta.Before)
		_ = f.SetCellStyle(sheet, beforeCell, beforeCell, numStyle)

		for sIdx := range scenarios {
			afterCell, _ := excelize.CoordinatesToCellName(4+sIdx*2, rNum)
			deltaCell, _ := excelize.CoordinatesToCellName(5+sIdx*2, rNum)
			if r, ok := scLookup[sIdx][k]; ok {
				_ = f.SetCellInt(sheet, afterCell, r.After)
				_ = f.SetCellInt(sheet, deltaCell, r.Delta)
				_ = f.SetCellStyle(sheet, afterCell, afterCell, numStyle)
				_ = f.SetCellStyle(sheet, deltaCell, deltaCell, numStyle)
			}
		}
		rNum++
	}

	_ = f.SetCellStr(sheet, fmt.Sprintf("B%d", rNum), "TỔNG MỤC TIÊU / TRẦN")
	_ = f.SetCellStr(sheet, fmt.Sprintf("B%d", rNum+1), "TỔNG SAU TÍNH")
	_ = f.SetCellStr(sheet, fmt.Sprintf("B%d", rNum+2), "SAI SỐ / CÒN DƯ")
	for sIdx, sc := range scenarios {
		col := 4 + sIdx*2
		cTarget, _ := excelize.CoordinatesToCellName(col, rNum)
		cAfter, _ := excelize.CoordinatesToCellName(col, rNum+1)
		cDiff, _ := excelize.CoordinatesToCellName(col, rNum+2)
		_ = f.SetCellInt(sheet, cTarget, sc.TargetTotal)
		_ = f.SetCellInt(sheet, cAfter, sc.AfterTotal)
		_ = f.SetCellInt(sheet, cDiff, sc.Discrepancy)
		_ = f.SetCellStyle(sheet, cTarget, cDiff, numStyle)
	}

	_ = f.SetColWidth(sheet, "A", "A", 6)
	_ = f.SetColWidth(sheet, "B", "B", 34)
	_ = f.SetColWidth(sheet, "C", "C", 18)

	buf, err := f.WriteToBuffer()
	if err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
