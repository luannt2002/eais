package auth

import "github.com/luannt2002/eais/internal/store/pg/pgtx"

type AuthRepo struct {
	db          *pgtx.DB
	tablePrefix string
}

func New(db *pgtx.DB) AuthRepo {
	return AuthRepo{db: db}
}
