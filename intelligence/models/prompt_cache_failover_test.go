package models

import (
	"context"
	"crypto/sha256"
	"errors"
	"testing"
	"time"

	"github.com/luannt2002/eais/core/contracts"
)

func TestPromptCacheComposeSplitAndStrip(t *testing.T) {
	sys := ComposeSystemPrompt("Static rules.", "Current time: 12:30")
	staticPart, dynamicPart := SplitSystemPrompt(sys)
	if staticPart != "Static rules." || dynamicPart != "Current time: 12:30" {
		t.Fatalf("unexpected split: static=%q dynamic=%q", staticPart, dynamicPart)
	}
	stripped := StripCacheMarker(sys)
	if stripped != "Static rules.\n\nCurrent time: 12:30" {
		t.Fatalf("unexpected stripped: %q", stripped)
	}
}

func TestPromptCachePrefixSHA256Invariance(t *testing.T) {
	staticCorpus := "EAIS Grounded Knowledge Corpus v1\n| SKU | Price |\n| CT-3T | 3.500.000 |\n"
	turn1 := ComposeSystemPrompt(staticCorpus, "user=alice ts=2026-06-01T08:00:00Z trace=tr-111")
	turn2 := ComposeSystemPrompt(staticCorpus, "user=bob ts=2026-06-02T19:45:12Z trace=tr-999")

	p1, d1 := SplitSystemPrompt(turn1)
	p2, d2 := SplitSystemPrompt(turn2)
	if sha256.Sum256([]byte(p1)) != sha256.Sum256([]byte(p2)) {
		t.Fatalf("static prompt prefix SHA-256 drifted across turns/users")
	}
	if d1 == d2 {
		t.Fatalf("dynamic suffixes must remain distinct across turns/users")
	}
}

type stubGateway struct {
	name  string
	calls int
	err   error
	text  string
}

func (s *stubGateway) Name() string { return s.name }
func (s *stubGateway) Generate(_ context.Context, _ Request) (contracts.Draft, error) {
	s.calls++
	if s.err != nil {
		return contracts.Draft{}, s.err
	}
	return contracts.Draft{Text: s.text, Model: s.name}, nil
}

func TestFailoverCircuitBreakerAndBYOKStrict(t *testing.T) {
	if !IsProviderOutage(400, "usage limit exceeded") {
		t.Fatal("expected 400 quota to count as outage")
	}
	if IsProviderOutage(400, "invalid json schema") {
		t.Fatal("expected normal 400 not to count as outage")
	}
	if IsQuickRetryable(0, "context deadline exceeded") {
		t.Fatal("timeout must not quick-retry")
	}

	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	cb := NewProviderCircuitBreaker(60 * time.Second)
	cb.now = func() time.Time { return now }

	primary := &stubGateway{name: "p1", err: contracts.Errorf(contracts.ThirdParty("primary", contracts.KindUnavailable), "HTTP 503 overloaded")}
	backup := &stubGateway{name: "p2", text: "ok from backup"}

	fg := &FailoverGateway{
		Backends: []ProviderBackend{
			{Provider: "primary", Gateway: primary},
			{Provider: "backup", Gateway: backup},
		},
		Breaker: cb,
	}

	draft, err := fg.Generate(context.Background(), Request{Question: "q"})
	if err != nil || draft.Text != "ok from backup" {
		t.Fatalf("expected failover to backup, got %+v, %v", draft, err)
	}
	if !cb.IsOpen("primary") {
		t.Fatal("expected primary circuit breaker to be open")
	}

	draft2, err := fg.Generate(context.Background(), Request{Question: "q2"})
	if err != nil || draft2.Text != "ok from backup" || primary.calls != 1 {
		t.Fatalf("expected primary skipped while open (calls=%d), got %+v, %v", primary.calls, draft2, err)
	}

	byokPrimary := &stubGateway{name: "byok", err: errors.New("HTTP 429 quota exceeded")}
	byokBackup := &stubGateway{name: "platform", text: "should not run"}
	strict := &FailoverGateway{
		Backends: []ProviderBackend{
			{Provider: "byok", Gateway: byokPrimary},
			{Provider: "platform", Gateway: byokBackup},
		},
		BYOKStrict: true,
	}
	if _, err := strict.Generate(context.Background(), Request{Question: "q"}); err == nil || byokBackup.calls != 0 {
		t.Fatalf("BYOKStrict must never fallback to platform backend (backup calls=%d)", byokBackup.calls)
	}
}
