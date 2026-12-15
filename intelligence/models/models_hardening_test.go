package models

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/luannt2002/eais/core/contracts"
)

type hardeningStubGateway struct {
	name  string
	delay time.Duration
	draft contracts.Draft
	err   error
}

func (s hardeningStubGateway) Name() string { return s.name }
func (s hardeningStubGateway) Generate(ctx context.Context, _ Request) (contracts.Draft, error) {
	if s.delay > 0 {
		select {
		case <-time.After(s.delay):
		case <-ctx.Done():
			return contracts.Draft{}, ctx.Err()
		}
	}
	return s.draft, s.err
}

func TestModelsHardeningPromptCacheHedgedFailoverAndRefusal(t *testing.T) {
	stripped := StripCacheMarker("static" + CacheBreakMarker + "dynamic")
	if stripped != "static\n\ndynamic" {
		t.Fatalf("StripCacheMarker = %q", stripped)
	}
	singleMsg := []PromptMessage{{Role: "system", Content: "static" + CacheBreakMarker + "dynamic"}}
	split := SplitDynamicAfterHistory(singleMsg, 0)
	if len(split) != 2 || split[0].Content != "static" || split[1].Content != "dynamic" {
		t.Fatalf("SplitDynamicAfterHistory single msg = %+v", split)
	}

	if isGatewayOutage(contracts.Errorf(contracts.ThirdParty("p", contracts.KindBadResponse), "bad json")) {
		t.Fatal("KindBadResponse must NOT trip gateway outage circuit breaker")
	}
	if !isGatewayOutage(contracts.Errorf(contracts.ThirdParty("p", contracts.KindRateLimit), "429")) {
		t.Fatal("KindRateLimit must be treated as gateway outage")
	}
	if !IsQuickRetryable(503, "") || IsQuickRetryable(400, "") {
		t.Fatal("IsQuickRetryable mismatch")
	}

	hedged := &HedgedGateway{
		Primary:    hardeningStubGateway{name: "p", err: contracts.Errorf(contracts.ThirdParty("p", contracts.KindBadResponse), "bad")},
		Backup:     hardeningStubGateway{name: "b", draft: contracts.Draft{Text: "backup"}},
		HedgeDelay: 50 * time.Millisecond,
	}
	if _, err := hedged.Generate(context.Background(), Request{}); err == nil {
		t.Fatal("HedgedGateway must not early-failover to backup on non-outage KindBadResponse")
	}

	hedgedSlow := &HedgedGateway{
		Primary:    hardeningStubGateway{name: "p", delay: 80 * time.Millisecond, draft: contracts.Draft{Text: "slow"}},
		Backup:     hardeningStubGateway{name: "b", delay: 5 * time.Millisecond, draft: contracts.Draft{Text: "fast-backup"}},
		HedgeDelay: 10 * time.Millisecond,
	}
	d, err := hedgedSlow.Generate(context.Background(), Request{})
	if err != nil || d.Text != "fast-backup" {
		t.Fatalf("HedgedGateway expected fast-backup, got %+v, err=%v", d, err)
	}

	cctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := hedgedSlow.Generate(cctx, Request{}); err == nil {
		t.Fatal("HedgedGateway must respect canceled context")
	}

	cb := NewProviderCircuitBreaker(time.Minute)
	fg := &FailoverGateway{
		Backends: []ProviderBackend{{Provider: "p1", Gateway: hardeningStubGateway{name: "p1", draft: contracts.Draft{Text: "ok"}}}},
		Breaker:  cb,
	}
	if fg.Name() != "p1" {
		t.Fatalf("FailoverGateway.Name = %q, want p1", fg.Name())
	}
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			cb.Trip("p-conc")
			_ = cb.IsOpen("p-conc")
			cb.Reset("p-conc")
		}()
	}
	wg.Wait()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"content":     []map[string]any{{"type": "text", "text": `{"answer":"","evidence_ids":[]}`}},
			"stop_reason": "end_turn",
		})
	}))
	defer srv.Close()

	if SystemPrompt() == "" {
		t.Fatal("SystemPrompt must be non-empty")
	}
	m := &Messages{Provider: "test", BaseURL: srv.URL, Model: "m1", MaxTokens: 64, Client: srv.Client()}
	refusedDraft, err := m.Generate(context.Background(), Request{Question: "q"})
	if err != nil || !refusedDraft.Refused {
		t.Fatalf("Messages.Generate empty JSON answer must set Draft.Refused=true, got %+v, err=%v", refusedDraft, err)
	}
	m.Reset()
}

func TestMain(m *testing.M) {
	if os.Getenv("EAIS_EGRESS_SSRF_GUARD") == "" {
		_ = os.Setenv("EAIS_EGRESS_SSRF_GUARD", "0")
	}
	os.Exit(m.Run())
}

func TestDefaultEgressClientReuseAndNilGatewayGuards(t *testing.T) {
	t.Setenv("EAIS_EGRESS_SSRF_GUARD", "")
	if !ssrfGuardEnabled() || defaultEgressClient(60*time.Second) != sharedSafeClient {
		t.Fatal("EAIS_EGRESS_SSRF_GUARD must default to fail-closed (enabled)")
	}
	t.Setenv("EAIS_EGRESS_SSRF_GUARD", "false")
	if ssrfGuardEnabled() {
		t.Fatal("EAIS_EGRESS_SSRF_GUARD=false must disable guard")
	}
	t.Setenv("EAIS_EGRESS_SSRF_GUARD", "0")
	if a, b := defaultEgressClient(600*time.Second), defaultEgressClient(600*time.Second); a != b {
		t.Fatal("defaultEgressClient(600s) plain must reuse shared client")
	}
	t.Setenv("EAIS_EGRESS_SSRF_GUARD", "1")
	if a, b := defaultEgressClient(600*time.Second), defaultEgressClient(600*time.Second); a != b {
		t.Fatal("defaultEgressClient(600s) safe must reuse shared client")
	}

	var nilFailover *FailoverGateway
	if nilFailover.Name() != "" {
		t.Fatalf("nil FailoverGateway.Name = %q", nilFailover.Name())
	}
	if _, err := nilFailover.Generate(context.Background(), Request{}); contracts.FaultOf(err) != contracts.FaultCode {
		t.Fatalf("nil FailoverGateway.Generate err = %v", err)
	}
	strictNil := &FailoverGateway{Backends: []ProviderBackend{{Provider: "p1"}}, BYOKStrict: true}
	if _, err := strictNil.Generate(context.Background(), Request{}); contracts.FaultOf(err) != contracts.FaultCode {
		t.Fatalf("BYOKStrict nil backend err = %v", err)
	}
	skipNil := &FailoverGateway{
		Backends: []ProviderBackend{
			{Provider: "p0"},
			{Provider: "p1", Gateway: hardeningStubGateway{name: "p1", draft: contracts.Draft{Text: "ok"}}},
		},
	}
	if d, err := skipNil.Generate(context.Background(), Request{}); err != nil || d.Text != "ok" {
		t.Fatalf("skip nil backend = %+v, err=%v", d, err)
	}
	allNil := &FailoverGateway{Backends: []ProviderBackend{{Provider: "p0"}}}
	if _, err := allNil.Generate(context.Background(), Request{}); contracts.FaultOf(err) != contracts.FaultCode {
		t.Fatalf("all nil backends err = %v", err)
	}
	var nilHedged *HedgedGateway
	if _, err := nilHedged.Generate(context.Background(), Request{}); contracts.FaultOf(err) != contracts.FaultCode {
		t.Fatalf("nil HedgedGateway.Generate err = %v", err)
	}
}
