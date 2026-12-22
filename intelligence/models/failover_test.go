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
