package models

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/luannt2002/eais/core/contracts"
)

type delayedFailoverGateway struct {
	delay time.Duration
	model string
}

func (g delayedFailoverGateway) Generate(ctx context.Context, _ Request) (contracts.Draft, error) {
	select {
	case <-time.After(g.delay):
		return contracts.Draft{Text: "ok", Model: g.model}, nil
	case <-ctx.Done():
		return contracts.Draft{}, ctx.Err()
	}
}

func TestFailoverGatewaySlicesTimeoutBudgetForFallback(t *testing.T) {
	gw := &FailoverGateway{
		Breaker: NewProviderCircuitBreaker(time.Minute),
		Backends: []ProviderBackend{
			{Provider: "primary-p", Gateway: delayedFailoverGateway{delay: 500 * time.Millisecond, model: "m-primary"}},
			{Provider: "fallback-p", Gateway: delayedFailoverGateway{delay: 10 * time.Millisecond, model: "m-fallback"}},
		},
	}
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()

	draft, err := gw.Generate(ctx, Request{})
	if err != nil {
		t.Fatalf("expected fallback to succeed within parent deadline, got %v", err)
	}
	if !strings.Contains(draft.Model, "failover:fallback-p") {
		t.Fatalf("expected failover model annotation, got %q", draft.Model)
	}
	if !gw.Breaker.IsOpen("primary-p") {
		t.Fatal("expected primary circuit breaker to trip after slice timeout")
	}
}

func TestBackendAttemptContextCapsPrimaryAt30s(t *testing.T) {
	parent, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()

	attemptCtx, attemptCancel := backendAttemptContext(parent, 0, 2)
	defer attemptCancel()
	dl, ok := attemptCtx.Deadline()
	if !ok {
		t.Fatal("expected deadline on primary attempt context")
	}
	rem := time.Until(dl)
	if rem > 31*time.Second || rem < 28*time.Second {
		t.Fatalf("expected primary attempt timeout capped near 30s (not 72s), got %s", rem)
	}
}

type hangingFailoverGateway struct {
	entered chan struct{}
	calls   int
}

func (g *hangingFailoverGateway) Generate(ctx context.Context, _ Request) (contracts.Draft, error) {
	g.calls++
	if g.entered != nil {
		select {
		case g.entered <- struct{}{}:
		default:
		}
	}
	<-ctx.Done()
	return contracts.Draft{}, contracts.Errorf(contracts.ThirdParty("primary", contracts.KindUnavailable), "upstream stalled")
}

func TestStudyCase_PrimaryLLMHangsBeyondBudget_FallbackStillAnswers(t *testing.T) {
	primary := &hangingFailoverGateway{}
	fallback := &stubGateway{name: "fallback", text: "Doanh thu HN tháng 12: 1.250.000.000 đ"}
	gw := &FailoverGateway{
		Breaker: NewProviderCircuitBreaker(time.Minute),
		Backends: []ProviderBackend{
			{Provider: "primary-p", Gateway: primary},
			{Provider: "fallback-p", Gateway: fallback},
		},
	}
	ctx, cancel := context.WithTimeout(context.Background(), 400*time.Millisecond)
	defer cancel()

	draft, err := gw.Generate(ctx, Request{Question: "doanh thu chi nhanh thang nay"})
	if err != nil {
		t.Fatalf("hung primary must not fail the turn when a fallback exists: %v", err)
	}
	if !strings.Contains(draft.Text, "1.250.000.000") || !strings.Contains(draft.Model, "failover:fallback-p") {
		t.Fatalf("fallback answer not served: %+v", draft)
	}
	if !gw.Breaker.IsOpen("primary-p") || gw.Breaker.IsOpen("fallback-p") {
		t.Fatal("only the hung primary may be tripped")
	}

	ctx2, cancel2 := context.WithTimeout(context.Background(), 400*time.Millisecond)
	defer cancel2()
	if _, err := gw.Generate(ctx2, Request{Question: "again"}); err != nil {
		t.Fatalf("second turn: %v", err)
	}
	if primary.calls != 1 || fallback.calls != 2 {
		t.Fatalf("open breaker must route straight to fallback, primary=%d fallback=%d", primary.calls, fallback.calls)
	}
}

func TestStudyCase_ClientCancelDuringLLM_DoesNotTripBreaker(t *testing.T) {
	primary := &hangingFailoverGateway{entered: make(chan struct{}, 1)}
	fallback := &stubGateway{name: "fallback", text: "must not run"}
	gw := &FailoverGateway{
		Breaker: NewProviderCircuitBreaker(time.Minute),
		Backends: []ProviderBackend{
			{Provider: "primary-p", Gateway: primary},
			{Provider: "fallback-p", Gateway: fallback},
		},
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, err := gw.Generate(ctx, Request{Question: "q"})
		done <- err
	}()
	<-primary.entered
	cancel()
	err := <-done
	if err == nil {
		t.Fatal("canceled turn must return an error")
	}
	if gw.Breaker.IsOpen("primary-p") {
		t.Fatal("client disconnect must not trip the provider breaker")
	}
	if fallback.calls != 0 {
		t.Fatalf("client disconnect must not spend a fallback call, got %d", fallback.calls)
	}
}
