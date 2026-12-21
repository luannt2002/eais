package reports

import "github.com/luannt2002/eais/internal/store/pg/pgtx"

type TenantTxBeginner = pgtx.TenantTxBeginner

type ReportRepo struct {
	db *pgtx.DB
}

func New(db *pgtx.DB) ReportRepo {
	return ReportRepo{db: db}
}
