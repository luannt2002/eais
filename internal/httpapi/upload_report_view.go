package httpapi

import "github.com/luannt2002/eais/data/documents"

func ingestReportView(rep documents.IngestReport) map[string]any {
	return map[string]any{
		"status":        rep.Status,
		"body_bytes":    rep.BodyBytes,
		"body_runes":    rep.BodyRunes,
		"est_tokens":    rep.EstTokens,
		"warnings":      rep.Warnings,
		"block_reasons": rep.BlockReasons,
	}
}
