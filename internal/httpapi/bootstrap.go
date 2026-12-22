package httpapi

import (
	"context"
	"log/slog"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/data/ingestion"
	"github.com/luannt2002/eais/execution/approvals"
	"github.com/luannt2002/eais/internal/runtime"
	"github.com/luannt2002/eais/observability/traces"
)

type serverStores struct {
	jobs      *ingestion.JobRegistry
	approvals approvals.Store
	audit     traces.AuditChainStore
	failures  *traces.FailureRecorder
}

func initServerStores(a *runtime.App, log *slog.Logger) (serverStores, error) {
	st, err := runtime.InitServerStores(a, log)
	if err != nil {
		return serverStores{}, err
	}
	return serverStores{
		jobs:      st.Jobs,
		approvals: st.Approvals,
		audit:     st.Audit,
		failures:  st.Failures,
	}, nil
}

func (s *server) recordAudit(ctx context.Context, tenantID contracts.TenantID, eventID, action string, payload map[string]any, at time.Time) {
	if s.auditChain == nil {
		return
	}
	if _, err := s.auditChain.Append(ctx, tenantID, eventID, action, payload, at); err != nil && s.log != nil {
		s.log.Error("audit chain append failed", "tenant", tenantID, "action", action, "event_id", eventID, "err", traces.Sanitize(err.Error()))
	}
}

func (s *server) persist(ctx context.Context, pr contracts.Principal, rec traces.Record, acc *runtime.UsageAcc) error {
	sctx, cancel := context.WithTimeout(context.WithoutCancel(contracts.WithTenant(ctx, pr.TenantID)), saveTimeout)
	defer cancel()
	if err := retry(sctx, func() error { _, err := s.st.SaveDecision(sctx, rec); return err }); err != nil {
		s.cnt.TraceSaveFailed.Add(1)
		fault, msg := traces.SanitizeError(err)
		s.log.Error("KHÔNG lưu được vết",
			"event", "trace_persist_fallback",
			"trace_id", rec.Decision.TraceID,
			"tenant", pr.TenantID,
			"principal", pr.ID,
			"route", rec.Decision.Route,
			"outcome", rec.Decision.Outcome,
			"total_ms", rec.TotalMs,
			"fault", fault,
			"lỗi", msg,
		)
		return err
	}
	if acc == nil {
		acc = &runtime.UsageAcc{}
	}
	modelName := s.app.Model.Name
	if target, ok := s.appFor(pr); ok && target.Model != nil {
		modelName = target.Model.Name
	}
	u := acc.Record(rec.Decision.TraceID, modelName)
	if err := retry(sctx, func() error { _, err := s.st.SaveUsage(sctx, u); return err }); err != nil {
		s.cnt.UsageSaveFailed.Add(1)
		fault, msg := traces.SanitizeError(err)
		s.log.Error("KHÔNG lưu được usage",
			"event", "usage_persist_fallback",
			"trace_id", u.TraceID,
			"tenant", pr.TenantID,
			"principal", pr.ID,
			"model", u.Model,
			"calls", u.Calls,
			"input_tokens", u.Tokens.InputTokens,
			"output_tokens", u.Tokens.OutputTokens,
			"cache_read", u.Tokens.CacheRead,
			"cache_write", u.Tokens.CacheWrite,
			"fault", fault,
			"lỗi", msg,
		)
	}
	s.recordTenantTokenUsage(sctx, pr, int64(u.Tokens.InputTokens+u.Tokens.OutputTokens))
	return nil
}

func retry(ctx context.Context, fn func() error) error {
	var err error
	for attempt := 1; attempt <= 3; attempt++ {
		if err = fn(); err == nil || !contracts.Retryable(err) {
			return err
		}
		select {
		case <-ctx.Done():
			return err
		case <-time.After(time.Duration(attempt) * 50 * time.Millisecond):
		}
	}
	return err
}
