package sheetops

import (
	"errors"
	"math/big"

	"github.com/luannt2002/eais/core/decimal"
)

var (
	ErrInvalidBudgetCap  = errors.New("sheetops: budget_cap must be positive")
	ErrNoActiveMembers   = errors.New("sheetops: no eligible active members to allocate")
	ErrInfeasibleBalance = errors.New("sheetops: target_total cannot be satisfied without violating locked or minimum bounds")
)

func SolveReverseAllocation(req AllocationRequest) (AllocationResult, error) {
	if req.BudgetCap <= 0 {
		return AllocationResult{}, ErrInvalidBudgetCap
	}
	step := req.RoundStep
	if step <= 0 {
		step = 1
	}

	scores := make([]*big.Rat, len(req.Members))
	totalScore := new(big.Rat)
	activeCount := 0

	for i, m := range req.Members {
		if m.Excluded {
			scores[i] = new(big.Rat)
			continue
		}
		sc := memberScore(m)
		scores[i] = sc
		if sc.Sign() > 0 {
			totalScore.Add(totalScore, sc)
			activeCount++
		}
	}
	if activeCount == 0 || totalScore.Sign() <= 0 {
		return AllocationResult{}, ErrNoActiveMembers
	}

	budgetRat := big.NewRat(req.BudgetCap, 1)
	items := make([]AllocationItem, len(req.Members))
	var totalAlloc int64

	for i, m := range req.Members {
		if m.Excluded || scores[i].Sign() <= 0 {
			items[i] = AllocationItem{ID: m.ID, Name: m.Name, RawShare: "0", Allocated: 0, Excluded: m.Excluded}
			continue
		}
		exact := new(big.Rat).Mul(budgetRat, scores[i])
		exact.Quo(exact, totalScore)
		floored := floorRatToStep(exact, step)
		totalAlloc += floored
		items[i] = AllocationItem{
			ID:        m.ID,
			Name:      m.Name,
			RawShare:  exact.FloatString(2),
			Allocated: floored,
			Excluded:  false,
		}
	}

	return AllocationResult{
		BudgetCap:       req.BudgetCap,
		TotalAllocated:  totalAlloc,
		RemainingBudget: req.BudgetCap - totalAlloc,
		ActiveCount:     activeCount,
		Items:           items,
	}, nil
}

func memberScore(m AllocationMember) *big.Rat {
	w := parseRatOrDefault(m.Weight, 1)
	p1b := parseRatOrDefault(m.Period1Base, 1)
	p1m := parseRatOrDefault(m.Period1Mult, 1)
	p2b := parseRatOrDefault(m.Period2Base, 0)
	p2m := parseRatOrDefault(m.Period2Mult, 0)

	part1 := new(big.Rat).Mul(p1b, p1m)
	part2 := new(big.Rat).Mul(p2b, p2m)
	sum := new(big.Rat).Add(part1, part2)
	return new(big.Rat).Mul(w, sum)
}

func parseRatOrDefault(raw string, def int64) *big.Rat {
	if r, ok := decimal.Parse(raw); ok && r.Sign() >= 0 {
		return r
	}
	return big.NewRat(def, 1)
}

func floorRatToStep(r *big.Rat, step int64) int64 {
	if r.Sign() <= 0 || step <= 0 {
		return 0
	}
	stepRat := big.NewRat(step, 1)
	q := new(big.Rat).Quo(r, stepRat)
	intPart := new(big.Int).Quo(q.Num(), q.Denom())
	return intPart.Int64() * step
}

func SolveLockedBalance(req BalanceRequest) (BalanceResult, error) {
	if len(req.Lines) == 0 {
		return BalanceResult{}, ErrInfeasibleBalance
	}
	var beforeTotal, lockedTotal, minFlexTotal, flexCurrent int64
	flexIdx := make([]int, 0, len(req.Lines))

	for i, ln := range req.Lines {
		beforeTotal += ln.Current
		if ln.Locked {
			lockedTotal += ln.Current
		} else {
			minVal := max(ln.MinValue, 0)
			minFlexTotal += minVal
			flexCurrent += ln.Current
			flexIdx = append(flexIdx, i)
		}
	}

	availForFlex := req.TargetTotal - lockedTotal
	if len(flexIdx) == 0 || availForFlex < minFlexTotal {
		return BalanceResult{}, ErrInfeasibleBalance
	}

	step := req.RoundStep
	if step <= 0 {
		step = 1
	}

	afterVals := make([]int64, len(req.Lines))
	for i, ln := range req.Lines {
		afterVals[i] = ln.Current
	}

	excessPool := availForFlex - minFlexTotal
	var flexWeightSum int64
	for _, idx := range flexIdx {
		minVal := max(req.Lines[idx].MinValue, 0)
		w := req.Lines[idx].Current - minVal
		if w > 0 {
			flexWeightSum += w
		}
	}

	var assignedExcess int64
	for _, idx := range flexIdx {
		minVal := max(req.Lines[idx].MinValue, 0)
		var share *big.Rat
		if flexWeightSum > 0 {
			w := max(req.Lines[idx].Current-minVal, 0)
			share = new(big.Rat).Mul(big.NewRat(excessPool, 1), big.NewRat(w, flexWeightSum))
		} else {
			share = big.NewRat(excessPool, int64(len(flexIdx)))
		}
		part := floorRatToStep(share, step)
		afterVals[idx] = minVal + part
		assignedExcess += part
	}

	rem := excessPool - assignedExcess
	for _, idx := range flexIdx {
		if rem <= 0 {
			break
		}
		add := min(rem, step)
		afterVals[idx] += add
		rem -= add
	}
	if rem > 0 {
		afterVals[flexIdx[0]] += rem
	}

	var afterTotal int64
	diffs := make([]DiffRow, len(req.Lines))
	for i, ln := range req.Lines {
		afterTotal += afterVals[i]
		diffs[i] = DiffRow{
			ID:     ln.ID,
			Name:   ln.Name,
			Before: ln.Current,
			After:  afterVals[i],
			Delta:  afterVals[i] - ln.Current,
			Locked: ln.Locked,
		}
	}

	return BalanceResult{
		TargetTotal: req.TargetTotal,
		BeforeTotal: beforeTotal,
		AfterTotal:  afterTotal,
		Discrepancy: req.TargetTotal - afterTotal,
		DiffRows:    diffs,
	}, nil
}
