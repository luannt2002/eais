package sheetops

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"strings"

	"github.com/xuri/excelize/v2"
)

type NamedWorkbook struct {
	Name string
	Data []byte
}

type MergeFileStat struct {
	Name           string `json:"name"`
	Sheet          string `json:"sheet"`
	RowCount       int    `json:"row_count"`
	HeaderMismatch bool   `json:"header_mismatch,omitempty"`
}

type MergeSummary struct {
	FileCount  int             `json:"file_count"`
	TotalRows  int             `json:"total_rows"`
	Headers    []string        `json:"headers"`
	Files      []MergeFileStat `json:"files"`
	TargetName string          `json:"target_sheet"`
}

func MergeWorkbooks(files []NamedWorkbook, sheetHint string) ([]byte, MergeSummary, error) {
	if len(files) == 0 {
		return nil, MergeSummary{}, fmt.Errorf("sheetops: no workbooks provided for merge")
	}
	const targetSheet = "TongHop"
	out := excelize.NewFile()
	defer out.Close()
	defaultSheet := out.GetSheetName(0)
	_ = out.SetSheetName(defaultSheet, targetSheet)

	summary := MergeSummary{
		FileCount:  len(files),
		TargetName: targetSheet,
		Files:      make([]MergeFileStat, 0, len(files)),
	}

	var canonicalHeaders []string
	colIndexByNorm := make(map[string]int)
	nextRow := 2
	headerWritten := false

	writeHeaderCell := func(cIdx int, label string) {
		cell, _ := excelize.CoordinatesToCellName(cIdx+1, 1)
		_ = out.SetCellStr(targetSheet, cell, label)
	}

	for _, nw := range files {
		f, err := excelize.OpenReader(bytes.NewReader(nw.Data))
		if err != nil {
			return nil, MergeSummary{}, fmt.Errorf("sheetops: cannot open %s: %w", nw.Name, err)
		}
		sh := pickSheet(f.GetSheetList(), sheetHint)
		if sh == "" {
			_ = f.Close()
			continue
		}
		rows, err := f.GetRows(sh)
		_ = f.Close()
		if err != nil || len(rows) == 0 {
			summary.Files = append(summary.Files, MergeFileStat{Name: nw.Name, Sheet: sh, RowCount: 0})
			continue
		}
		srcHeader := trimRow(rows[0])
		mismatch := false
		if !headerWritten {
			writeHeaderCell(0, "Nguồn tệp")
			canonicalHeaders = make([]string, 0, len(srcHeader))
			for _, h := range srcHeader {
				norm := normalizeHeader(h)
				if norm == "" {
					continue
				}
				if _, exists := colIndexByNorm[norm]; !exists {
					colIndexByNorm[norm] = len(canonicalHeaders)
					canonicalHeaders = append(canonicalHeaders, h)
					writeHeaderCell(colIndexByNorm[norm]+1, h)
				}
			}
			headerWritten = true
		} else {
			mismatch = !headersEqualNormalized(canonicalHeaders, srcHeader)
			for _, h := range srcHeader {
				norm := normalizeHeader(h)
				if norm == "" {
					continue
				}
				if _, exists := colIndexByNorm[norm]; !exists {
					colIndexByNorm[norm] = len(canonicalHeaders)
					canonicalHeaders = append(canonicalHeaders, h)
					writeHeaderCell(colIndexByNorm[norm]+1, h)
				}
			}
		}

		srcToTarget := make([]int, len(srcHeader))
		for cIdx, h := range srcHeader {
			if targetIdx, ok := colIndexByNorm[normalizeHeader(h)]; ok {
				srcToTarget[cIdx] = targetIdx
			} else {
				srcToTarget[cIdx] = -1
			}
		}

		dataCount := 0
		for _, r := range rows[1:] {
			if isEmptyRow(r) {
				continue
			}
			srcCell, _ := excelize.CoordinatesToCellName(1, nextRow)
			_ = out.SetCellStr(targetSheet, srcCell, nw.Name)
			for cIdx, val := range r {
				if cIdx >= len(srcToTarget) || srcToTarget[cIdx] < 0 {
					continue
				}
				cell, _ := excelize.CoordinatesToCellName(srcToTarget[cIdx]+2, nextRow)
				trimmed := strings.TrimSpace(val)
				if num, ok := parseLocaleFloat(trimmed); ok && !looksLikeLeadingZeroCode(trimmed) {
					_ = out.SetCellFloat(targetSheet, cell, num, -1, 64)
				} else {
					_ = out.SetCellStr(targetSheet, cell, val)
				}
			}
			nextRow++
			dataCount++
		}
		summary.TotalRows += dataCount
		summary.Files = append(summary.Files, MergeFileStat{
			Name:           nw.Name,
			Sheet:          sh,
			RowCount:       dataCount,
			HeaderMismatch: mismatch,
		})
	}
	if headerWritten {
		summary.Headers = append([]string{"Nguồn tệp"}, canonicalHeaders...)
	}

	buf, err := out.WriteToBuffer()
	if err != nil {
		return nil, MergeSummary{}, err
	}
	return buf.Bytes(), summary, nil
}

func ExtractDocxPlaceholders(docxBytes []byte) ([]string, []string, error) {
	zr, err := zip.NewReader(bytes.NewReader(docxBytes), int64(len(docxBytes)))
	if err != nil {
		return nil, nil, fmt.Errorf("sheetops: invalid docx file: %w", err)
	}
	varsSet := make(map[string]bool)
	rowSet := make(map[string]bool)
	for _, f := range zr.File {
		if !strings.HasPrefix(f.Name, "word/") || !strings.HasSuffix(f.Name, ".xml") {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			continue
		}
		raw, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			continue
		}
		normalized := normalizeDocxPlaceholders(string(raw))
		for _, match := range placeholderRe.FindAllString(normalized, -1) {
			name := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(match, "{{"), "}}"))
			if name == "" {
				continue
			}
			if strings.HasPrefix(name, "row.") {
				rowSet[strings.TrimPrefix(name, "row.")] = true
			} else {
				varsSet[name] = true
			}
		}
	}
	return mapKeysSorted(varsSet), mapKeysSorted(rowSet), nil
}
