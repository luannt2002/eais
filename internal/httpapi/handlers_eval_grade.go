package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/internal/runtime"
	"github.com/luannt2002/eais/observability/traces"
	"github.com/luannt2002/eais/reliability/validation"
)

const maxEvalGradeCases = 20

type evalGradeCaseReq struct {
	ID                  string   `json:"id"`
	Question            string   `json:"question"`
	ExpectedOutcome     string   `json:"expected_outcome"`
	ExpectedSubstrings  []string `json:"expected_substrings"`
	ForbiddenSubstrings []string `json:"forbidden_substrings"`
}

type evalGradeReq struct {
	UseDraft bool               `json:"use_draft"`
	Cases    []evalGradeCaseReq `json:"cases"`
}

type evalGradeCaseResp struct {
	CaseID    string                       `json:"case_id"`
	Question  string                       `json:"question"`
	Outcome   string                       `json:"outcome"`
	Answer    string                       `json:"answer"`
	TraceID   string                       `json:"trace_id"`
	Citations []string                     `json:"citations"`
	LatencyMs int64                        `json:"latency_ms"`
	Grade     validation.AnswerGradeReport `json:"grade"`
}

type evalGradeSummary struct {
	Total          int            `json:"total"`
	Passed         int            `json:"passed"`
	Warned         int            `json:"warned"`
	Failed         int            `json:"failed"`
	AvgScore       int            `json:"avg_score"`
	BlameBreakdown map[string]int `json:"blame_breakdown"`
	TotalLatencyMs int64          `json:"total_latency_ms"`
	UseDraft       bool           `json:"use_draft"`
}

type evalGradeResp struct {
	TenantID string              `json:"tenant_id"`
	Summary  evalGradeSummary    `json:"summary"`
	Results  []evalGradeCaseResp `json:"results"`
}

func (s *server) evalGrade(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	deadline(w, 2*s.askTimeout)
	ctx, cancel := context.WithTimeout(r.Context(), s.askTimeout)
	defer cancel()

	var req evalGradeReq
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256*1024)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "payload JSON không hợp lệ", Fault: contracts.FaultInput})
		return
	}
	if len(req.Cases) == 0 || len(req.Cases) > maxEvalGradeCases {
		writeJSON(w, http.StatusBadRequest, errBody{
			Error: fmt.Sprintf("số câu kiểm thử phải từ 1 đến %d", maxEvalGradeCases),
			Fault: contracts.FaultInput,
		})
		return
	}

	targetApp, ok := s.resolveEvalApp(ctx, pr, req.UseDraft)
	if !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	dv, err := targetApp.LoadedVersion(ctx, pr.TenantID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errBody{Error: "không đọc được phiên bản dữ liệu của tenant", Fault: contracts.FaultData})
		return
	}

	results := make([]evalGradeCaseResp, 0, len(req.Cases))
	blameCounts := map[string]int{}
	var sumScore int
	var passed, warned, failed int
	totalStart := time.Now()

	for i, c := range req.Cases {
		q := strings.TrimSpace(c.Question)
		if q == "" {
			continue
		}
		caseID := strings.TrimSpace(c.ID)
		if caseID == "" {
			caseID = fmt.Sprintf("case-%02d", i+1)
		}
		t0 := time.Now()
		turnCtx, acc := runtime.WithUsage(ctx)
		out, err := s.handleWithApp(turnCtx, targetApp, pr, contracts.AskRequest{
			ConversationID: "eval-" + uuid.NewString(),
			MessageID:      uuid.NewString(),
			Text:           q,
		}, dv)
		latMs := time.Since(t0).Milliseconds()
		if err != nil {
			results = append(results, evalGradeCaseResp{
				CaseID:    caseID,
				Question:  q,
				Outcome:   "ERROR",
				Answer:    traces.Sanitize(err.Error()),
				LatencyMs: latMs,
				Grade: validation.GradeAnswer(validation.AnswerGradeInput{
					Question:        q,
					AnswerText:      "",
					Outcome:         "ERROR",
					ExpectedOutcome: c.ExpectedOutcome,
					LatencyMs:       latMs,
				}),
			})
			failed++
			blameCounts[string(validation.BlameLLMGeneration)]++
			continue
		}

		out.Decision.CodeVersion = runtime.BuildRevision()
		rec := traces.NewRecord(traces.Turn{
			Decision:      out.Decision,
			Spans:         out.Spans,
			TotalMs:       out.TotalMs,
			UnaccountedMs: out.UnaccountedMs,
			Plan:          out.Plan,
			Response:      out.Response,
		})
		if perr := s.persist(ctx, pr, rec, acc); perr != nil {
			s.log.Warn("không lưu được vết đánh giá vào kho", "tenant", pr.TenantID, "err", perr)
		}
		s.recordBlockFromTrace(pr, q, rec, out.Response)

		steps := make([]validation.TraceStepSummary, 0, len(rec.Steps))
		for _, st := range rec.Steps {
			stage := st.Stage
			if stage == "" {
				stage = st.Name
			}
			steps = append(steps, validation.TraceStepSummary{
				Name:   stage,
				Status: st.Status,
				Reason: st.Reason,
			})
		}
		cites := make([]string, 0, len(out.Response.Citations))
		for _, ci := range out.Response.Citations {
			cites = append(cites, ci.EvidenceID)
		}

		grade := validation.GradeAnswer(validation.AnswerGradeInput{
			Question:            q,
			AnswerText:          out.Response.Answer,
			Outcome:             string(out.Response.Outcome),
			ExpectedOutcome:     c.ExpectedOutcome,
			ExpectedSubstrings:  c.ExpectedSubstrings,
			ForbiddenSubstrings: c.ForbiddenSubstrings,
			CitationIDs:         cites,
			TraceSteps:          steps,
			LatencyMs:           latMs,
		})
		sumScore += grade.OverallScore
		blameCounts[string(grade.Blame)]++
		switch grade.Status {
		case validation.VerifyPass:
			passed++
		case validation.VerifyWarn:
			warned++
		default:
			failed++
		}

		results = append(results, evalGradeCaseResp{
			CaseID:    caseID,
			Question:  q,
			Outcome:   string(out.Response.Outcome),
			Answer:    out.Response.Answer,
			TraceID:   out.Decision.TraceID,
			Citations: cites,
			LatencyMs: latMs,
			Grade:     grade,
		})
	}

	avgScore := 0
	if len(results) > 0 {
		avgScore = int(math.Round(float64(sumScore) / float64(len(results))))
	}
	writeJSON(w, http.StatusOK, evalGradeResp{
		TenantID: string(pr.TenantID),
		Summary: evalGradeSummary{
			Total:          len(results),
			Passed:         passed,
			Warned:         warned,
			Failed:         failed,
			AvgScore:       avgScore,
			BlameBreakdown: blameCounts,
			TotalLatencyMs: time.Since(totalStart).Milliseconds(),
			UseDraft:       req.UseDraft,
		},
		Results: results,
	})
}

func (s *server) resolveEvalApp(ctx context.Context, pr contracts.Principal, useDraft bool) (*runtime.App, bool) {
	base, ok := s.appFor(pr)
	if !ok {
		return nil, false
	}
	if !useDraft {
		return base, true
	}
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "/v1/eval/grade", nil)
	req.Header.Set("X-EAIS-Use-Draft", "true")
	return s.resolveAskApp(ctx, req, pr)
}
