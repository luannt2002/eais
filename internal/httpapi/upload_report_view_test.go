package httpapi

import (
	"testing"

	"github.com/luannt2002/eais/data/documents"
)

func TestIngestReportViewUsesSnakeCaseKeys(t *testing.T) {
	v := ingestReportView(documents.IngestReport{Status: documents.IngestGreen, BodyBytes: 4000, EstTokens: 1000})
	if v["body_bytes"] != 4000 || v["est_tokens"] != 1000 || v["status"] != documents.IngestGreen {
		t.Fatalf("unexpected view: %v", v)
	}
}
