package pgtx

import (
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/luannt2002/eais/core/contracts"
	storecontracts "github.com/luannt2002/eais/internal/store/contracts"
)

var ErrNotFound = storecontracts.ErrNotFound

var transientCodes = map[string]bool{"55P03": true, "25006": true, "25P03": true, "25P04": true}

func ClassifyPGError(err error) error {
	if err == nil {
		return nil
	}
	var scanErr pgx.ScanArgError
	if errors.Is(err, pgx.ErrNoRows) || errors.Is(err, pgx.ErrTxCommitRollback) || errors.As(err, &scanErr) {
		return contracts.Label(contracts.FaultCode, err)
	}
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return contracts.Label(contracts.Infra("postgres"), err)
	}
	class := pgErr.Code
	if len(class) >= 2 {
		class = class[:2]
	}
	switch {
	case class == "08" || class == "40" || class == "53" || class == "57" || class == "58" || transientCodes[pgErr.Code]:
		return contracts.Label(contracts.Infra("postgres"), err)
	case class == "22" || class == "23":
		return contracts.Label(contracts.FaultData, err)
	default:
		return contracts.Label(contracts.FaultCode, err)
	}
}

func SQLState(err error) string {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code
	}
	return ""
}

func PGCode(err error) string {
	var pe *pgconn.PgError
	if errors.As(err, &pe) {
		return pe.Code + " " + pe.Message
	}
	return "lỗi kết nối (chi tiết bị che: có thể chứa chuỗi kết nối)"
}
