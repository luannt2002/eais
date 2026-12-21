package obs

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/luannt2002/eais/core/contracts"
)

type AsyncJob struct {
	JobID      string             `json:"job_id"`
	TenantID   contracts.TenantID `json:"tenant_id"`
	JobType    string             `json:"job_type"`
	Status     string             `json:"status"`
	Payload    map[string]any     `json:"payload,omitempty"`
	Result     map[string]any     `json:"result,omitempty"`
	ErrorText  string             `json:"error_text,omitempty"`
	LeaseOwner string             `json:"lease_owner,omitempty"`
	LeaseUntil *time.Time         `json:"lease_until,omitempty"`
	Attempts   int                `json:"attempts"`
	CreatedAt  time.Time          `json:"created_at"`
	UpdatedAt  time.Time          `json:"updated_at"`
}

func (s *ObsRepo) EnqueueAsyncJob(ctx context.Context, job AsyncJob) error {
	if s == nil || !s.db.Ready() {
		return fmt.Errorf("pgstore: store is not initialized")
	}
	if strings.TrimSpace(job.JobID) == "" || strings.TrimSpace(job.JobType) == "" {
		return contracts.Errorf(contracts.FaultInput, "thiếu job_id hoặc job_type")
	}
	raw, err := json.Marshal(job.Payload)
	if err != nil {
		return err
	}
	if len(raw) == 0 || string(raw) == "null" {
		raw = []byte("{}")
	}
	return s.db.RunTenantTx(ctx, job.TenantID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO eais_async_jobs (job_id, tenant_id, job_type, status, payload)
			VALUES ($1, $2, $3, 'queued', $4::jsonb)
			ON CONFLICT (job_id) DO NOTHING`,
			job.JobID, string(job.TenantID), job.JobType, string(raw))
		return err
	})
}

func (s *ObsRepo) ClaimNextAsyncJob(ctx context.Context, tenantID contracts.TenantID, owner string, lease time.Duration) (AsyncJob, bool, error) {
	if s == nil || !s.db.Ready() {
		return AsyncJob{}, false, fmt.Errorf("pgstore: store is not initialized")
	}
	if lease <= 0 {
		lease = 2 * time.Minute
	}
	var out AsyncJob
	var found bool
	err := s.db.RunTenantTx(ctx, tenantID, func(tx pgx.Tx) error {
		var rawPayload []byte
		var leaseUntil time.Time
		err := tx.QueryRow(ctx, `
			WITH next_job AS (
				SELECT job_id
				FROM eais_async_jobs
				WHERE tenant_id = $1
				  AND (status = 'queued' OR (status = 'running' AND lease_until IS NOT NULL AND lease_until < now()))
				ORDER BY created_at ASC
				FOR UPDATE SKIP LOCKED
				LIMIT 1
			)
			UPDATE eais_async_jobs j
			SET status = 'running',
			    lease_owner = $2,
			    lease_until = now() + ($3 * interval '1 millisecond'),
			    attempts = j.attempts + 1,
			    updated_at = now()
			FROM next_job
			WHERE j.job_id = next_job.job_id
			RETURNING j.job_id, j.tenant_id, j.job_type, j.status, j.payload, j.lease_owner, j.lease_until, j.attempts, j.created_at, j.updated_at`,
			string(tenantID), strings.TrimSpace(owner), lease.Milliseconds()).Scan(
			&out.JobID, &out.TenantID, &out.JobType, &out.Status, &rawPayload,
			&out.LeaseOwner, &leaseUntil, &out.Attempts, &out.CreatedAt, &out.UpdatedAt,
		)
		if err == pgx.ErrNoRows {
			return nil
		}
		if err != nil {
			return err
		}
		out.LeaseUntil = &leaseUntil
		if len(rawPayload) > 0 {
			_ = json.Unmarshal(rawPayload, &out.Payload)
		}
		found = true
		return nil
	})
	return out, found, err
}

func (s *ObsRepo) CompleteAsyncJob(ctx context.Context, tenantID contracts.TenantID, jobID string, result map[string]any) error {
	if s == nil || !s.db.Ready() {
		return fmt.Errorf("pgstore: store is not initialized")
	}
	raw, err := json.Marshal(result)
	if err != nil {
		return err
	}
	if len(raw) == 0 || string(raw) == "null" {
		raw = []byte("{}")
	}
	return s.db.RunTenantTx(ctx, tenantID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			UPDATE eais_async_jobs
			SET status = 'completed', result = $3::jsonb, lease_until = NULL, updated_at = now()
			WHERE tenant_id = $1 AND job_id = $2`,
			string(tenantID), jobID, string(raw))
		return err
	})
}

func (s *ObsRepo) FailAsyncJob(ctx context.Context, tenantID contracts.TenantID, jobID, errText string) error {
	if s == nil || !s.db.Ready() {
		return fmt.Errorf("pgstore: store is not initialized")
	}
	return s.db.RunTenantTx(ctx, tenantID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			UPDATE eais_async_jobs
			SET status = 'failed', error_text = $3, lease_until = NULL, updated_at = now()
			WHERE tenant_id = $1 AND job_id = $2`,
			string(tenantID), jobID, strings.TrimSpace(errText))
		return err
	})
}
