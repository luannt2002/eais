package sheetops

import (
	"bytes"
	"path/filepath"
	"strings"

	"github.com/xuri/excelize/v2"
)

func DetectWorkflowHandler(h TenantHarness, filename string, sheets []string, headers []string, sheetURL string) HandlerDetection {
	if len(h.Handlers) == 0 {
		return HandlerDetection{Matched: false}
	}
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(strings.TrimSpace(filename)), "."))
	fileNorm := normalizeRouteText(filename)
	urlNorm := strings.ToLower(strings.TrimSpace(sheetURL))
	sheetNorms := make([]string, 0, len(sheets))
	for _, s := range sheets {
		if n := normalizeRouteText(s); n != "" {
			sheetNorms = append(sheetNorms, n)
		}
	}
	headerNorms := make([]string, 0, len(headers))
	for _, hdr := range headers {
		if n := normalizeRouteText(hdr); n != "" {
			headerNorms = append(headerNorms, n)
		}
	}

	bestIdx := -1
	bestScore := 0
	bestReason := ""

	for i, wh := range h.Handlers {
		score := 0
		var reasons []string
		for _, allowedExt := range wh.FileExts {
			if ext != "" && strings.EqualFold(strings.TrimPrefix(strings.TrimSpace(allowedExt), "."), ext) {
				score += 50
				reasons = append(reasons, "."+ext)
			}
		}
		if urlNorm != "" && strings.EqualFold(wh.SourceMode, "url") {
			score += 20
		}
		for _, sigSheet := range wh.SignatureSheets {
			sigNorm := normalizeRouteText(sigSheet)
			if sigNorm == "" {
				continue
			}
			for _, sn := range sheetNorms {
				if sn == sigNorm || strings.Contains(sn, sigNorm) {
					score += 40
					reasons = append(reasons, "sheet "+sigSheet)
					break
				}
			}
			if fileNorm != "" && strings.Contains(fileNorm, sigNorm) {
				score += 25
				reasons = append(reasons, "file "+sigSheet)
			}
		}
		for _, sigHdr := range wh.SignatureHeaders {
			sigNorm := normalizeRouteText(sigHdr)
			if sigNorm == "" {
				continue
			}
			for _, hn := range headerNorms {
				if hn == sigNorm || strings.Contains(hn, sigNorm) {
					score += 20
					reasons = append(reasons, "col "+sigHdr)
					break
				}
			}
		}
		if score > bestScore {
			bestScore = score
			bestIdx = i
			if len(reasons) > 0 {
				bestReason = wh.Title + " (" + strings.Join(reasons[:min(len(reasons), 2)], ", ") + ")"
			} else {
				bestReason = wh.Title
			}
		}
	}

	if bestIdx < 0 || bestScore < 20 {
		return HandlerDetection{Matched: false}
	}
	matched := h.Handlers[bestIdx]
	return HandlerDetection{
		Matched:       true,
		Confidence:    min(bestScore, 100),
		Handler:       &matched,
		MatchedReason: bestReason,
	}
}

func ExtractWorkbookSignatures(xlsxBytes []byte) ([]string, []string) {
	f, err := excelize.OpenReader(bytes.NewReader(xlsxBytes))
	if err != nil {
		return nil, nil
	}
	defer f.Close()
	sheets := f.GetSheetList()
	seenHdr := make(map[string]struct{})
	var headers []string
	limit := min(len(sheets), 10)
	for i := 0; i < limit; i++ {
		rows, rerr := f.GetRows(sheets[i])
		if rerr != nil {
			continue
		}
		rowLimit := min(len(rows), 6)
		for r := 0; r < rowLimit; r++ {
			for _, cell := range rows[r] {
				norm := normalizeHeader(cell)
				if len(norm) >= 3 {
					if _, dup := seenHdr[norm]; !dup {
						seenHdr[norm] = struct{}{}
						headers = append(headers, strings.TrimSpace(cell))
					}
				}
			}
		}
	}
	return sheets, headers
}
