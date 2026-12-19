package reconcile

import (
	"fmt"
	"math/big"
	"slices"
	"strings"

	"github.com/luannt2002/eais/core/decimal"
)

type BatchEntry struct {
	RefID  string `json:"ref_id"`
	Date   string `json:"date,omitempty"`
	Amount string `json:"amount"`
	Note   string `json:"note,omitempty"`
}

type BatchMismatch struct {
	RefID       string `json:"ref_id"`
	LeftAmount  string `json:"left_amount"`
	RightAmount string `json:"right_amount"`
	Diff        string `json:"diff"`
	Kind        string `json:"kind"`
}

type BatchReconcileResult struct {
	TotalLeft     int             `json:"total_left"`
	TotalRight    int             `json:"total_right"`
	Matched       int             `json:"matched"`
	Mismatches    []BatchMismatch `json:"mismatches"`
	TotalLeftSum  string          `json:"total_left_sum"`
	TotalRightSum string          `json:"total_right_sum"`
	TotalAbsDiff  string          `json:"total_abs_diff"`
	Balanced      bool            `json:"balanced"`
}

func ReconcileBatch(left, right []BatchEntry, toleranceRaw string) (BatchReconcileResult, error) {
	tol := new(big.Rat)
	if s := strings.TrimSpace(toleranceRaw); s != "" {
		parsed, ok := decimal.Parse(s)
		if !ok || parsed.Sign() < 0 {
			return BatchReconcileResult{}, fmt.Errorf("reports: invalid tolerance %q", toleranceRaw)
		}
		tol = parsed
	}

	leftMap, leftSum, err := aggregateEntries(left, "left")
	if err != nil {
		return BatchReconcileResult{}, err
	}
	rightMap, rightSum, err := aggregateEntries(right, "right")
	if err != nil {
		return BatchReconcileResult{}, err
	}

	keysMap := make(map[string]struct{}, len(leftMap)+len(rightMap))
	for k := range leftMap {
		keysMap[k] = struct{}{}
	}
	for k := range rightMap {
		keysMap[k] = struct{}{}
	}
	keys := make([]string, 0, len(keysMap))
	for k := range keysMap {
		keys = append(keys, k)
	}
	slices.Sort(keys)

	matched := 0
	mismatches := make([]BatchMismatch, 0)
	totalAbsDiff := new(big.Rat)
	zero := new(big.Rat)

	for _, ref := range keys {
		lv, hasL := leftMap[ref]
		rv, hasR := rightMap[ref]
		if !hasL {
			lv = zero
		}
		if !hasR {
			rv = zero
		}
		diff := new(big.Rat).Sub(lv, rv)
		absDiff := new(big.Rat).Abs(diff)
		totalAbsDiff.Add(totalAbsDiff, absDiff)

		switch {
		case !hasL:
			mismatches = append(mismatches, BatchMismatch{
				RefID: ref, LeftAmount: "0", RightAmount: formatRat(rv), Diff: formatRat(diff), Kind: "missing_in_left",
			})
		case !hasR:
			mismatches = append(mismatches, BatchMismatch{
				RefID: ref, LeftAmount: formatRat(lv), RightAmount: "0", Diff: formatRat(diff), Kind: "missing_in_right",
			})
		case absDiff.Cmp(tol) > 0:
			mismatches = append(mismatches, BatchMismatch{
				RefID: ref, LeftAmount: formatRat(lv), RightAmount: formatRat(rv), Diff: formatRat(diff), Kind: "amount_mismatch",
			})
		default:
			matched++
		}
	}

	return BatchReconcileResult{
		TotalLeft:     len(left),
		TotalRight:    len(right),
		Matched:       matched,
		Mismatches:    mismatches,
		TotalLeftSum:  formatRat(leftSum),
		TotalRightSum: formatRat(rightSum),
		TotalAbsDiff:  formatRat(totalAbsDiff),
		Balanced:      len(mismatches) == 0,
	}, nil
}

func aggregateEntries(entries []BatchEntry, side string) (map[string]*big.Rat, *big.Rat, error) {
	out := make(map[string]*big.Rat, len(entries))
	total := new(big.Rat)
	for i, e := range entries {
		ref := strings.TrimSpace(e.RefID)
		if ref == "" {
			return nil, nil, fmt.Errorf("reports: %s[%d] missing ref_id", side, i)
		}
		val, ok := decimal.Parse(strings.TrimSpace(e.Amount))
		if !ok {
			return nil, nil, fmt.Errorf("reports: %s[%d] invalid amount %q", side, i, e.Amount)
		}
		if cur, exists := out[ref]; exists {
			cur.Add(cur, val)
		} else {
			out[ref] = new(big.Rat).Set(val)
		}
		total.Add(total, val)
	}
	return out, total, nil
}

func formatRat(r *big.Rat) string {
	if r == nil {
		return "0"
	}
	if r.IsInt() {
		return r.Num().String()
	}
	s := strings.TrimRight(strings.TrimRight(r.FloatString(6), "0"), ".")
	if s == "" || s == "-0" {
		return "0"
	}
	return s
}
