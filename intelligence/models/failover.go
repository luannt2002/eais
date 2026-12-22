package models

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/luannt2002/eais/core/contracts"
)

var (
	quotaOutageRe = regexp.MustCompile(`(?i)quota|rate.?limit|usage.?limit|spending.?limit|insufficient|credit|balance|exceeded`)
	timeoutErrRe  = regexp.MustCompile(`(?i)timeout|timed.?out|deadline.?exceeded|context.?canceled|aborted`)
	transientRe   = regexp.MustCompile(`(?i)econnreset|econnrefused|eof|connection.?reset|temporarily.?unavailable|overloaded|bad.?gateway|service.?unavailable`)
)

func IsProviderOutage(status int, errMsg string) bool {
	if status == 401 || status == 402 || status == 403 || status == 408 || status == 429 || status >= 500 {
		return true
	}
	if status == 400 && quotaOutageRe.MatchString(errMsg) {
		return true
	}
	return status == 0 && (timeoutErrRe.MatchString(errMsg) || transientRe.MatchString(errMsg))
}

func IsQuickRetryable(status int, errMsg string) bool {
	if timeoutErrRe.MatchString(errMsg) || quotaOutageRe.MatchString(errMsg) {
		return false
	}
	if status == 429 || status >= 500 {
		return true
	}
	return status == 0 && transientRe.MatchString(errMsg)
}

type ProviderCircuitBreaker struct {
	mu       sync.RWMutex
	cooldown time.Duration
	now      func() time.Time
	downTil  map[string]time.Time
}

func NewProviderCircuitBreaker(cooldown time.Duration) *ProviderCircuitBreaker {
	if cooldown <= 0 {
		cooldown = 60 * time.Second
	}
	return &ProviderCircuitBreaker{
		cooldown: cooldown,
		now:      time.Now,
		downTil:  make(map[string]time.Time),
	}
}

func (cb *ProviderCircuitBreaker) IsOpen(provider string) bool {
	cb.mu.RLock()
	until, ok := cb.downTil[provider]
	cb.mu.RUnlock()
	if !ok {
		return false
	}
	return cb.now().Before(until)
}

func (cb *ProviderCircuitBreaker) Trip(provider string) {
	cb.mu.Lock()
	cb.downTil[provider] = cb.now().Add(cb.cooldown)
	cb.mu.Unlock()
}

func (cb *ProviderCircuitBreaker) Reset(provider string) {
	cb.mu.Lock()
	delete(cb.downTil, provider)
	cb.mu.Unlock()
}

type ProviderBackend struct {
	Provider string
	Gateway  Gateway
}

type FailoverGateway struct {
	Backends   []ProviderBackend
	Breaker    *ProviderCircuitBreaker
	Router     *AdaptiveLatencyRouter
	BYOKStrict bool
}

const maxPrimaryAttemptTimeout = 30 * time.Second

func backendAttemptContext(parent context.Context, idx, total int) (context.Context, context.CancelFunc) {
	if idx >= total-1 {
		return parent, func() {}
	}
	deadline, ok := parent.Deadline()
	if !ok {
		return parent, func() {}
	}
	rem := time.Until(deadline)
	if rem <= 50*time.Millisecond {
		return parent, func() {}
	}
	slice := rem * 60 / 100
	if slice > maxPrimaryAttemptTimeout {
		slice = maxPrimaryAttemptTimeout
	}
	if slice < 25*time.Millisecond {
		slice = 25 * time.Millisecond
	}
	return context.WithTimeout(parent, slice)
}

func (f *FailoverGateway) Name() string {
	if f == nil || len(f.Backends) == 0 {
		return ""
	}
	return f.Backends[0].Provider
}

func (f *FailoverGateway) Generate(ctx context.Context, req Request) (contracts.Draft, error) {
	if f == nil || len(f.Backends) == 0 {
		return contracts.Draft{}, contracts.Errorf(contracts.FaultCode, "failover gateway has no configured backends")
	}
	if f.BYOKStrict {
		if f.Backends[0].Gateway == nil {
			return contracts.Draft{}, contracts.Errorf(contracts.FaultCode, "failover gateway primary backend is nil")
		}
		return f.Backends[0].Gateway.Generate(ctx, req)
	}
	order := f.orderedBackends()
	var lastErr error
	for i, b := range order {
		if b.Gateway == nil {
			continue
		}
		attemptCtx, attemptCancel := backendAttemptContext(ctx, i, len(order))
		t0 := time.Now()
		draft, err := b.Gateway.Generate(attemptCtx, req)
		attemptTimedOut := attemptCtx.Err() != nil && ctx.Err() == nil
		attemptCancel()
		if err == nil {
			if f.Breaker != nil {
				f.Breaker.Reset(b.Provider)
			}
			if f.Router != nil {
				f.Router.Observe(b.Provider, time.Since(t0))
			}
			if i > 0 && !strings.Contains(draft.Model, "(failover") {
				draft.Model += " (failover:" + b.Provider + ")"
			}
			return draft, nil
		}
		lastErr = err
		if ctx.Err() != nil {
			return contracts.Draft{}, err
		}
		if !attemptTimedOut && !isGatewayOutage(err) {
			return contracts.Draft{}, err
		}
		if f.Breaker != nil {
			f.Breaker.Trip(b.Provider)
		}
	}
	if lastErr == nil {
		return contracts.Draft{}, contracts.Errorf(contracts.FaultCode, "failover gateway has no usable backends")
	}
	return contracts.Draft{}, lastErr
}

func (f *FailoverGateway) orderedBackends() []ProviderBackend {
	if len(f.Backends) <= 1 {
		return f.Backends
	}
	if f.Router != nil {
		byName := make(map[string][]ProviderBackend, len(f.Backends))
		names := make([]string, 0, len(f.Backends))
		for _, b := range f.Backends {
			if _, seen := byName[b.Provider]; !seen {
				names = append(names, b.Provider)
			}
			byName[b.Provider] = append(byName[b.Provider], b)
		}
		ranked := f.Router.Rank(names, f.Breaker)
		out := make([]ProviderBackend, 0, len(f.Backends))
		for _, name := range ranked {
			out = append(out, byName[name]...)
		}
		return out
	}
	if f.Breaker == nil {
		return f.Backends
	}
	healthy := make([]ProviderBackend, 0, len(f.Backends))
	cooling := make([]ProviderBackend, 0, len(f.Backends))
	for _, b := range f.Backends {
		if f.Breaker.IsOpen(b.Provider) {
			cooling = append(cooling, b)
		} else {
			healthy = append(healthy, b)
		}
	}
	return append(healthy, cooling...)
}

func isGatewayOutage(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.Canceled) {
		return false
	}
	label := contracts.FaultOf(err)
	if strings.HasPrefix(label, "infra:") {
		return true
	}
	if strings.HasPrefix(label, "third_party:") && !strings.HasSuffix(label, ":"+contracts.KindBadResponse) {
		return true
	}
	msg := err.Error()
	return IsProviderOutage(0, msg) || quotaOutageRe.MatchString(msg) || strings.Contains(msg, "HTTP 5") || strings.Contains(msg, "HTTP 429")
}
