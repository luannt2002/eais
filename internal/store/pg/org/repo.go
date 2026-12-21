package org

import "github.com/luannt2002/eais/internal/store/pg/pgtx"

type OrgRepo struct {
	db *pgtx.DB
}

func New(db *pgtx.DB) OrgRepo {
	return OrgRepo{db: db}
}
