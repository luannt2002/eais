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

type MismatchKind string

const (
	MismatchMissingLeft  MismatchKind = "missing_in_left"
	MismatchMissingRight MismatchKind = "missing_in_right"
	MismatchAmount       MismatchKind = "amount_mismatch"
)

type BatchMismatch struct {
	RefID       string       `json:"ref_id"`
	LeftAmount  string       `json:"left_amount"`
	RightAmount string       `json:"right_amount"`
	Diff        string       `json:"diff"`
	Kind        MismatchKind `json:"kind"`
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
	tol, err := parseTolerance(toleranceRaw)
	if err != nil {
		return BatchReconcileResult{}, err
	}
	leftMap, leftSum, err := aggregateEntries(left, "left")
	if err != nil {
		return BatchReconcileResult{}, err
	}
	rightMap, rightSum, err := aggregateEntries(right, "right")
	if err != nil {
		return BatchReconcileResult{}, err
	}

	keys := sortedUnionKeys(leftMap, rightMap)
	matched, mismatches, totalAbsDiff := compareBatchMaps(keys, leftMap, rightMap, tol)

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

func parseTolerance(raw string) (*big.Rat, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return new(big.Rat), nil
	}
	parsed, ok := decimal.Parse(s)
	if !ok || parsed.Sign() < 0 {
		return nil, fmt.Errorf("reconcile: invalid tolerance %q", raw)
	}
	return parsed, nil
}

func sortedUnionKeys(leftMap, rightMap map[string]*big.Rat) []string {
	keys := make([]string, 0, len(leftMap)+len(rightMap))
	for k := range leftMap {
		keys = append(keys, k)
	}
	for k := range rightMap {
		if _, exists := leftMap[k]; !exists {
			keys = append(keys, k)
		}
	}
	slices.Sort(keys)
	return keys
}

func compareBatchMaps(keys []string, leftMap, rightMap map[string]*big.Rat, tol *big.Rat) (int, []BatchMismatch, *big.Rat) {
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
				RefID: ref, LeftAmount: "0", RightAmount: formatRat(rv), Diff: formatRat(diff), Kind: MismatchMissingLeft,
			})
		case !hasR:
			mismatches = append(mismatches, BatchMismatch{
				RefID: ref, LeftAmount: formatRat(lv), RightAmount: "0", Diff: formatRat(diff), Kind: MismatchMissingRight,
			})
		case absDiff.Cmp(tol) > 0:
			mismatches = append(mismatches, BatchMismatch{
				RefID: ref, LeftAmount: formatRat(lv), RightAmount: formatRat(rv), Diff: formatRat(diff), Kind: MismatchAmount,
			})
		default:
			matched++
		}
	}
	return matched, mismatches, totalAbsDiff
}

func aggregateEntries(entries []BatchEntry, side string) (map[string]*big.Rat, *big.Rat, error) {
	out := make(map[string]*big.Rat, len(entries))
	total := new(big.Rat)
	for i, e := range entries {
		ref := strings.TrimSpace(e.RefID)
		if ref == "" {
			return nil, nil, fmt.Errorf("reconcile: %s[%d] missing ref_id", side, i)
		}
		val, ok := decimal.Parse(strings.TrimSpace(e.Amount))
		if !ok {
			return nil, nil, fmt.Errorf("reconcile: %s[%d] invalid amount %q", side, i, e.Amount)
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
