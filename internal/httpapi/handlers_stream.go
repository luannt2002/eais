package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/data/documents"
	"github.com/luannt2002/eais/internal/runtime"
	"github.com/luannt2002/eais/observability/traces"
)

func writeSSE(w http.ResponseWriter, flusher http.Flusher, event string, payload any) {
	b, err := json.Marshal(payload)
	if err != nil {
		return
	}
	_, _ = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, b)
	if flusher != nil {
		flusher.Flush()
		return
	}
	_ = http.NewResponseController(w).Flush()
}

func (s *server) askStream(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	start := time.Now()
	tenantKey := string(pr.TenantID)
	deadline(w, 2*s.askTimeout)
	ctx, cancel := context.WithTimeout(r.Context(), s.askTimeout)
	defer cancel()

	targetApp, appStatus, appErr := s.resolveAskAppStrict(ctx, r, pr)
	if appErr != nil {
		s.metrics.Record(tenantKey, "FORBIDDEN", time.Since(start), true)
		s.failTurn(w, r, pr, "", appErr, appStatus, true, nil, "")
		return
	}
	releaseMedia, ok := s.acquireMediaSlot(ctx, r, 2*time.Second)
	if !ok {
		s.metrics.Record(tenantKey, "OVERLOADED", time.Since(start), true)
		w.Header().Set("Retry-After", "2")
		writeJSON(w, http.StatusServiceUnavailable, errBody{Error: "hệ thống đang xử lý quá nhiều tệp đính kèm đồng thời, vui lòng thử lại sau giây lát", Fault: contracts.FaultPolicy})
		return
	}
	defer releaseMedia()
	dv, verr := targetApp.LoadedVersion(ctx, pr.TenantID)
	req, status, err := decodeAskWithLimit(w, r, s.maxMediaBytes)
	if err != nil {
		s.metrics.Record(tenantKey, "INVALID_INPUT", time.Since(start), true)
		s.failTurn(w, r, pr, "", err, status, true, nil, dv)
		return
	}
	if verr != nil {
		s.metrics.Record(tenantKey, "ERROR", time.Since(start), true)
		s.failTurn(w, r, pr, req.Text, verr, 0, false, nil, "")
		return
	}
	useDraft := strings.EqualFold(strings.TrimSpace(r.Header.Get("X-EAIS-Use-Draft")), "true")
	if useDraft && !s.fullAccess(pr) {
		s.metrics.Record(tenantKey, "FORBIDDEN", time.Since(start), true)
		writeJSON(w, http.StatusForbidden, errBody{Error: "chỉ quản trị viên toàn phạm vi mới được thử bản nháp cấu hình", Fault: contracts.FaultPolicy})
		return
	}
	if !s.checkTenantQuota(ctx, w, pr, useDraft) {
		s.metrics.Record(tenantKey, "QUOTA_EXCEEDED", time.Since(start), true)
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	flusher, _ := w.(http.Flusher)

	reqAgentID, cacheKey := resolveRequestAgentID(r, pr), ""
	ctx = documents.WithAgentID(ctx, reqAgentID)
	if !useDraft && !pr.IsDelegated() && strings.TrimSpace(req.ConversationID) == "" && s.answerCache != nil && dv != "" && len(req.Attachments) == 0 && req.RequestedOutput == "" {
		acfgHash := s.resolveWorkspaceAgentConfig(ctx, pr).configHash()
		cacheKey = answerCacheKeyForAgentConfig(pr, reqAgentID, acfgHash, dv, targetApp.RT.PackVersion, targetApp.ConfigHash, req.Text)
		if cached, hit := s.answerCache.Get(cacheKey, time.Now()); hit {
			cached.TraceID = newRecordUUIDv7()
			s.recordAudit(r.Context(), pr.TenantID, cached.TraceID, "ask", map[string]any{
				"principal": pr.ID,
				"route":     string(cached.Route),
				"outcome":   string(cached.Outcome),
				"stream":    true,
				"cache_hit": true,
			}, time.Now().UTC())
			s.metrics.Record(tenantKey, string(cached.Outcome), time.Since(start), false)
			writeSSE(w, flusher, "status", map[string]string{"stage": "cache_hit"})
			writeSSE(w, flusher, "result", cached)
			return
		}
	}

	writeSSE(w, flusher, "status", map[string]string{"stage": "s0_s3_guard"})
	ctx, acc := runtime.WithUsage(ctx)
	ctx = contracts.WithTokenStream(ctx, func(delta string) {
		writeSSE(w, flusher, "delta", map[string]string{"text": delta})
	})
	writeSSE(w, flusher, "status", map[string]string{"stage": "s4_s9_pipeline"})
	out, err := s.handleWithApp(ctx, targetApp, pr, contracts.AskRequest{
		ConversationID: req.ConversationID, MessageID: req.MessageID, Text: req.Text,
		Attachments: req.Attachments, RequestedOutput: req.RequestedOutput,
	}, dv)
	if err != nil {
		s.metrics.Record(tenantKey, "ERROR", time.Since(start), true)
		traceID := newRecordUUIDv7()
		rec := traces.NewErrorRecord(traceID, pr, req.Text, targetApp.Now(), targetApp.Versions(dv), err)
		body := errBody{Error: publicMessage(rec.Fault, rec.Error), Fault: publicFault(rec.Fault)}
		if s.persist(r.Context(), pr, rec, acc) == nil {
			body.TraceID = traceID
		}
		writeSSE(w, flusher, "error", body)
		return
	}

	writeSSE(w, flusher, "status", map[string]string{"stage": "s10_persist"})
	out.Decision.CodeVersion = runtime.BuildRevision()
	rec := traces.NewRecord(traces.Turn{Decision: out.Decision, Spans: out.Spans, TotalMs: out.TotalMs,
		UnaccountedMs: out.UnaccountedMs, Plan: out.Plan, Response: out.Response})
	persistCtx := traces.WithConversationID(documents.WithAgentID(contracts.WithWorkspace(r.Context(), pr.WorkspaceID), resolveRequestAgentID(r, pr)), req.ConversationID)
	if err := s.persist(persistCtx, pr, rec, acc); err != nil {
		s.metrics.Record(tenantKey, "PERSIST_ERROR", time.Since(start), true)
		fault, _ := traces.SanitizeError(err)
		writeSSE(w, flusher, "error", errBody{Error: "không lưu được vết của lượt này nên không giao câu trả lời", Fault: publicFault(fault)})
		return
	}
	if s.failures != nil {
		s.failures.RecordFromResponse(out.Response.TraceID, pr, targetApp.RT.PackVersion, req.Text, out.Response)
	}
	safeQuestion := out.Decision.Question
	if safeQuestion == "" {
		safeQuestion = traces.Sanitize(req.Text)
	}
	s.recordBlockFromTrace(pr, safeQuestion, rec, out.Response)
	s.recordAudit(r.Context(), pr.TenantID, out.Response.TraceID, "ask", map[string]any{
		"principal": pr.ID,
		"route":     string(out.Response.Route),
		"outcome":   string(out.Response.Outcome),
		"stream":    true,
	}, time.Now().UTC())
	s.metrics.Record(tenantKey, string(out.Response.Outcome), time.Since(start), out.Response.Outcome == contracts.OutcomeSystemFailure)
	if cacheKey != "" && s.answerCache != nil {
		s.answerCache.Put(pr.TenantID, cacheKey, out.Response, defaultAnswerCacheTTL, time.Now())
	}
	s.recordRoomTurnForPrincipal(r.Context(), pr, req.ConversationID, req.Text, safeQuestion, out.Response.Answer, out.Response.TraceID)
	writeSSE(w, flusher, "result", out.Response)
}
