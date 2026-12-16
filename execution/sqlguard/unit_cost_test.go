package sqlguard

import "testing"

func TestEstimateSQLRequestCostUSDExactBigRat(t *testing.T) {
	cost, ok := EstimateSQLRequestCostUSD(1200, 150, "0.15", "0.60")
	if !ok {
		t.Fatal("expected exact big.Rat cost calculation to succeed")
	}
	if cost != "0.000270" {
		t.Fatalf("expected 0.000270, got %s", cost)
	}
	if !WithinUnitCostCeiling(cost) {
		t.Fatalf("expected %s to be under %s ceiling", cost, UnitCostCeilingUSD)
	}
	if WithinUnitCostCeiling("0.002500") {
		t.Fatal("expected 0.002500 to exceed ceiling")
	}
}
