package runtime

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/data/ingestion"
	"github.com/luannt2002/eais/execution/approvals"
	pgstore "github.com/luannt2002/eais/internal/store/pg"
	"github.com/luannt2002/eais/observability/traces"
)

type ServerStores struct {
	Jobs      *ingestion.JobRegistry
	Approvals approvals.Store
	Audit     traces.AuditChainStore
	Failures  *traces.FailureRecorder
}

func InitServerStores(a *App, log *slog.Logger) (ServerStores, error) {
	var failures *traces.FailureRecorder
	if fwPath := strings.TrimSpace(os.Getenv("EAIS_FAILURE_FLYWHEEL_PATH")); fwPath != "" {
		rec, _, fErr := OpenFailureRecorderFromEnv(fwPath, a.DLP)
		if fErr != nil {
			if log != nil {
				log.Error("failed to initialize failure flywheel recorder", "err", traces.Sanitize(fErr.Error()))
			}
			return ServerStores{}, fmt.Errorf("init failure flywheel recorder: %w", fErr)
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
			return ServerStores{}, fmt.Errorf("init file job store: %w", jErr)
		}
		pReg, pErr := ingestion.NewPersistentJobRegistry(1024, fStore)
		if pErr != nil {
			if log != nil {
				log.Error("failed to wrap persistent file job registry", "err", traces.Sanitize(pErr.Error()))
			}
			return ServerStores{}, fmt.Errorf("init persistent file job registry: %w", pErr)
		}
		jobs = pReg
	} else if pgSt, ok := any(a.Store).(*pgstore.Store); ok {
		pgJobs, jErr := pgstore.NewPGJobStore(pgSt, contracts.TenantID(a.TenantID()))
		if jErr != nil {
			if log != nil {
				log.Error("failed to open PostgreSQL job store", "err", traces.Sanitize(jErr.Error()))
			}
			return ServerStores{}, fmt.Errorf("init PostgreSQL job store: %w", jErr)
		}
		pReg, pErr := ingestion.NewPersistentJobRegistry(1024, pgJobs)
		if pErr != nil {
			if log != nil {
				log.Error("failed to wrap PostgreSQL job registry", "err", traces.Sanitize(pErr.Error()))
			}
			return ServerStores{}, fmt.Errorf("init PostgreSQL job registry: %w", pErr)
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
			return ServerStores{}, fmt.Errorf("init PostgreSQL approval store: %w", err)
		}
		approvalStore = pgApr
		pgAud, err := pgstore.NewPGAuditChainStore(pgSt)
		if err != nil {
			if log != nil {
				log.Error("failed to initialize PostgreSQL audit chain store", "err", traces.Sanitize(err.Error()))
			}
			return ServerStores{}, fmt.Errorf("init PostgreSQL audit chain store: %w", err)
		}
		auditStore = pgAud
	} else {
		approvalStore = approvals.NewMemoryStore(1024)
		auditStore = traces.NewMemoryAuditChainStore(2048)
	}
	return ServerStores{
		Jobs:      jobs,
		Approvals: approvalStore,
		Audit:     auditStore,
		Failures:  failures,
	}, nil
}

func HasPGMultiPodStores(st Store, jobsStatePath string) (hasPGConfirm, hasPGJobs bool) {
	if pg, ok := any(st).(interface{ ConfirmTokenStore() approvals.TokenStore }); ok && pg.ConfirmTokenStore() != nil {
		hasPGConfirm = true
	}
	if strings.TrimSpace(jobsStatePath) == "" {
		_, hasPGJobs = any(st).(*pgstore.Store)
	}
	return hasPGConfirm, hasPGJobs
}

func ResolveConfirmTokenStore(st Store) (approvals.TokenStore, error) {
	if pg, ok := any(st).(interface{ ConfirmTokenStore() approvals.TokenStore }); ok {
		store := pg.ConfirmTokenStore()
		if store == nil {
			return nil, errors.New("confirmtoken: PostgreSQL store returned nil ConfirmTokenStore")
		}
		return store, nil
	}
	if _, isPG := any(st).(*pgstore.Store); isPG {
		return nil, errors.New("confirmtoken: PostgreSQL store missing ConfirmTokenStore")
	}
	return approvals.NewTokenMemoryStore(), nil
}

func ActiveEmbedSpace(st Store, tenantID contracts.TenantID) string {
	if ps, ok := any(st).(*pgstore.Store); ok {
		if sem := ps.TenantRAG(tenantID).Semantic; sem != nil && sem.Embedder != nil {
			return sem.Embedder.Name()
		}
	}
	return ""
}
