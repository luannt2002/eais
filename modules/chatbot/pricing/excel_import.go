package pricing

import (
	"bytes"
	"fmt"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"
)

type ExcelImportReport struct {
	Entries  []PriceEntry `json:"entries"`
	Warnings []string     `json:"warnings"`
	Sheets   int          `json:"sheets"`
	Skipped  int          `json:"skipped"`
}

func ImportDirtyExcel(raw []byte, docID string, version int, effectiveFrom, effectiveTo time.Time) (ExcelImportReport, error) {
	f, err := excelize.OpenReader(bytes.NewReader(raw))
	if err != nil {
		return ExcelImportReport{}, fmt.Errorf("invalid xlsx workbook: %w", err)
	}
	defer f.Close()

	sheets := f.GetSheetList()
	rep := ExcelImportReport{Sheets: len(sheets)}
	for _, sheet := range sheets {
		rows, rerr := f.GetRows(sheet)
		if rerr != nil || len(rows) == 0 {
			continue
		}
		merges, _ := f.GetMergeCells(sheet)
		grid := expandMergedCells(rows, merges)
		skuCol, nameCol, priceCol, headerRow := detectPriceColumns(grid)
		if priceCol < 0 || (skuCol < 0 && nameCol < 0) {
			rep.Warnings = append(rep.Warnings, fmt.Sprintf("sheet %s: không tìm thấy cột Mã/Sản phẩm và Đơn giá", sheet))
			continue
		}
		for r := headerRow + 1; r < len(grid); r++ {
			row := grid[r]
			excelRow := r + 1
			sku := cellAt(row, skuCol)
			name := cellAt(row, nameCol)
			price := cellAt(row, priceCol)
			if sku == "" && name == "" && price == "" {
				continue
			}
			if isNoteRow(sku, name, price) {
				rep.Skipped++
				rep.Warnings = append(rep.Warnings, fmt.Sprintf("%s!row-%d: bỏ qua dòng ghi chú (%s)", sheet, excelRow, firstNonEmpty(sku, name)))
				continue
			}
			if price == "" {
				coord, _ := excelize.CoordinatesToCellName(priceCol+1, excelRow)
				if formula, ferr := f.GetCellFormula(sheet, coord); ferr == nil && strings.TrimSpace(formula) != "" {
					rep.Skipped++
					rep.Warnings = append(rep.Warnings, fmt.Sprintf("%s!row-%d: ô công thức %s chưa có giá trị tính sẵn (không tự đổi thành 0)", sheet, excelRow, coord))
					continue
				}
			}
			if _, ok := parseVNDecimal(price); !ok {
				rep.Skipped++
				rep.Warnings = append(rep.Warnings, fmt.Sprintf("%s!row-%d: giá dạng chữ không phải số (%q) cho %s", sheet, excelRow, price, firstNonEmpty(sku, name)))
				continue
			}
			if sku == "" {
				sku = name
			}
			if name == "" {
				name = sku
			}
			rep.Entries = append(rep.Entries, PriceEntry{
				DocumentID:    docID,
				Version:       version,
				SKU:           sku,
				ProductName:   name,
				PriceRaw:      price,
				EffectiveFrom: effectiveFrom,
				EffectiveTo:   effectiveTo,
				RowRef:        fmt.Sprintf("%s!row-%d", sheet, excelRow),
			})
		}
	}
	return rep, nil
}

func expandMergedCells(rows [][]string, merges []excelize.MergeCell) [][]string {
	maxCols := 0
	for _, r := range rows {
		if len(r) > maxCols {
			maxCols = len(r)
		}
	}
	grid := make([][]string, len(rows))
	for i, r := range rows {
		cp := make([]string, maxCols)
		for j := range r {
			cp[j] = strings.TrimSpace(r[j])
		}
		grid[i] = cp
	}
	for _, m := range merges {
		c1, r1, e1 := excelize.CellNameToCoordinates(m.GetStartAxis())
		c2, r2, e2 := excelize.CellNameToCoordinates(m.GetEndAxis())
		if e1 != nil || e2 != nil {
			continue
		}
		val := strings.TrimSpace(m.GetCellValue())
		for r := r1 - 1; r <= r2-1 && r < len(grid); r++ {
			for c := c1 - 1; c <= c2-1 && c < len(grid[r]); c++ {
				if grid[r][c] == "" {
					grid[r][c] = val
				}
			}
		}
	}
	return grid
}

func detectPriceColumns(grid [][]string) (skuCol, nameCol, priceCol, headerRow int) {
	skuCol, nameCol, priceCol, headerRow = -1, -1, -1, -1
	limit := min(len(grid), 10)
	for r := 0; r < limit; r++ {
		sc, nc, pc := -1, -1, -1
		for c, raw := range grid[r] {
			k := normalizeKey(raw)
			switch {
			case sc < 0 && (strings.Contains(k, "sku") || strings.Contains(k, "ma hang") || strings.Contains(k, "ma sp") || k == "ma"):
				sc = c
			case nc < 0 && (strings.Contains(k, "san pham") || strings.Contains(k, "ten hang") || strings.Contains(k, "dich vu") || strings.Contains(k, "model")):
				nc = c
			case pc < 0 && (strings.Contains(k, "don gia") || strings.Contains(k, "gia ban") || k == "gia" || strings.Contains(k, "price")):
				pc = c
			}
		}
		if pc >= 0 && (sc >= 0 || nc >= 0) {
			return sc, nc, pc, r
		}
	}
	return -1, -1, -1, -1
}

func isNoteRow(sku, name, price string) bool {
	lead := normalizeKey(firstNonEmpty(sku, name))
	if strings.HasPrefix(lead, "luu y") || strings.HasPrefix(lead, "ghi chu") || strings.HasPrefix(lead, "note") || strings.HasPrefix(lead, "tong cong") {
		return true
	}
	return price == "" && (sku == "" || name == "") && len(lead) > 40
}

func cellAt(row []string, idx int) string {
	if idx < 0 || idx >= len(row) {
		return ""
	}
	return strings.TrimSpace(row[idx])
}

func firstNonEmpty(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return strings.TrimSpace(a)
	}
	return strings.TrimSpace(b)
}
