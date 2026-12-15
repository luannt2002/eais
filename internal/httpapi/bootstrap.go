package httpapi

import (
	"context"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/data/ingestion"
	"github.com/luannt2002/eais/execution/approvals"
	"github.com/luannt2002/eais/internal/runtime"
	"github.com/luannt2002/eais/observability/traces"
	"github.com/luannt2002/eais/platform/pgstore"
)

type serverStores struct {
	jobs      *ingestion.JobRegistry
	approvals approvals.Store
	audit     traces.AuditChainStore
	failures  *traces.FailureRecorder
}

func initServerStores(a *runtime.App, log *slog.Logger) serverStores {
	var failures *traces.FailureRecorder
	if fwPath := os.Getenv("EAIS_FAILURE_FLYWHEEL_PATH"); fwPath != "" {
		rec, _, fErr := runtime.OpenFailureRecorderFromEnv(fwPath, a.DLP)
		if fErr != nil && log != nil {
			log.Error("failed to initialize failure flywheel recorder", "err", traces.Sanitize(fErr.Error()))
		} else {
			failures = rec
		}
	}
	jobs := ingestion.NewJobRegistry(1024)
	if jobPath := strings.TrimSpace(os.Getenv("EAIS_JOBS_STATE_PATH")); jobPath != "" {
		fStore, jErr := ingestion.NewFileJobStore(jobPath)
		if jErr != nil {
			if log != nil {
				log.Error("failed to open persistent file job store", "err", traces.Sanitize(jErr.Error()))
			}
		} else if pReg, pErr := ingestion.NewPersistentJobRegistry(1024, fStore); pErr != nil {
			if log != nil {
				log.Error("failed to wrap persistent file job registry", "err", traces.Sanitize(pErr.Error()))
			}
		} else {
			jobs = pReg
		}
	} else if pgSt, ok := any(a.Store).(*pgstore.Store); ok {
		pgJobs, jErr := pgstore.NewPGJobStore(pgSt, contracts.TenantID(a.TenantID()))
		if jErr != nil {
			if log != nil {
				log.Error("failed to open PostgreSQL job store", "err", traces.Sanitize(jErr.Error()))
			}
		} else if pReg, pErr := ingestion.NewPersistentJobRegistry(1024, pgJobs); pErr != nil {
			if log != nil {
				log.Error("failed to wrap PostgreSQL job registry", "err", traces.Sanitize(pErr.Error()))
			}
		} else {
			jobs = pReg
		}
	}

	var approvalStore approvals.Store = approvals.NewMemoryStore(1024)
	var auditStore traces.AuditChainStore = traces.NewMemoryAuditChainStore(2048)
	if pgSt, ok := any(a.Store).(*pgstore.Store); ok {
		if pgApr, err := pgstore.NewPGApprovalStore(pgSt); err != nil {
			if log != nil {
				log.Error("failed to initialize PostgreSQL approval store", "err", traces.Sanitize(err.Error()))
			}
		} else {
			approvalStore = pgApr
		}
		if pgAud, err := pgstore.NewPGAuditChainStore(pgSt); err != nil {
			if log != nil {
				log.Error("failed to initialize PostgreSQL audit chain store", "err", traces.Sanitize(err.Error()))
			}
		} else {
			auditStore = pgAud
		}
	}
	return serverStores{
		jobs:      jobs,
		approvals: approvalStore,
		audit:     auditStore,
		failures:  failures,
	}
}

func (s *server) recordAudit(ctx context.Context, tenantID contracts.TenantID, eventID, action string, payload map[string]any, at time.Time) {
	if s.auditChain == nil {
		return
	}
	if _, err := s.auditChain.Append(ctx, tenantID, eventID, action, payload, at); err != nil && s.log != nil {
		s.log.Error("audit chain append failed", "tenant", tenantID, "action", action, "event_id", eventID, "err", traces.Sanitize(err.Error()))
	}
}
