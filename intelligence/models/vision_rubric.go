package models

import "strings"

const (
	ProbeCTAClarity          = "P1_CTA_CLARITY"
	ProbePrimaryHierarchy    = "P2_PRIMARY_HIERARCHY"
	ProbeFormErrorActionable = "P3_FORM_ERROR_ACTIONABLE"
	ProbeDarkConfirmshaming  = "P5_DARK_CONFIRMSHAMING"
	ProbeDarkRejectParity    = "P6_DARK_REJECT_PARITY"
	ProbeScanPath            = "P9_SCAN_PATH"
)

var allowedVisionProbes = map[string]struct{}{
	ProbeCTAClarity:          {},
	ProbePrimaryHierarchy:    {},
	ProbeFormErrorActionable: {},
	ProbeDarkConfirmshaming:  {},
	ProbeDarkRejectParity:    {},
	ProbeScanPath:            {},
}

var probeGradePoints = map[string]int{
	"a": 100,
	"b": 50,
	"c": 0,
}

type ProbeScoreResult struct {
	Score     int
	Band      string
	Evaluated int
	SkippedNA int
	Invalid   int
}

func ScoreVisionProbes(answers map[string]string) ProbeScoreResult {
	var res ProbeScoreResult
	totalPoints := 0
	for id, raw := range answers {
		if _, ok := allowedVisionProbes[id]; !ok {
			res.Invalid++
			continue
		}
		g := strings.ToLower(strings.TrimSpace(raw))
		if g == "n/a" || g == "na" {
			res.SkippedNA++
			continue
		}
		pts, ok := probeGradePoints[g]
		if !ok {
			res.Invalid++
			continue
		}
		totalPoints += pts
		res.Evaluated++
	}
	if res.Evaluated == 0 {
		res.Band = "unmeasured"
		return res
	}
	res.Score = totalPoints / res.Evaluated
	switch {
	case res.Score < 45:
		res.Band = "poor"
	case res.Score < 75:
		res.Band = "fair"
	default:
		res.Band = "good"
	}
	return res
}

type VisionFinding struct {
	Dimension string `json:"dimension"`
	Severity  string `json:"severity"`
	Region    string `json:"region"`
	Evidence  string `json:"evidence"`
	FixHint   string `json:"fix_hint,omitempty"`
}

var severityRank = map[string]int{
	"low":      1,
	"medium":   2,
	"high":     3,
	"critical": 4,
}

var severityPenalty = map[string]int{
	"critical": 20,
	"high":     12,
	"medium":   6,
	"low":      3,
}

func CalibratedVisionScore(probe ProbeScoreResult, findings []VisionFinding) (int, string) {
	if probe.Evaluated == 0 && len(findings) == 0 {
		return 0, "unmeasured"
	}
	base := probe.Score
	if probe.Evaluated == 0 {
		base = 100
	}
	penalty := 0
	for _, f := range findings {
		penalty += severityPenalty[NormalizeVisionSeverity(f.Severity)]
	}
	score := base - penalty
	if score < 0 {
		score = 0
	}
	if score > 100 {
		score = 100
	}
	switch {
	case score < 45:
		return score, "poor"
	case score < 75:
		return score, "fair"
	default:
		return score, "good"
	}
}

func ValidateVisionFindings(raw []VisionFinding) ([]VisionFinding, int, int) {
	if len(raw) == 0 {
		return nil, 0, 0
	}
	droppedNoEvidence := 0
	deduped := 0
	order := make([]string, 0, len(raw))
	byKey := make(map[string]VisionFinding, len(raw))

	for _, f := range raw {
		region := strings.TrimSpace(f.Region)
		evidence := strings.TrimSpace(f.Evidence)
		if region == "" || evidence == "" {
			droppedNoEvidence++
			continue
		}
		norm := VisionFinding{
			Dimension: NormalizeVisionDimension(f.Dimension),
			Severity:  NormalizeVisionSeverity(f.Severity),
			Region:    region,
			Evidence:  evidence,
			FixHint:   strings.TrimSpace(f.FixHint),
		}
		key := norm.Dimension + "|" + strings.ToLower(norm.Region)
		if prev, exists := byKey[key]; exists {
			deduped++
			if severityRank[norm.Severity] > severityRank[prev.Severity] {
				byKey[key] = norm
			}
			continue
		}
		order = append(order, key)
		byKey[key] = norm
	}

	out := make([]VisionFinding, 0, len(order))
	for _, k := range order {
		out = append(out, byKey[k])
	}
	return out, droppedNoEvidence, deduped
}
