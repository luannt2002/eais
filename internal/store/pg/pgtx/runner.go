package pgtx

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/core/module"
)

type pgxRowsAdapter struct {
	rows pgx.Rows
}

func (a pgxRowsAdapter) Next() bool             { return a.rows.Next() }
func (a pgxRowsAdapter) Scan(dest ...any) error { return a.rows.Scan(dest...) }
func (a pgxRowsAdapter) Err() error             { return a.rows.Err() }
func (a pgxRowsAdapter) Close()                 { a.rows.Close() }

type pgxTenantTxAdapter struct {
	tx pgx.Tx
}

func (a pgxTenantTxAdapter) Exec(ctx context.Context, sql string, args ...any) (int64, error) {
	tag, err := a.tx.Exec(ctx, sql, args...)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

func (a pgxTenantTxAdapter) Query(ctx context.Context, sql string, args ...any) (module.Rows, error) {
	rows, err := a.tx.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	return pgxRowsAdapter{rows: rows}, nil
}

func (a pgxTenantTxAdapter) QueryRow(ctx context.Context, sql string, args ...any) module.Row {
	return a.tx.QueryRow(ctx, sql, args...)
}

type TenantRunner struct {
	db *DB
}

func NewTenantRunner(db *DB) *TenantRunner {
	return &TenantRunner{db: db}
}

func (r *TenantRunner) Ready() bool {
	return r != nil && r.db != nil && r.db.Ready()
}

func (r *TenantRunner) RunTenantTx(ctx context.Context, tenantID contracts.TenantID, fn func(module.TenantTx) error) error {
	return r.db.RunTenantTx(ctx, tenantID, func(tx pgx.Tx) error {
		return fn(pgxTenantTxAdapter{tx: tx})
	})
}

var _ module.TenantTxRunner = (*TenantRunner)(nil)
