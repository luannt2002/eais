package rag

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/luannt2002/eais/intelligence/rag/parse"
)

type TieredParser struct {
	LocalPDF      func(path string) (string, error)
	Sidecar       parse.LayoutParser
	ExcludeSheets []string
}

func (p *TieredParser) Parse(ctx context.Context, filename string, data []byte) (string, IngestDryRunReport, error) {
	title := strings.TrimSuffix(filepath.Base(filename), filepath.Ext(filename))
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
		rep := IngestDryRun(Document{ID: title, Title: title, Body: md})
		if rep.Status != IngestRed || p.Sidecar == nil {
			return md, rep, nil
		}
	}
	if p.Sidecar == nil {
		return "", IngestDryRunReport{Status: IngestRed}, localErr
	}
	sidecarMD, sidecarErr := p.Sidecar.ParseLayout(ctx, filename, data)
	if sidecarErr != nil {
		if localErr != nil {
			return "", IngestDryRunReport{Status: IngestRed}, fmt.Errorf("local failed (%v); sidecar failed (%w)", localErr, sidecarErr)
		}
		rep := IngestDryRun(Document{ID: title, Title: title, Body: md})
		return md, rep, nil
	}
	rep := IngestDryRun(Document{ID: title, Title: title, Body: sidecarMD})
	return sidecarMD, rep, nil
}
