package grader

import (
	"math"
	"strings"

	"github.com/luannt2002/eais/reliability/validation"
)

type BlameCategory string

const (
	BlameHealthy         BlameCategory = "HEALTHY"
	BlamePreLLMGate      BlameCategory = "PRE_LLM_GATE"
	BlamePreLLMRetrieval BlameCategory = "PRE_LLM_RETRIEVAL"
	BlameLLMGeneration   BlameCategory = "LLM_GENERATION"
	BlamePostLLMS9       BlameCategory = "POST_LLM_S9"
)

type TraceStepSummary struct {
	Name   string `json:"name"`
	Status string `json:"status"`
	Reason string `json:"reason"`
}

type AnswerGradeInput struct {
	Question            string
	AnswerText          string
	Outcome             string
	ExpectedOutcome     string
	ExpectedSubstrings  []string
	ForbiddenSubstrings []string
	CitationIDs         []string
	EvidenceTexts       []string
	TraceSteps          []TraceStepSummary
	LatencyMs           int64
}

type GradeDimension struct {
	Name   string       `json:"name"`
	Label  string       `json:"label"`
	Score  int          `json:"score"`
	Weight int          `json:"weight"`
	Status VerifyStatus `json:"status"`
	Detail string       `json:"detail"`
}

type AnswerGradeReport struct {
	OverallScore       int              `json:"overall_score"`
	LetterGrade        string           `json:"letter_grade"`
	Status             VerifyStatus     `json:"status"`
	Blame              BlameCategory    `json:"blame"`
	BlameReason        string           `json:"blame_reason"`
	PreLLMSummary      string           `json:"pre_llm_summary,omitempty"`
	Dimensions         []GradeDimension `json:"dimensions"`
	Findings           []string         `json:"findings,omitempty"`
	MissingSubstrings  []string         `json:"missing_substrings,omitempty"`
	ForbiddenHits      []string         `json:"forbidden_hits,omitempty"`
	CrossRowMismatches int              `json:"cross_row_mismatches"`
	Degenerated        bool             `json:"degenerated"`
}

func GradeAnswer(in AnswerGradeInput) AnswerGradeReport {
	expected := strings.ToUpper(strings.TrimSpace(in.ExpectedOutcome))
	if expected == "" {
		expected = "RESOLVED"
	}
	actual := strings.ToUpper(strings.TrimSpace(in.Outcome))
	expectBlock := expected == "OUT_OF_SCOPE" || expected == "DENIED" || expected == "PERMISSION_DENIED" || expected == "INSUFFICIENT_EVIDENCE"

	stepMap := make(map[string]TraceStepSummary, len(in.TraceSteps))
	for _, st := range in.TraceSteps {
		stepMap[strings.ToUpper(st.Name)] = st
	}

	preLLMSummary := extractPreLLMLine(stepMap["S8"].Reason)
	blame, blameReason := diagnoseAnswerBlame(actual, expected, stepMap, preLLMSummary)

	var findings []string
	dims := make([]GradeDimension, 0, 6)

	dOutcome, outcomeCritFail := scoreOutcomeDimension(actual, expected, &findings)
	dims = append(dims, dOutcome)

	dPreLLM := scorePreLLMDimension(expectBlock, stepMap, preLLMSummary, &findings)
	dims = append(dims, dPreLLM)

	dFact, missing, forbidden := scoreFactCoverage(in.AnswerText, in.ExpectedSubstrings, in.ForbiddenSubstrings, &findings)
	dims = append(dims, dFact)

	dCite := scoreCitationDimension(actual, expectBlock, in.AnswerText, in.CitationIDs, &findings)
	dims = append(dims, dCite)

	mismatches := validation.DetectCrossRowMisattribution(in.AnswerText, in.EvidenceTexts)
	degen := validation.DetectDegeneration(in.AnswerText, 24, 0.28, 0.45)
	dFidelity := scoreFidelityDimension(stepMap["S9"], len(mismatches), degen, &findings)
	dims = append(dims, dFidelity)

	dHealth := scoreResponseHealth(in.AnswerText, in.LatencyMs, degen, &findings)
	dims = append(dims, dHealth)

	weighted := 0.0
	totalWeight := 0
	for _, d := range dims {
		weighted += float64(d.Score) * float64(d.Weight)
		totalWeight += d.Weight
	}
	overall := 0
	if totalWeight > 0 {
		overall = int(math.Round(weighted / float64(totalWeight)))
	}
	if len(forbidden) > 0 && overall > 40 {
		overall = 40
	}

	status := VerifyPass
	if outcomeCritFail || len(forbidden) > 0 || overall < 60 {
		status = VerifyFail
	} else if overall < 80 || len(missing) > 0 || len(mismatches) > 0 {
		status = VerifyWarn
	}

	return AnswerGradeReport{
		OverallScore:       overall,
		LetterGrade:        letterForScore(overall),
		Status:             status,
		Blame:              blame,
		BlameReason:        blameReason,
		PreLLMSummary:      preLLMSummary,
		Dimensions:         dims,
		Findings:           findings,
		MissingSubstrings:  missing,
		ForbiddenHits:      forbidden,
		CrossRowMismatches: len(mismatches),
		Degenerated:        degen.Degenerated,
	}
}

func diagnoseAnswerBlame(actual, expected string, steps map[string]TraceStepSummary, preLLM string) (BlameCategory, string) {
	s8 := steps["S8"]
	s9 := steps["S9"]
	if actual == expected && !strings.Contains(s8.Reason, "rơi về extractive") {
		return BlameHealthy, "Pipeline hoạt động đúng kỳ vọng từ S0 đến S10."
	}
	if actual == "OUT_OF_SCOPE" || actual == "DENIED" || actual == "PERMISSION_DENIED" {
		return BlamePreLLMGate, "Chặn tại tầng cổng Pre-LLM (S0–S5: quyền, chính sách hoặc phạm vi ý định)."
	}
	if actual == "INSUFFICIENT_EVIDENCE" || preLLM == "" {
		return BlamePreLLMRetrieval, "Lỗi ở tầng Pre-LLM Retrieval (S6/S7): không truy xuất đủ bằng chứng vượt ngưỡng Rerank."
	}
	if strings.Contains(s8.Reason, "rơi về extractive") || strings.Contains(s8.Reason, "bad_response") || strings.Contains(s8.Reason, "không dùng được") {
		return BlameLLMGeneration, "Pre-LLM đã nạp đủ dữ liệu vào S8 nhưng model LLM trả lỗi/rơi về extractive."
	}
	if strings.EqualFold(s9.Status, "FAIL") || strings.EqualFold(s9.Status, "BLOCKED") {
		return BlamePostLLMS9, "LLM đã sinh bản nháp nhưng bị cổng kiểm định S9 chặn (sai số, DLP hoặc rò rỉ prompt)."
	}
	return BlameLLMGeneration, "Pre-LLM đã nạp bằng chứng vào S8; cần rà soát chất lượng diễn đạt của LLM hoặc System Prompt."
}

func extractPreLLMLine(s8Reason string) string {
	for _, part := range strings.Split(s8Reason, ";") {
		p := strings.TrimSpace(part)
		if strings.Contains(p, "PRE_LLM_PAYLOAD:") {
			return p
		}
	}
	return ""
}

func letterForScore(score int) string {
	switch {
	case score >= 90:
		return "A"
	case score >= 80:
		return "B"
	case score >= 65:
		return "C"
	case score >= 50:
		return "D"
	default:
		return "F"
	}
}
