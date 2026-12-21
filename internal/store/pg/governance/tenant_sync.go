package governance

import (
	"context"
	"fmt"
	"strings"

	"github.com/luannt2002/eais/core/contracts"
)

const TenantInvalidateChannel = "eais_tenant_invalidate"

func (s *GovRepo) NotifyTenantInvalidate(ctx context.Context, tenantID contracts.TenantID, reason string) error {
	if s == nil || !s.db.Ready() {
		return fmt.Errorf("pgstore: store is not initialized")
	}
	tid := strings.TrimSpace(string(tenantID))
	if tid == "" {
		return contracts.Errorf(contracts.FaultInput, "tenant_id không được để trống")
	}
	payload := tid + "|" + strings.TrimSpace(reason)
	_, err := s.db.Pool().Exec(ctx, `SELECT pg_notify($1, $2)`, TenantInvalidateChannel, payload)
	return err
}

func (s *GovRepo) WatchTenantInvalidations(ctx context.Context, onEvent func(contracts.TenantID, string)) error {
	if s == nil || !s.db.Ready() || onEvent == nil {
		return nil
	}
	conn, err := s.db.Pool().Acquire(ctx)
	if err != nil {
		return err
	}
	defer conn.Release()

	if _, err := conn.Exec(ctx, "LISTEN "+TenantInvalidateChannel); err != nil {
		return err
	}
	for {
		n, err := conn.Conn().WaitForNotification(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		tid, reason, _ := strings.Cut(n.Payload, "|")
		if clean := strings.TrimSpace(tid); clean != "" {
			onEvent(contracts.TenantID(clean), strings.TrimSpace(reason))
		}
	}
}

func (s *GovRepo) WithTenantAdvisoryLock(ctx context.Context, tenantID contracts.TenantID, fn func(context.Context) error) error {
	if s == nil || !s.db.Ready() {
		return fn(ctx)
	}
	conn, err := s.db.Pool().Acquire(ctx)
	if err != nil {
		return err
	}
	defer conn.Release()

	lockKey := "eais:" + strings.TrimSpace(string(tenantID))
	if _, err := conn.Exec(ctx, `SELECT pg_advisory_lock(hashtext($1))`, lockKey); err != nil {
		return err
	}
	defer func() {
		_, _ = conn.Exec(context.Background(), `SELECT pg_advisory_unlock(hashtext($1))`, lockKey)
	}()
	return fn(ctx)
}
