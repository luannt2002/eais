package runtime

import (
	"context"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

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

func TestAnswerFallbackFailFastOnConfigAndAccountErrors(t *testing.T) {
	ev := []contracts.Evidence{{ID: "D#1", Text: "policy text"}}
	failFastCases := []struct {
		name string
		err  error
	}{
		{"fault code config error", contracts.Errorf(contracts.FaultCode, "invalid model name")},
		{"http 401 unauthorized", contracts.Errorf(contracts.ThirdParty("chat_completions", "http_401"), "invalid api key")},
		{"http 402 payment required", contracts.Errorf(contracts.ThirdParty("chat_completions", "http_402"), "insufficient credits")},
		{"http 403 forbidden", contracts.Errorf(contracts.ThirdParty("chat_completions", "http_403"), "access denied")},
	}
	for _, tc := range failFastCases {
		t.Run(tc.name, func(t *testing.T) {
			fb := AnswerFallback{
				Model:  &stubResilientGateway{name: "llm", err: tc.err},
				Budget: AnswerBudget,
				Log:    slog.New(slog.DiscardHandler),
			}
			_, err := fb.Generate(context.Background(), models.Request{Question: "what is policy?", Evidence: ev})
			if err == nil {
				t.Fatalf("expected fail-fast error for %s, got nil (extractive fallback)", tc.name)
			}
			if status := contracts.HTTPStatus(err); status != http.StatusBadGateway && status != http.StatusServiceUnavailable {
				t.Fatalf("expected 502/503 HTTP status for %s, got %d (%v)", tc.name, status, err)
			}
		})
	}
}

func TestAnswerFallbackAllowsExtractiveOnTransientAndSecret(t *testing.T) {
	ev := []contracts.Evidence{{ID: "D#1", Text: "policy text"}}
	transientCases := []struct {
		name string
		err  error
	}{
		{"rate limit 429", contracts.Errorf(contracts.ThirdParty("chat_completions", contracts.KindRateLimit), "429")},
		{"unavailable 503", contracts.Errorf(contracts.ThirdParty("chat_completions", contracts.KindUnavailable), "503")},
		{"timeout", contracts.Errorf(contracts.ThirdParty("chat_completions", contracts.KindTimeout), "timeout")},
	}
	for _, tc := range transientCases {
		t.Run(tc.name, func(t *testing.T) {
			fb := AnswerFallback{
				Model:  &stubResilientGateway{name: "llm", err: tc.err},
				Budget: AnswerBudget,
				Log:    slog.New(slog.DiscardHandler),
			}
			d, err := fb.Generate(context.Background(), models.Request{Question: "what is policy?", Evidence: ev})
			if err != nil {
				t.Fatalf("expected extractive fallback for transient %s, got err: %v", tc.name, err)
			}
			if !strings.Contains(d.Model, "extractive") {
				t.Fatalf("expected extractive model name, got %q", d.Model)
			}
		})
	}

	secretCases := []struct {
		name   string
		req    models.Request
		budget time.Duration
	}{
		{"secret flag with nil logger", models.Request{Question: "what is policy?", Evidence: ev, Secret: true}, AnswerBudget},
		{"secret in evidence with nil logger", models.Request{Question: "what is policy?", Evidence: []contracts.Evidence{{ID: "D#1", Text: "token sk-or-v1-1234567890abcdef1234567890abcdef"}}}, AnswerBudget},
		{"exhausted budget with nil logger", models.Request{Question: "what is policy?", Evidence: ev}, 0},
	}
	for _, tc := range secretCases {
		t.Run(tc.name, func(t *testing.T) {
			gw := &stubResilientGateway{name: "llm", text: "should not be called"}
			fb := AnswerFallback{
				Model:  gw,
				Budget: tc.budget,
				Log:    nil,
			}
			d, err := fb.Generate(context.Background(), tc.req)
			if err != nil {
				t.Fatalf("expected extractive fallback for %s, got err: %v", tc.name, err)
			}
			if gw.calls != 0 {
				t.Fatalf("expected 0 upstream LLM calls for %s, got %d", tc.name, gw.calls)
			}
			if !strings.Contains(d.Model, "extractive") {
				t.Fatalf("expected extractive model name for %s, got %q", tc.name, d.Model)
			}
		})
	}
}
