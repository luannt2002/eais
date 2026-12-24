package documents

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/luannt2002/eais/data/documents/parse"
)

const (
	IngestGreen  = "green"
	IngestYellow = "yellow"
	IngestRed    = "red"
)

type IngestReport struct {
	Status       string   `json:"status"`
	BodyBytes    int      `json:"body_bytes"`
	BodyRunes    int      `json:"body_runes"`
	EstTokens    int      `json:"est_tokens"`
	Warnings     []string `json:"warnings,omitempty"`
	BlockReasons []string `json:"block_reasons,omitempty"`
}

func ValidatePlainText(md string) IngestReport {
	clean := strings.TrimSpace(strings.ReplaceAll(md, "\r\n", "\n"))
	if clean == "" {
		return IngestReport{
			Status:       IngestRed,
			BlockReasons: []string{"tài liệu không có nội dung văn bản sau khi bóc tách"},
		}
	}
	if strings.Contains(clean, "[REDACTED_DIRECTIVE]") || parse.IngestInjectRe.MatchString(clean) {
		stripped := strings.TrimSpace(strings.ReplaceAll(parse.IngestInjectRe.ReplaceAllString(clean, ""), "[REDACTED_DIRECTIVE]", ""))
		if utf8.RuneCountInString(stripped) < 40 {
			return IngestReport{
				Status:       IngestRed,
				BodyBytes:    len(clean),
				BodyRunes:    utf8.RuneCountInString(clean),
				EstTokens:    (len(clean) + 3) / 4,
				BlockReasons: []string{"phát hiện dấu hiệu tiêm lệnh (prompt injection) trong tài liệu đầu vào"},
			}
		}
	}
	nBytes := len(clean)
	nRunes := utf8.RuneCountInString(clean)
	estTokens := (nBytes + 3) / 4
	rep := IngestReport{
		Status:    IngestGreen,
		BodyBytes: nBytes,
		BodyRunes: nRunes,
		EstTokens: estTokens,
	}
	if nRunes < 12 {
		rep.Status = IngestYellow
		rep.Warnings = append(rep.Warnings, "nội dung văn bản trích xuất rất ngắn (< 12 ký tự)")
	}
	return rep
}

type TieredParser struct {
	LocalPDF      func(path string) (string, error)
	Sidecar       parse.LayoutParser
	ExcludeSheets []string
}

func (p *TieredParser) Parse(ctx context.Context, filename string, data []byte) (string, IngestReport, error) {
	var (
		md       string
		localErr error
	)
	if strings.EqualFold(filepath.Ext(filename), ".xlsx") && len(p.ExcludeSheets) > 0 {
		md, localErr = parse.ConvertXLSXBytes(data, p.ExcludeSheets)
	} else {
		md, localErr = parse.ConvertBytesToMarkdownWithPDF(filename, data, p.LocalPDF)
	}
	if localErr == nil {
		rep := ValidatePlainText(md)
		if rep.Status != IngestRed || p.Sidecar == nil {
			return md, rep, nil
		}
	}
	if p.Sidecar == nil {
		return "", IngestReport{Status: IngestRed}, localErr
	}
	sidecarMD, sidecarErr := p.Sidecar.ParseLayout(ctx, filename, data)
	if sidecarErr != nil {
		if localErr != nil {
			return "", IngestReport{Status: IngestRed}, fmt.Errorf("local failed (%v); sidecar failed (%w)", localErr, sidecarErr)
		}
		return md, ValidatePlainText(md), nil
	}
	return sidecarMD, ValidatePlainText(sidecarMD), nil
}
