package obs

import (
	"github.com/luannt2002/eais/internal/store/pg/governance"
	"github.com/luannt2002/eais/internal/store/pg/pgtx"
)

type ObsRepo struct {
	db  *pgtx.DB
	gov governance.GovRepo
}

func New(db *pgtx.DB) ObsRepo {
	return ObsRepo{db: db, gov: governance.New(db)}
}
