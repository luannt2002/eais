package httpapi

import (
	"testing"

	"github.com/luannt2002/eais/intelligence/rag"
)

func TestIngestReportViewUsesSnakeCaseKeys(t *testing.T) {
	v := ingestReportView(rag.IngestDryRunReport{Status: rag.IngestGreen, TotalChunks: 7})
	if v["total_chunks"] != 7 || v["status"] != rag.IngestGreen {
		t.Fatalf("unexpected view: %v", v)
	}
}
