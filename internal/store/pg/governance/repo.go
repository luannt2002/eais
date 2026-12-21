package governance

import "github.com/luannt2002/eais/internal/store/pg/pgtx"

type GovRepo struct {
	db *pgtx.DB
}

func New(db *pgtx.DB) GovRepo {
	return GovRepo{db: db}
}
