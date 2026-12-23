package httpapi

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/core/policy"
	"github.com/luannt2002/eais/execution/pipeline"
	"github.com/luannt2002/eais/intelligence/rag"
	"github.com/luannt2002/eais/internal/runtime"
	"github.com/luannt2002/eais/observability/traces"
	"github.com/luannt2002/eais/pkg/metrics"
	"io"
	"net/http"
	"runtime/debug"
	"strings"
	"time"
	"unicode/utf8"
)

func (s *server) livez(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *server) readyz(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := s.st.Ping(ctx); err != nil {
		fault, msg := traces.SanitizeError(err)
		if s.log != nil {
			s.log.Error("readyz: kho không trả lời", "fault", fault, "lỗi", msg)
		}
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "degraded", "reason": "postgres"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *server) healthz(w http.ResponseWriter, r *http.Request) {
	s.readyz(w, r)
}

func (s *server) opsMetrics(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = io.WriteString(w, metrics.FormatPrometheusAll(s.metrics.SnapshotAll()))
}

func (s *server) metricsGet(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	a, ok := s.appFor(pr)
	if !ok || !a.RT.Policy.Allows(pr, policy.CapMetricsRead) {
		writeJSON(w, http.StatusForbidden, errBody{Error: "không có quyền xem chỉ số vận hành (cần quyền metrics.read)", Fault: contracts.FaultPolicy})
		return
	}
	snap := s.metrics.Snapshot(string(pr.TenantID))
	if strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("format")), "prometheus") {
		w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, metrics.FormatPrometheus(string(pr.TenantID), snap))
		return
	}
	writeJSON(w, http.StatusOK, snap)
}

func (s *server) ask(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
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
		s.log.Error("không đọc được phiên bản dữ liệu của lượt", "tenant", pr.TenantID, "lỗi", traces.Sanitize(verr.Error()))
		s.failTurn(w, r, pr, req.Text, verr, 0, false, nil, "")
		return
	}
	useDraft := strings.EqualFold(strings.TrimSpace(r.Header.Get("X-EAIS-Use-Draft")), "true")
	if useDraft && !s.fullAccess(pr) {
		writeJSON(w, http.StatusForbidden, errBody{Error: "chỉ quản trị viên toàn phạm vi mới được thử bản nháp cấu hình", Fault: contracts.FaultPolicy})
		return
	}
	if !s.checkTenantQuota(ctx, w, pr, useDraft) {
		s.metrics.Record(tenantKey, "QUOTA_EXCEEDED", time.Since(start), true)
		return
	}
	coalescedMerged := false
	if s.coalescer != nil {
		if cr, cerr := coalesceBurstMessage(ctx, s.coalescer, pr.TenantID, req.ConversationID, req.Text); cerr == nil {
			if cr.Coalesced {
				writeJSON(w, http.StatusAccepted, map[string]any{"coalesced": true, "message": "tin nhắn liên tiếp đã được gộp vào lượt xử lý chính"})
				return
			}
			if cr.Merged != "" {
				req.Text = cr.Merged
				coalescedMerged = true
			}
		}
	}
	reqAgentID, cacheKey := resolveRequestAgentID(r, pr), ""
	if reqAgentID == "" && !useDraft && !coalescedMerged && !pr.IsDelegated() && strings.TrimSpace(req.ConversationID) == "" && s.answerCache != nil && dv != "" && len(req.Attachments) == 0 && req.RequestedOutput == "" {
		cacheKey = answerCacheKey(pr, dv, targetApp.RT.PackVersion, targetApp.ConfigHash, req.Text)
		if cached, hit := s.answerCache.Get(cacheKey, time.Now()); hit {
			cached.TraceID = newRecordUUIDv7()
			s.recordAudit(r.Context(), pr.TenantID, cached.TraceID, "ask", map[string]any{
				"principal": pr.ID,
				"route":     string(cached.Route),
				"outcome":   string(cached.Outcome),
				"cache_hit": true,
			}, time.Now().UTC())
			s.metrics.Record(tenantKey, string(cached.Outcome), time.Since(start), false)
			w.Header().Set("X-EAIS-Cache", "HIT")
			w.Header().Set("X-Trace-Id", cached.TraceID)
			writeJSON(w, http.StatusOK, cached)
			return
		}
	}
	ctx = rag.WithAgentID(ctx, reqAgentID)
	ctx, acc := runtime.WithUsage(ctx)
	out, err := s.handleWithApp(ctx, targetApp, pr, contracts.AskRequest{
		ConversationID: req.ConversationID, MessageID: req.MessageID, Text: req.Text,
		Attachments: req.Attachments, RequestedOutput: req.RequestedOutput,
	}, dv)
	if err != nil {
		s.metrics.Record(tenantKey, "ERROR", time.Since(start), true)
		s.failTurn(w, r, pr, req.Text, err, 0, false, acc, dv)
		return
	}

	out.Decision.CodeVersion = runtime.BuildRevision()
	rec := traces.NewRecord(traces.Turn{Decision: out.Decision, Spans: out.Spans, TotalMs: out.TotalMs,
		UnaccountedMs: out.UnaccountedMs, Plan: out.Plan, Response: out.Response})
	if err := s.persist(r.Context(), pr, rec, acc); err != nil {
		s.metrics.Record(tenantKey, "PERSIST_ERROR", time.Since(start), true)
		fault, _ := traces.SanitizeError(err)
		status := contracts.HTTPStatus(err)

		if fault == contracts.FaultInput || fault == contracts.FaultPolicy || (fault == contracts.FaultData && runtime.SQLState(err) != "") {
			status = http.StatusInternalServerError
		}
		writeJSON(w, status, errBody{Error: "không lưu được vết của lượt này nên không giao câu trả lời (không có trace_id; xem log của server)", Fault: publicFault(fault)})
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
		"principal":          pr.ID,
		"route":              string(out.Response.Route),
		"outcome":            string(out.Response.Outcome),
		"attachments_count":  len(req.Attachments),
		"observations_count": len(out.Response.Observations),
	}, time.Now().UTC())
	s.metrics.Record(tenantKey, string(out.Response.Outcome), time.Since(start), out.Response.Outcome == contracts.OutcomeSystemFailure)
	s.recordRoomTurnForPrincipal(r.Context(), pr, req.ConversationID, req.Text, safeQuestion, out.Response.Answer, out.Response.TraceID)
	if cacheKey != "" && s.answerCache != nil {
		s.answerCache.Put(pr.TenantID, cacheKey, out.Response, defaultAnswerCacheTTL, time.Now())
		w.Header().Set("X-EAIS-Cache", "MISS")
	}
	w.Header().Set("X-Trace-Id", out.Response.TraceID)
	writeJSON(w, http.StatusOK, out.Response)
}

func (s *server) evidence(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	ctx, cancel := context.WithTimeout(r.Context(), s.askTimeout)
	defer cancel()
	var req evidenceRequest
	if status, err := decodeStrict(w, r, &req, "text, k"); err != nil {
		writeJSON(w, status, errBody{Error: err.Error(), Fault: publicFault(contracts.FaultInput)})
		return
	}
	switch n := utf8.RuneCountInString(strings.TrimSpace(req.Text)); {
	case n == 0 || n > pipeline.MaxTextRunes:
		writeJSON(w, http.StatusBadRequest, errBody{Error: fmt.Sprintf("text phải có 1–%d ký tự", pipeline.MaxTextRunes), Fault: publicFault(contracts.FaultInput)})
		return
	case req.K < 0 || req.K > maxEvidenceK:
		writeJSON(w, http.StatusBadRequest, errBody{Error: fmt.Sprintf("k phải trong 0–%d (0 = %d)", maxEvidenceK, defaultEvidenceK), Fault: publicFault(contracts.FaultInput)})
		return
	case req.K == 0:
		req.K = defaultEvidenceK
	}
	a, ok := s.appFor(pr)
	if !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được cấu hình trên máy chủ", Fault: publicFault(contracts.FaultPolicy)})
		return
	}
	name := a.RT.KnowledgeFallback
	if name == "" {
		writeJSON(w, http.StatusNotFound, errBody{Error: "pack chưa khai ý định tri thức (knowledge_fallback)"})
		return
	}
	start := time.Now()
	ev, rep, err := a.AskFor(a.DataVersionNow()).Evidence(ctx, pr, name, req.Text, req.K)
	if err != nil {
		fault, msg := traces.SanitizeError(err)
		s.log.Error("lấy đoạn tài liệu lỗi", append(evidenceLog(pr, req.Text, req.K, rep, nil, start), "fault", fault, "lỗi", msg)...)
		writeJSON(w, contracts.HTTPStatus(err), errBody{Error: "không lấy được đoạn tài liệu (xem log của server)", Fault: publicFault(fault)})
		return
	}
	if ev == nil {
		ev = []contracts.Evidence{}
	}
	s.log.Info("lấy đoạn tài liệu", evidenceLog(pr, req.Text, req.K, rep, ev, start)...)
	writeJSON(w, http.StatusOK, map[string]any{"evidence": ev})
}

func evidenceLog(pr contracts.Principal, text string, k int, rep contracts.RetrievalReport, ev []contracts.Evidence, start time.Time) []any {
	sum := sha256.Sum256([]byte(text))
	cut := func(s string) string {
		r := []rune(traces.Sanitize(strings.Join(strings.Fields(s), " ")))
		return string(r[:min(80, len(r))])
	}
	head := cut(text)
	ids := make([]string, len(ev))
	for i, e := range ev {
		ids[i] = fmt.Sprintf("%s=%.3f", e.ID, e.Confidence)
	}
	return []any{"tenant", pr.TenantID, "principal", pr.ID, "câu_băm", hex.EncodeToString(sum[:6]), "câu_đầu", head, "câu_tra", cut(rep.Query), "k", k,
		"đường", rep.Path, "số đoạn", len(ev), "đoạn", strings.Join(ids, " "), "thêm", strings.ReplaceAll(rep.Added, "\n", " | "),
		"bảng", strings.ReplaceAll(rep.Tables, "\n", " | "), "im", rep.Silence, "sàn", rep.Floored, "khôi_phục_dấu", rep.Restored, "ms", time.Since(start).Milliseconds()}
}

func (s *server) handle(ctx context.Context, pr contracts.Principal, req contracts.AskRequest, dv string) (out pipeline.Outcome, err error) {
	target, ok := s.appFor(pr)
	if !ok {
		return pipeline.Outcome{}, contracts.Errorf(contracts.FaultPolicy, "tenant không thuộc danh mục máy chủ hỗ trợ")
	}
	return s.handleWithApp(ctx, target, pr, req, dv)
}

func (s *server) resolveWorkspaceAgentConfig(ctx context.Context, pr contracts.Principal) (rolePrompt, piiMode, outOfScopeMsg, noKnowledgeMsg string) {
	wid := strings.TrimSpace(string(pr.WorkspaceID))
	if wid == "" {
		return "", "", "", ""
	}
	as, ok := s.st.(agentStore)
	if !ok {
		return "", "", "", ""
	}
	rows, err := as.ListVisibleAgents(ctx, pr.TenantID, wid, pr.ID, 100, true)
	if err != nil {
		return "", "", "", ""
	}
	var fbRole, fbPII, fbOOS, fbNK string
	for _, ag := range rows {
		st := strings.ToLower(strings.TrimSpace(ag.Status))
		if st == "disabled" || st == "archived" || st == "inactive" {
			continue
		}
		sp := strings.TrimSpace(ag.SystemPrompt)
		pm := strings.TrimSpace(ag.HarnessConfig.PIIMaskMode)
		oos := strings.TrimSpace(ag.HarnessConfig.OutOfScopeMessage)
		nk := strings.TrimSpace(ag.HarnessConfig.NoKnowledgeMessage)
		if st == "" || st == "active" {
			if sp != "" || pm != "" || oos != "" || nk != "" {
				return sp, pm, oos, nk
			}
		}
		if fbRole == "" && fbPII == "" && (sp != "" || pm != "" || oos != "" || nk != "") {
			fbRole, fbPII, fbOOS, fbNK = sp, pm, oos, nk
		}
	}
	return fbRole, fbPII, fbOOS, fbNK
}

func (s *server) handleWithApp(ctx context.Context, target *runtime.App, pr contracts.Principal, req contracts.AskRequest, dv string) (out pipeline.Outcome, err error) {
	defer func() {
		if p := recover(); p != nil {
			s.log.Error("panic trong luồng hỏi", "panic", traces.Sanitize(fmt.Sprint(p)), "stack", string(debug.Stack()))
			out, err = pipeline.Outcome{}, contracts.Errorf(contracts.FaultCode, fmt.Sprintf("panic trong luồng hỏi: %v", p))
		}
	}()
	role, piiMode, oosMsg, nkMsg := s.resolveWorkspaceAgentConfig(ctx, pr)
	if role != "" {
		ctx = pipeline.WithAgentRole(ctx, role)
	}
	if piiMode != "" {
		ctx = pipeline.WithPIIMaskMode(ctx, piiMode)
	} else if role != "" {
		ctx = pipeline.WithPIIMaskMode(ctx, pipeline.PIIMaskPartial)
	}
	if turns := s.recentRoomTurns(ctx, pr.TenantID, req.ConversationID, 3); len(turns) > 0 {
		ctx = pipeline.WithRoomHistory(ctx, turns)
	}
	out, err = target.AskFor(dv).Handle(ctx, pr, req)
	if err == nil {
		if out.Response.Outcome == contracts.OutcomeOutOfScope && oosMsg != "" {
			out.Response.Answer = oosMsg
		} else if out.Response.Outcome == contracts.OutcomeInsufficientEvidence && nkMsg != "" {
			out.Response.Answer = nkMsg
		}
	}
	return out, err
}

func (s *server) failTurn(w http.ResponseWriter, r *http.Request, pr contracts.Principal, question string, err error, status int, atAccept bool, acc *runtime.UsageAcc, dv string) {
	traceID := newRecordUUIDv7()
	appRef := s.app
	if target, ok := s.appFor(pr); ok {
		appRef = target
	}
	rec := traces.NewErrorRecord(traceID, pr, question, appRef.Now(), appRef.Versions(dv), err)
	if atAccept {
		st := &rec.Steps[0]
		st.Stage, st.Name = traces.StageAccept, "accept"
		st.Reason = "thân yêu cầu bị từ chối ở lớp HTTP trước khi vào luồng hỏi"
	}
	if status == 0 {
		status = contracts.HTTPStatus(err)
	}
	body := errBody{Error: publicMessage(rec.Fault, rec.Error), Fault: publicFault(rec.Fault)}
	if s.persist(r.Context(), pr, rec, acc) == nil {
		body.TraceID = traceID
		w.Header().Set("X-Trace-Id", traceID)
		if !isCallerFault(rec.Fault) {
			body.Error += "; tra cứu vết bằng trace_id"
		}
	} else if !isCallerFault(rec.Fault) {
		body.Error += "; vết của lượt này cũng không lưu được nên không có trace_id (xem log của server)"
	}
	writeJSON(w, status, body)
}
