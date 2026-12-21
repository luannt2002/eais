package obs

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/data/ingestion"
	"github.com/luannt2002/eais/internal/store/pg/governance"
	"github.com/luannt2002/eais/internal/store/pg/pgtx"
)

type PGJobStore struct {
	db       *pgtx.DB
	gov      governance.GovRepo
	tenantID contracts.TenantID
	timeout  time.Duration
}

func NewPGJobStore(db *pgtx.DB, tenantID contracts.TenantID) (*PGJobStore, error) {
	if !db.Ready() {
		return nil, fmt.Errorf("pgstore: store is not initialized")
	}
	if tenantID == "" {
		return nil, fmt.Errorf("pgstore: tenant_id is required for job store")
	}
	return &PGJobStore{
		db:       db,
		gov:      governance.New(db),
		tenantID: tenantID,
		timeout:  5 * time.Second,
	}, nil
}

func (p *PGJobStore) Save(job ingestion.Job) error {
	if p == nil || !p.db.Ready() {
		return fmt.Errorf("pgstore: job store is not initialized")
	}
	tid := job.TenantID
	if tid == "" {
		tid = p.tenantID
	}
	ctx, cancel := context.WithTimeout(context.Background(), p.timeout)
	defer cancel()
	return p.gov.SaveIngestJob(ctx, governance.IngestJobRecord{
		TenantID: tid,
		JobID:    job.ID,
		Filename: job.Source,
		Status:   string(job.Status),
		ErrorMsg: job.Error,
	})
}

func (p *PGJobStore) LoadAll() ([]ingestion.Job, error) {
	if p == nil || !p.db.Ready() {
		return nil, fmt.Errorf("pgstore: job store is not initialized")
	}
	ctx, cancel := context.WithTimeout(context.Background(), p.timeout)
	defer cancel()
	var out []ingestion.Job
	err := p.db.RunTenantTx(ctx, p.tenantID, func(tx pgx.Tx) error {
		rows, qErr := tx.Query(ctx, `
			SELECT tenant_id, job_id, filename, status, error_msg, created_at, updated_at
			FROM eais_ingest_jobs
			WHERE tenant_id = $1
			ORDER BY created_at ASC`,
			string(p.tenantID),
		)
		if qErr != nil {
			return qErr
		}
		defer rows.Close()
		for rows.Next() {
			var tid, id, fname, st, errMsg string
			var createdAt, updatedAt time.Time
			if sErr := rows.Scan(&tid, &id, &fname, &st, &errMsg, &createdAt, &updatedAt); sErr != nil {
				return sErr
			}
			j := ingestion.Job{
				ID:        id,
				TenantID:  contracts.TenantID(strings.TrimSpace(tid)),
				Source:    fname,
				Status:    ingestion.JobStatus(st),
				Error:     errMsg,
				CreatedAt: createdAt,
			}
			if j.Status == ingestion.JobCompleted || j.Status == ingestion.JobFailed {
				t := updatedAt
				j.CompletedAt = &t
			}
			out = append(out, j)
		}
		return rows.Err()
	})
	return out, err
}

var _ ingestion.JobStore = (*PGJobStore)(nil)
