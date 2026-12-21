package httpapi

import (
	"context"
	"fmt"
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

func initServerStores(a *runtime.App, log *slog.Logger) (serverStores, error) {
	var failures *traces.FailureRecorder
	if fwPath := strings.TrimSpace(os.Getenv("EAIS_FAILURE_FLYWHEEL_PATH")); fwPath != "" {
		rec, _, fErr := runtime.OpenFailureRecorderFromEnv(fwPath, a.DLP)
		if fErr != nil {
			if log != nil {
				log.Error("failed to initialize failure flywheel recorder", "err", traces.Sanitize(fErr.Error()))
			}
			return serverStores{}, fmt.Errorf("init failure flywheel recorder: %w", fErr)
		}
		failures = rec
	}

	var jobs *ingestion.JobRegistry
	if jobPath := strings.TrimSpace(os.Getenv("EAIS_JOBS_STATE_PATH")); jobPath != "" {
		fStore, jErr := ingestion.NewFileJobStore(jobPath)
		if jErr != nil {
			if log != nil {
				log.Error("failed to open persistent file job store", "err", traces.Sanitize(jErr.Error()))
			}
			return serverStores{}, fmt.Errorf("init file job store: %w", jErr)
		}
		pReg, pErr := ingestion.NewPersistentJobRegistry(1024, fStore)
		if pErr != nil {
			if log != nil {
				log.Error("failed to wrap persistent file job registry", "err", traces.Sanitize(pErr.Error()))
			}
			return serverStores{}, fmt.Errorf("init persistent file job registry: %w", pErr)
		}
		jobs = pReg
	} else if pgSt, ok := any(a.Store).(*pgstore.Store); ok {
		pgJobs, jErr := pgstore.NewPGJobStore(pgSt, contracts.TenantID(a.TenantID()))
		if jErr != nil {
			if log != nil {
				log.Error("failed to open PostgreSQL job store", "err", traces.Sanitize(jErr.Error()))
			}
			return serverStores{}, fmt.Errorf("init PostgreSQL job store: %w", jErr)
		}
		pReg, pErr := ingestion.NewPersistentJobRegistry(1024, pgJobs)
		if pErr != nil {
			if log != nil {
				log.Error("failed to wrap PostgreSQL job registry", "err", traces.Sanitize(pErr.Error()))
			}
			return serverStores{}, fmt.Errorf("init PostgreSQL job registry: %w", pErr)
		}
		jobs = pReg
	} else {
		jobs = ingestion.NewJobRegistry(1024)
	}

	var approvalStore approvals.Store
	var auditStore traces.AuditChainStore
	if pgSt, ok := any(a.Store).(*pgstore.Store); ok {
		pgApr, err := pgstore.NewPGApprovalStore(pgSt)
		if err != nil {
			if log != nil {
				log.Error("failed to initialize PostgreSQL approval store", "err", traces.Sanitize(err.Error()))
			}
			return serverStores{}, fmt.Errorf("init PostgreSQL approval store: %w", err)
		}
		approvalStore = pgApr
		pgAud, err := pgstore.NewPGAuditChainStore(pgSt)
		if err != nil {
			if log != nil {
				log.Error("failed to initialize PostgreSQL audit chain store", "err", traces.Sanitize(err.Error()))
			}
			return serverStores{}, fmt.Errorf("init PostgreSQL audit chain store: %w", err)
		}
		auditStore = pgAud
	} else {
		approvalStore = approvals.NewMemoryStore(1024)
		auditStore = traces.NewMemoryAuditChainStore(2048)
	}
	return serverStores{
		jobs:      jobs,
		approvals: approvalStore,
		audit:     auditStore,
		failures:  failures,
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
