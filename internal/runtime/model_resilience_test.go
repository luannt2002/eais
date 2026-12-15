package runtime

import (
	"context"
	"strings"
	"testing"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/intelligence/models"
)

type stubResilientGateway struct {
	name  string
	calls int
	err   error
	text  string
}

func (s *stubResilientGateway) Name() string { return s.name }

func (s *stubResilientGateway) Generate(_ context.Context, _ models.Request) (contracts.Draft, error) {
	s.calls++
	if s.err != nil {
		return contracts.Draft{}, s.err
	}
	return contracts.Draft{Text: s.text, Model: s.name}, nil
}

func TestBuildResilientAnswererFailoverAndCircuitBreaker(t *testing.T) {
	primary := &stubResilientGateway{
		name: "primary-llm",
		err:  contracts.Errorf("third_party:primary:http_503", "upstream HTTP 503 service unavailable"),
	}
	backup := &stubResilientGateway{
		name: "backup-llm",
		text: "Trả lời an toàn từ model dự phòng.",
	}

	gw := BuildResilientAnswerer(
		models.ProviderBackend{Provider: primary.name, Gateway: primary},
		models.ProviderBackend{Provider: backup.name, Gateway: backup},
	)

	d1, err := gw.Generate(context.Background(), models.Request{Question: "test"})
	if err != nil {
		t.Fatalf("first call expected failover success, got err: %v", err)
	}
	if d1.Text != backup.text || !strings.Contains(d1.Model, "failover:backup-llm") {
		t.Fatalf("unexpected failover draft: %+v", d1)
	}
	if primary.calls != 1 || backup.calls != 1 {
		t.Fatalf("expected 1 primary + 1 backup call, got primary=%d backup=%d", primary.calls, backup.calls)
	}

	d2, err := gw.Generate(context.Background(), models.Request{Question: "test 2"})
	if err != nil {
		t.Fatalf("second call failed: %v", err)
	}
	if d2.Text != backup.text {
		t.Fatalf("expected backup text, got %q", d2.Text)
	}
	if primary.calls != 1 || backup.calls != 2 {
		t.Fatalf("circuit breaker should bypass tripped primary on second call; got primary=%d backup=%d", primary.calls, backup.calls)
	}
}

func TestApplyTenantRAGOverrides(t *testing.T) {
	base := EnterpriseRAGConfig{CRAGEnabled: false}
	got := ApplyTenantRAGOverrides(base, map[string]any{
		"rag": map[string]any{
			"crag_enabled":       true,
			"retrieval_strategy": "adaptive",
		},
	})
	if !got.CRAGEnabled || string(got.RetrievalStrategy) != "AUTO" {
		t.Fatalf("expected CRAGEnabled=true and AUTO strategy, got %+v", got)
	}
}
