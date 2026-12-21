package pg

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/luannt2002/eais/internal/store/pg/pgtx"
)

type TenantTxBeginner = pgtx.TenantTxBeginner

func (s *Store) BeginTenantTx(ctx context.Context) (pgx.Tx, error) {
	var db *pgtx.DB
	if s != nil {
		db = s.db
	}
	return db.BeginTenantTx(ctx)
}
