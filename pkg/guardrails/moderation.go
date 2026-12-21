package guardrails

import "strings"

type ModerationAction string

const (
	ModerationAllow    ModerationAction = "allow"
	ModerationSoftFlag ModerationAction = "soft_flag"
	ModerationBlock    ModerationAction = "block"
)

const alwaysBlockMinScore = 0.05

type ModerationPolicy struct {
	BlockScore            float64
	Strict                bool
	AlwaysBlockCategories map[string]struct{}
	CategoryThresholds    map[string]float64
}

type ModerationResult struct {
	Action      ModerationAction
	TopCategory string
	TopScore    float64
}

func DefaultModerationPolicy() ModerationPolicy {
	return ModerationPolicy{
		BlockScore: 0.90,
		AlwaysBlockCategories: map[string]struct{}{
			"sexual/minors": {},
		},
	}
}

func DecideModeration(policy ModerationPolicy, flagged bool, scores map[string]float64) ModerationResult {
	threshold := policy.BlockScore
	if threshold <= 0 {
		threshold = 0.90
	}
	if !flagged && len(scores) == 0 {
		return ModerationResult{Action: ModerationAllow}
	}
	alwaysCat, alwaysScore, blockCat, blockScore, topCat, topScore := scanModerationScores(policy, threshold, scores)
	if alwaysCat != "" {
		return ModerationResult{Action: ModerationBlock, TopCategory: alwaysCat, TopScore: alwaysScore}
	}
	if !flagged {
		return ModerationResult{Action: ModerationAllow, TopCategory: topCat, TopScore: max(topScore, 0)}
	}
	if len(scores) == 0 || policy.Strict {
		return ModerationResult{Action: ModerationBlock, TopCategory: topCat, TopScore: max(topScore, 0)}
	}
	if blockCat != "" {
		return ModerationResult{Action: ModerationBlock, TopCategory: blockCat, TopScore: blockScore}
	}
	return ModerationResult{Action: ModerationSoftFlag, TopCategory: topCat, TopScore: max(topScore, 0)}
}

func scanModerationScores(policy ModerationPolicy, threshold float64, scores map[string]float64) (
	alwaysCat string, alwaysScore float64,
	blockCat string, blockScore float64,
	topCat string, topScore float64,
) {
	alwaysScore, blockScore, topScore = -1.0, -1.0, -1.0
	for cat, score := range scores {
		normCat := strings.ToLower(strings.TrimSpace(cat))
		if _, always := policy.AlwaysBlockCategories[normCat]; always && score >= alwaysBlockMinScore {
			alwaysCat, alwaysScore = pickHigherCategory(alwaysCat, alwaysScore, normCat, score)
		}
		topCat, topScore = pickHigherCategory(topCat, topScore, normCat, score)
		catThreshold := threshold
		if custom, ok := policy.CategoryThresholds[normCat]; ok && custom > 0 {
			catThreshold = custom
		}
		if score >= catThreshold {
			blockCat, blockScore = pickHigherCategory(blockCat, blockScore, normCat, score)
		}
	}
	return alwaysCat, alwaysScore, blockCat, blockScore, topCat, topScore
}

func pickHigherCategory(curCat string, curScore float64, candCat string, candScore float64) (string, float64) {
	if candScore > curScore || (candScore == curScore && (curCat == "" || candCat < curCat)) {
		return candCat, candScore
	}
	return curCat, curScore
}
