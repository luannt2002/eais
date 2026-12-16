package sqlguard

import (
	"math/big"
	"strings"
)

const UnitCostCeilingUSD = "0.002"

func EstimateSQLRequestCostUSD(promptTokens, completionTokens int, promptPer1MUSD, completionPer1MUSD string) (string, bool) {
	if promptTokens < 0 || completionTokens < 0 {
		return "", false
	}
	pRate, ok1 := new(big.Rat).SetString(strings.TrimSpace(promptPer1MUSD))
	cRate, ok2 := new(big.Rat).SetString(strings.TrimSpace(completionPer1MUSD))
	if !ok1 || !ok2 || pRate.Sign() < 0 || cRate.Sign() < 0 {
		return "", false
	}
	million := big.NewRat(1_000_000, 1)
	pCost := new(big.Rat).Mul(big.NewRat(int64(promptTokens), 1), pRate)
	pCost.Quo(pCost, million)
	cCost := new(big.Rat).Mul(big.NewRat(int64(completionTokens), 1), cRate)
	cCost.Quo(cCost, million)
	total := new(big.Rat).Add(pCost, cCost)
	return total.FloatString(6), true
}

func WithinUnitCostCeiling(costUSD string) bool {
	val, ok1 := new(big.Rat).SetString(strings.TrimSpace(costUSD))
	ceil, ok2 := new(big.Rat).SetString(UnitCostCeilingUSD)
	if !ok1 || !ok2 {
		return false
	}
	return val.Cmp(ceil) < 0
}
