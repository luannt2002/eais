package ragcases

import (
	"context"
	"github.com/luannt2002/eais/intelligence/rag/retrieve"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/luannt2002/eais/core/contracts"
	irag "github.com/luannt2002/eais/intelligence/rag"
	"github.com/luannt2002/eais/reliability/grader"
)

type stubGateEmbedder struct{}

func (stubGateEmbedder) Name() string { return "stub-gate-embed" }
func (stubGateEmbedder) Embed(_ context.Context, texts []string, _ bool) ([][]float32, error) {
	out := make([][]float32, len(texts))
	for i := range texts {
		out[i] = []float32{1, 0}
	}
	return out, nil
}

type stubGateReranker struct{}

func (stubGateReranker) Rerank(_ context.Context, _ string, docs []string) ([]float64, error) {
	out := make([]float64, len(docs))
	for i := range docs {
		out[i] = 0.92
	}
	return out, nil
}

func TestRunSemanticReleaseGateWithLive5StepDeps(t *testing.T) {
	doc := irag.Document{
		ID:     "SOP-101",
		Tenant: "acme",
		Title:  "SOP-101 Incident Response",
		Body:   "# SOP-101 Incident Response\n\nEscalate P1 incidents to the on-call engineer immediately and log the ticket.",
		ACL:    []string{"engineer"},
	}
	pr := contracts.Principal{
		ID:       "u-1",
		Kind:     contracts.PrincipalUser,
		TenantID: "acme",
		Roles:    []string{"engineer"},
	}
	probes := []SemanticProbe{
		{
			Category:           "factual",
			Query:              "How should P1 incidents be handled?",
			ExpectedSubstrings: []string{"Escalate P1 incidents"},
		},
	}
	deps := SemanticGateDeps{
		Embedder:   stubGateEmbedder{},
		Reranker:   stubGateReranker{},
		Calibrator: retrieve.RelativePeakCalibrator{MinRawPeak: 0.05},
		AnswerRunner: func(_ context.Context, ix *irag.MemoryIndex, p contracts.Principal, q string) (AnswerVerificationResult, error) {
			ev, err := ix.Retrieve(context.Background(), p, q, 3)
			if err != nil || len(ev) == 0 {
				return AnswerVerificationResult{Outcome: "INSUFFICIENT_EVIDENCE"}, err
			}
			return AnswerVerificationResult{
				Outcome:     "ANSWERED",
				AnswerText:  "Escalate P1 incidents to the on-call engineer immediately.",
				CitationIDs: []string{ev[0].ID},
				LatencyMs:   42,
			}, nil
		},
	}
	verdict := RunSemanticReleaseGateWithDeps(context.Background(), pr, doc, probes, ReleaseGatePolicy{
		MinPassRate:    0.95,
		MinAvgScore:    85,
		RequireZeroRed: true,
	}, deps)
	if !verdict.ReadyForProd || verdict.FailedProbes != 0 || len(verdict.Reports) != 1 {
		t.Fatalf("expected ReadyForProd=true, got %+v", verdict)
	}
	if len(verdict.Reports[0].Steps) != 5 || verdict.Reports[0].Steps[2].Status != grader.VerifyPass {
		t.Fatalf("expected 5 active steps with STEP_3_EMBED PASS, got %+v", verdict.Reports[0].Steps)
	}
	if !grader.VerifyPipelineCertificate(verdict.Reports[0]) {
		t.Fatalf("expected valid SHA-256 certificate hash")
	}
	if len(verdict.QueryEntries) != 1 || verdict.QueryEntries[0].Path != "live_5step" {
		t.Fatalf("expected live_5step query entry, got %+v", verdict.QueryEntries)
	}
}

func TestLoadFailureProbesAndNDCGRank2(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "failures.jsonl")
	content := "{\"question\":\"What is the SLA?\"}\n\n{\"question\":\"What is the SLA?\"}\n{\"question\":\"Who approves refunds?\"}\n{\"question\":\"   \"}\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write failures: %v", err)
	}
	probes, err := LoadFailureProbes(path)
	if err != nil {
		t.Fatalf("LoadFailureProbes: %v", err)
	}
	if len(probes) != 2 || probes[0].Query != "What is the SLA?" || probes[1].Query != "Who approves refunds?" {
		t.Fatalf("unexpected deduplicated probes: %+v", probes)
	}

	badPath := filepath.Join(dir, "bad.jsonl")
	_ = os.WriteFile(badPath, []byte("{not-json}\n"), 0o600)
	if _, err := LoadFailureProbes(badPath); err == nil {
		t.Fatal("expected error for malformed JSONL")
	}

	doc := irag.Document{
		ID:     "DOC-NDCG",
		Tenant: "acme",
		Title:  "Operations Manual",
		Body:   "# Refund Policy\n\nRefund policy requires receipt verification and manager review for standard claims.\n\n# Escalation Procedure\n\nRefund policy exception for enterprise accounts requires CFO signature within 24 hours.\n",
		ACL:    []string{"staff"},
	}
	pr := contracts.Principal{ID: "u-2", Kind: contracts.PrincipalUser, TenantID: "acme", Roles: []string{"staff"}}
	verdict := RunSemanticReleaseGate(context.Background(), pr, doc, []SemanticProbe{
		{
			Category:           "policy",
			Query:              "refund policy",
			ExpectedSubstrings: []string{"CFO signature"},
		},
	}, ReleaseGatePolicy{MinPassRate: 0.5, MinAvgScore: 50})
	if len(verdict.QueryEntries) != 1 {
		t.Fatalf("expected 1 query entry, got %d", len(verdict.QueryEntries))
	}
	q := verdict.QueryEntries[0]
	if q.MRR > 0 && q.MRR < 1 {
		rank := int(math.Round(1.0 / q.MRR))
		wantNDCG := 1.0 / math.Log2(float64(rank+1))
		if math.Abs(q.NDCG-wantNDCG) > 1e-6 {
			t.Fatalf("expected NDCG=%.6f for rank=%d, got %.6f (mrr=%.6f)", wantNDCG, rank, q.NDCG, q.MRR)
		}
	}
}
