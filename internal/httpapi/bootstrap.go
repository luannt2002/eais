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
