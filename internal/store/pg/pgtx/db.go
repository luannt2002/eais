package pgtx

import (
	"context"
	"fmt"
	"hash/fnv"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/luannt2002/eais/core/contracts"
)

type TenantTxBeginner interface {
	BeginTenantTx(ctx context.Context) (pgx.Tx, error)
}

type DB struct {
	pool *pgxpool.Pool
}

func New(pool *pgxpool.Pool) *DB {
	return &DB{pool: pool}
}

func (d *DB) Pool() *pgxpool.Pool {
	if d == nil {
		return nil
	}
	return d.pool
}

func (d *DB) Ready() bool {
	return d != nil && d.pool != nil
}

func (d *DB) Close() {
	if d != nil && d.pool != nil {
		d.pool.Close()
	}
}

func TenantOf(ctx context.Context) (contracts.TenantID, error) {
	t, ok := contracts.TenantFrom(ctx)
	if !ok {
		return "", contracts.Errorf(contracts.FaultPolicy, "truy vấn không mang tenant trong ngữ cảnh")
	}
	return t, nil
}

func (d *DB) BeginTenantTx(ctx context.Context) (pgx.Tx, error) {
	if !d.Ready() {
		return nil, fmt.Errorf("pgstore: store is not initialized")
	}
	tenant, err := TenantOf(ctx)
	if err != nil {
		return nil, err
	}
	tx, err := d.pool.Begin(ctx)
	if err != nil {
		return nil, contracts.Label(contracts.Infra("postgres"), err)
	}
	if _, err := tx.Exec(ctx, "SELECT set_config('eais.tenant_id', $1, true)", string(tenant)); err != nil {
		_ = tx.Rollback(ctx)
		return nil, contracts.Label(contracts.Infra("postgres"), err)
	}
	return tx, nil
}

func (d *DB) InTenant(ctx context.Context, tenant contracts.TenantID, fn func(pgx.Tx) error) error {
	if !d.Ready() {
		return fmt.Errorf("pgstore: store is not initialized")
	}
	err := pgx.BeginFunc(ctx, d.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT set_config('eais.tenant_id', $1, true)", string(tenant)); err != nil {
			return err
		}
		return fn(tx)
	})
	return ClassifyPGError(err)
}

func (d *DB) RunTenantTx(ctx context.Context, tenantID contracts.TenantID, fn func(pgx.Tx) error) error {
	tx, err := d.BeginTenantTx(contracts.WithTenant(ctx, tenantID))
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func ScopedLockKey(prefix string, tenant contracts.TenantID) int64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte(prefix))
	_, _ = h.Write([]byte(tenant))
	return int64(h.Sum64())
}

func IsValidSlug(s string) bool {
	if len(s) < 3 || len(s) > 50 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		isAlnum := (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9')
		if i == 0 || i == len(s)-1 {
			if !isAlnum {
				return false
			}
			continue
		}
		if !isAlnum && c != '-' && c != '_' {
			return false
		}
	}
	return true
}
