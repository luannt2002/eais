package sqlagent

import "github.com/luannt2002/eais/internal/store/pg/pgtx"

type SQLRepo struct {
	db *pgtx.DB
}

func New(db *pgtx.DB) SQLRepo {
	return SQLRepo{db: db}
}
