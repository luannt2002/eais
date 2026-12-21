package pg

import "github.com/luannt2002/eais/internal/store/pg/pgtx"

var ErrNotFound = pgtx.ErrNotFound

func SQLState(err error) string {
	return pgtx.SQLState(err)
}
