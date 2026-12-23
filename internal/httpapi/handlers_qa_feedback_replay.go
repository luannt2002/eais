package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/data/documents"
	"github.com/luannt2002/eais/internal/runtime"
	storecontracts "github.com/luannt2002/eais/internal/store/contracts"
	"github.com/luannt2002/eais/observability/traces"
)

const (
	maxReplayBatchSize   = 30
	maxReplayConcurrency = 4
)

type qaFeedbackReplayInput struct {
	Status      string   `json:"status,omitempty"`
	FeedbackIDs []string `json:"feedback_ids,omitempty"`
	Limit       int      `json:"limit,omitempty"`
}

const (
	replayStatusPassed       = "passed"
	replayStatusFixed        = "fixed"
	replayStatusRegressed    = "regressed"
	replayStatusStillFailing = "still_failing"
	replayStatusError        = "error"
)

type qaFeedbackReplayItem struct {
	FeedbackID      string   `json:"feedback_id"`
	Question        string   `json:"question"`
	PreviousOutcome string   `json:"previous_outcome"`
	PreviousVerdict string   `json:"previous_verdict"`
	NewOutcome      string   `json:"new_outcome"`
	NewAnswer       string   `json:"new_answer"`
	VerdictPass     bool     `json:"verdict_pass"`
	TraceID         string   `json:"trace_id,omitempty"`
	LatencyMs       int64    `json:"latency_ms"`
	Status          string   `json:"status"`
	AssertionErrors []string `json:"assertion_errors,omitempty"`
	Error           string   `json:"error,omitempty"`
}

var (
	replayPriceLeakRe = regexp.MustCompile(`(?i)\b\d{1,3}(?:[.,]\d{3})+\s*(?:đ|đồng|vnd|vnđ)\b`)
	replayCJKLeakRe   = regexp.MustCompile(`[\x{4E00}-\x{9FFF}]+`)
)

func evaluateReplayAssertions(note, answer string) []string {
	raw := strings.TrimSpace(note)
	if raw == "" {
		return nil
	}
	var errs []string
	lowAns := strings.ToLower(answer)
	for _, seg := range strings.FieldsFunc(raw, func(r rune) bool { return r == '\n' || r == '|' }) {
		tok := strings.TrimSpace(seg)
		upper := strings.ToUpper(tok)
		switch {
		case strings.HasPrefix(upper, "MUST:"):
			needle := strings.TrimSpace(tok[5:])
			if needle != "" && !strings.Contains(lowAns, strings.ToLower(needle)) {
				errs = append(errs, "thiếu nội dung bắt buộc: "+needle)
			}
		case strings.HasPrefix(upper, "FORBID:"):
			bad := strings.TrimSpace(tok[7:])
			if bad != "" && strings.Contains(lowAns, strings.ToLower(bad)) {
				errs = append(errs, "chứa nội dung bị cấm: "+bad)
			}
		case upper == "NO_PRICE":
			if m := replayPriceLeakRe.FindString(answer); m != "" {
				errs = append(errs, "lộ giá bán khi bị cấm: "+m)
			}
		case upper == "NO_CJK":
			if m := replayCJKLeakRe.FindString(answer); m != "" {
				errs = append(errs, "lọt ký tự ngoại lai: "+m)
			}
		}
	}
	return errs
}

type qaFeedbackReplayReport struct {
	TenantID     string                 `json:"tenant_id"`
	WorkspaceID  string                 `json:"workspace_id"`
	AgentID      string                 `json:"agent_id"`
	Total        int                    `json:"total"`
	Passed       int                    `json:"passed"`
	Fixed        int                    `json:"fixed"`
	Regressed    int                    `json:"regressed"`
	StillFailing int                    `json:"still_failing"`
	Errors       int                    `json:"errors"`
	TotalMs      int64                  `json:"total_ms"`
	Items        []qaFeedbackReplayItem `json:"items"`
}

func classifyReplayResult(prevVerdict string, newOutcome contracts.Outcome, verdictPass bool, errMsg string) string {
	if errMsg != "" {
		return "error"
	}
	nowOK := newOutcome == contracts.OutcomeResolved && verdictPass
	wasPass := strings.EqualFold(strings.TrimSpace(prevVerdict), "pass")
	if wasPass {
		if nowOK {
			return "passed"
		}
		return "regressed"
	}
	if nowOK {
		return "fixed"
	}
	return "still_failing"
}

func (s *server) qaFeedbackReplay(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	startedAll := time.Now()
	fs, wid, aid, ok := s.ensureFeedbackScope(w, r, pr)
	if !ok {
		return
	}
	targetApp, okApp := s.appFor(pr)
	if !okApp {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	var in qaFeedbackReplayInput
	if r.Body != nil {
		_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&in)
	}
	rows, err := fs.ListQAFeedback(r.Context(), pr.TenantID, wid, aid, strings.ToLower(strings.TrimSpace(in.Status)))
	if err != nil {
		fault, msg := traces.SanitizeError(err)
		writeJSON(w, contracts.HTTPStatus(err), errBody{Error: msg, Fault: publicFault(fault)})
		return
	}
	idFilter := map[string]bool{}
	for _, id := range in.FeedbackIDs {
		if t := strings.TrimSpace(id); t != "" {
			idFilter[t] = true
		}
	}
	limit := in.Limit
	if limit <= 0 || limit > maxReplayBatchSize {
		limit = maxReplayBatchSize
	}
	targets := make([]storecontracts.QAFeedbackRow, 0, len(rows))
	for _, row := range rows {
		if strings.TrimSpace(row.Question) == "" {
			continue
		}
		if len(idFilter) > 0 && !idFilter[row.FeedbackID] {
			continue
		}
		targets = append(targets, row)
		if len(targets) >= limit {
			break
		}
	}
	dv, _ := targetApp.LoadedVersion(r.Context(), pr.TenantID)
	replayPr := pr
	replayPr.WorkspaceID = contracts.WorkspaceID(wid)

	results := make([]qaFeedbackReplayItem, len(targets))
	sem := make(chan struct{}, maxReplayConcurrency)
	var wg sync.WaitGroup
	for idx, row := range targets {
		wg.Add(1)
		sem <- struct{}{}
		go func(i int, item storecontracts.QAFeedbackRow) {
			defer wg.Done()
			defer func() { <-sem }()
			t0 := time.Now()
			cctx, cancel := context.WithTimeout(r.Context(), s.askTimeout)
			defer cancel()
			cctx = documents.WithAgentID(contracts.WithWorkspace(cctx, contracts.WorkspaceID(wid)), aid)
			cctx, _ = runtime.WithUsage(cctx)
			out, rerr := s.handleWithApp(cctx, targetApp, replayPr, contracts.AskRequest{
				Text: item.Question,
			}, dv)
			res := qaFeedbackReplayItem{
				FeedbackID:      item.FeedbackID,
				Question:        item.Question,
				PreviousOutcome: item.Outcome,
				PreviousVerdict: item.Verdict,
				LatencyMs:       time.Since(t0).Milliseconds(),
			}
			if rerr != nil {
				_, msg := traces.SanitizeError(rerr)
				res.NewOutcome = "ERROR"
				res.Error = msg
				res.Status = "error"
			} else {
				res.NewOutcome = string(out.Response.Outcome)
				res.NewAnswer = out.Response.Answer
				if res.NewAnswer == "" && out.Response.Clarification != nil {
					res.NewAnswer = out.Response.Clarification.Question
				}
				res.VerdictPass = out.Response.Verdict.Pass
				res.TraceID = out.Response.TraceID
				res.AssertionErrors = evaluateReplayAssertions(item.HandlerNote+"\n"+item.Comment, res.NewAnswer)
				res.Status = classifyReplayResult(item.Verdict, out.Response.Outcome, out.Response.Verdict.Pass && len(res.AssertionErrors) == 0, "")
			}
			results[i] = res
		}(idx, row)
	}
	wg.Wait()

	rep := qaFeedbackReplayReport{
		TenantID:    string(pr.TenantID),
		WorkspaceID: wid,
		AgentID:     aid,
		Total:       len(results),
		TotalMs:     time.Since(startedAll).Milliseconds(),
		Items:       results,
	}
	for _, it := range results {
		switch it.Status {
		case "passed":
			rep.Passed++
		case "fixed":
			rep.Fixed++
		case "regressed":
			rep.Regressed++
		case "still_failing":
			rep.StillFailing++
		case "error":
			rep.Errors++
		}
	}
	s.recordAudit(r.Context(), pr.TenantID, "qa-replay-"+wid+"-"+aid, "qa_feedback.replay", map[string]any{
		"actor": pr.ID, "workspace_id": wid, "agent_id": aid, "total": rep.Total, "regressed": rep.Regressed, "fixed": rep.Fixed,
	}, time.Now().UTC())
	writeJSON(w, http.StatusOK, rep)
}
