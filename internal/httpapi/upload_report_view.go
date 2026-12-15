package httpapi

import "github.com/luannt2002/eais/intelligence/rag"

func ingestReportView(rep rag.IngestDryRunReport) map[string]any {
	return map[string]any{
		"status":             rep.Status,
		"total_chunks":       rep.TotalChunks,
		"tiny_chunks":        rep.TinyChunks,
		"low_quality_chunks": rep.LowQualityChunks,
		"coverage":           rep.Coverage,
		"warnings":           rep.Warnings,
		"block_reasons":      rep.BlockReasons,
	}
}
