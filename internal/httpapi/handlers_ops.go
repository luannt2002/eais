package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/core/module"
	"github.com/luannt2002/eais/internal/runtime"
	storecontracts "github.com/luannt2002/eais/internal/store/contracts"
	"github.com/luannt2002/eais/observability/traces"
	"io"
	"mime"
	"net/http"
	"slices"
	"strings"
	"time"
)

func (s *server) commandsList(w http.ResponseWriter, _ *http.Request, pr contracts.Principal) {
	targetApp, ok := s.appFor(pr)
	if !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant không thuộc danh mục máy chủ hỗ trợ", Fault: publicFault(contracts.FaultPolicy)})
		return
	}
	names := make([]string, 0, len(targetApp.Cmds))
	for name, p := range targetApp.Cmds {
		if p != nil {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	writeJSON(w, http.StatusOK, map[string]any{
		"tenant_id": pr.TenantID,
		"commands":  names,
	})
}

func (s *server) command(p module.CommandPipeline) func(http.ResponseWriter, *http.Request, contracts.Principal) {
	return func(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
		deadline(w, 2*s.askTimeout)
		start := time.Now()

		targetApp, ok := s.appFor(pr)
		if !ok {
			targetApp = s.app
		}
		vctx, vcancel := context.WithTimeout(r.Context(), s.askTimeout)
		dv, verr := targetApp.LoadedVersion(vctx, pr.TenantID)
		vcancel()
		if verr != nil {
			s.log.Error("không đọc được phiên bản dữ liệu của lượt lệnh (vết khai không biết)", "tenant", pr.TenantID, "principal", pr.ID, "lỗi", traces.Sanitize(verr.Error()))
		}
		req, status, bad, err := decodeCommand(w, r)
		var out module.CommandExecution
		vers := targetApp.Versions(dv)
		if err != nil {
			s.log.Warn("thân lệnh bị từ chối ở lớp HTTP", "lý do", traces.Sanitize(err.Error()), "tenant", pr.TenantID, "principal", pr.ID)
			out = p.Malformed(pr, targetApp.Now(), vers.Pack, vers.Code, vers.Data, time.Since(start).Milliseconds(), bad...)
		} else {
			ctx, cancel := context.WithTimeout(r.Context(), s.askTimeout)
			defer cancel()
			out = p.Run(ctx, pr, req, targetApp.Now(), vers.Pack, vers.Code, vers.Data, time.Since(start).Milliseconds())
			status = out.HTTPStatus
		}
		if out.Cause != nil {
			fault, msg := traces.SanitizeError(out.Cause)
			s.log.Error("lệnh gặp lỗi hạ tầng hoặc mã", "trace_id", out.TraceID, "tenant", pr.TenantID, "principal", pr.ID, "fault", fault, "lỗi", msg)
		}
		payload := out.Payload
		if rec, ok := out.Record.(traces.Record); ok {
			if s.persistTrace(r.Context(), pr, rec) == nil {
				w.Header().Set("X-Trace-Id", out.TraceID)
			} else if raw, merr := json.Marshal(payload); merr == nil {
				var m map[string]any
				if json.Unmarshal(raw, &m) == nil {
					delete(m, "trace_id")
					payload = m
				}
			}
		}
		writeJSON(w, status, payload)
	}
}

func (s *server) persistTrace(ctx context.Context, pr contracts.Principal, rec traces.Record) error {
	sctx, cancel := context.WithTimeout(context.WithoutCancel(contracts.WithTenant(ctx, pr.TenantID)), saveTimeout)
	defer cancel()
	err := retry(sctx, func() error { _, err := s.st.SaveDecision(sctx, rec); return err })
	if err != nil {
		s.cnt.TraceSaveFailed.Add(1)
		fault, msg := traces.SanitizeError(err)
		s.log.Error("KHÔNG lưu được vết của lệnh (kết quả lệnh không đổi)",
			"event", "trace_persist_fallback",
			"trace_id", rec.Decision.TraceID,
			"tenant", pr.TenantID,
			"principal", pr.ID,
			"route", rec.Decision.Route,
			"outcome", rec.Decision.Outcome,
			"total_ms", rec.TotalMs,
			"fault", fault,
			"lỗi", msg,
		)
	}
	return err
}

func decodeCommand(w http.ResponseWriter, r *http.Request) (req module.CommandRequest, status int, bad []string, err error) {
	if mt, _, perr := mime.ParseMediaType(r.Header.Get("Content-Type")); perr != nil || mt != "application/json" {
		return req, http.StatusUnsupportedMediaType, nil, inputErr("Content-Type phải là application/json")
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxCommandBody))
	dec.DisallowUnknownFields()
	if derr := dec.Decode(&req); derr != nil {
		var tooBig *http.MaxBytesError
		var typeErr *json.UnmarshalTypeError
		switch {
		case errors.As(derr, &tooBig):
			return req, http.StatusRequestEntityTooLarge, nil, inputErr(fmt.Sprintf("thân yêu cầu quá %d byte", maxCommandBody))
		case errors.Is(derr, io.EOF):
			return req, http.StatusBadRequest, nil, inputErr("thân yêu cầu rỗng")
		case strings.HasPrefix(derr.Error(), "json: unknown field "):
			name := strings.Trim(strings.TrimPrefix(derr.Error(), "json: unknown field "), `"`)
			return req, http.StatusBadRequest, []string{clipRunes(name, 64)}, inputErr("trường lạ: thân chỉ nhận command_id, subject_key, metric, day")
		case errors.As(derr, &typeErr) && slices.Contains([]string{"command_id", "subject_key", "metric", "day"}, typeErr.Field):
			return req, http.StatusBadRequest, []string{typeErr.Field}, inputErr("trường " + typeErr.Field + " phải là chuỗi")
		}
		return req, http.StatusBadRequest, nil, inputErr("thân yêu cầu không phải JSON hợp lệ")
	}
	if _, terr := dec.Token(); !errors.Is(terr, io.EOF) {
		return req, http.StatusBadRequest, nil, inputErr("thân yêu cầu có nội dung thừa sau đối tượng JSON")
	}
	return req, 0, nil, nil
}

func clipRunes(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}

func (s *server) fullAccess(pr contracts.Principal) bool {
	a, ok := s.appFor(pr)
	return ok && fullAccess(a.RT.Policy, pr)
}

func (s *server) withTenantIngestLock(ctx context.Context, tid contracts.TenantID, fn func(context.Context) error) error {
	if lk, ok := any(s.st).(tenantAdvisoryLocker); ok && lk != nil {
		return lk.WithTenantAdvisoryLock(ctx, tid, fn)
	}
	return fn(ctx)
}

func (s *server) notifyTenantIngest(tid contracts.TenantID) {
	if n, ok := any(s.st).(tenantInvalidationNotifier); ok {
		nctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		if err := n.NotifyTenantInvalidate(nctx, tid, "ingest"); err != nil && s.log != nil {
			s.log.Warn("không gửi được tín hiệu ingest đa pod", "tenant", tid, "err", traces.Sanitize(err.Error()))
		}
		cancel()
	}
}

func (s *server) ingest(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	deadline(w, ingestTimeout+time.Minute)
	if !s.fullAccess(pr) {
		s.cnt.IngestDenied.Add(1)
		s.log.Warn("từ chối nạp lại dữ liệu: vai không đủ quyền", "tenant", pr.TenantID, "principal", pr.ID, "roles", pr.Roles)
		writeJSON(w, http.StatusForbidden, errBody{Error: "vai của bạn không được phép nạp lại dữ liệu", Fault: contracts.FaultPolicy})
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxIngestBody))
	if t := bytes.TrimSpace(body); err != nil || (len(t) != 0 && string(t) != "{}") {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "thân yêu cầu phải rỗng hoặc {}: nạp lại dùng thư mục dữ liệu đã cấu hình, không nhận đường dẫn hay tham số", Fault: contracts.FaultInput})
		return
	}
	tmu := s.tenantIngestMutex(pr.TenantID)
	if !tmu.TryLock() {
		writeJSON(w, http.StatusConflict, errBody{Error: "đang có một lần nạp khác; thử lại sau", Fault: contracts.FaultData})
		return
	}
	defer tmu.Unlock()
	a, ok := s.appFor(pr)
	if !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được cấu hình trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), ingestTimeout)
	defer cancel()
	var rep runtime.IngestReport
	err = s.withTenantIngestLock(ctx, pr.TenantID, func(lctx context.Context) error {
		if strings.TrimSpace(a.DataRoot) == "" {
			t0 := time.Now()
			invalidateCatalogCacheForTenant(pr.TenantID)
			invalidateDocAdvisoryCacheForTenant(pr.TenantID)
			rep = runtime.IngestReport{ElapsedMs: time.Since(t0).Milliseconds()}
			return nil
		}
		var ierr error
		rep, ierr = a.Ingest(lctx)
		return ierr
	})
	if err != nil {
		fault, msg := traces.SanitizeError(err)
		s.log.Error("nạp lại dữ liệu thất bại", "tenant", pr.TenantID, "principal", pr.ID, "fault", fault, "lỗi", msg)
		public := publicMessage(fault, msg)
		if fault == contracts.FaultData {
			public = msg
			if code := runtime.SQLState(err); code != "" {
				public = "cơ sở dữ liệu từ chối dữ liệu nạp (SQLSTATE " + code + "); chi tiết ở log của server"
			}
		}
		writeJSON(w, contracts.HTTPStatus(err), errBody{Error: public, Fault: publicFault(fault)})
		return
	}
	if s.answerCache != nil {
		s.answerCache.InvalidateTenant(pr.TenantID)
	}
	s.notifyTenantIngest(pr.TenantID)
	s.log.Info("đã nạp lại dữ liệu", "tenant", pr.TenantID, "principal", pr.ID, "load_id", rep.LoadID, "observations", rep.Observations,
		"quarantined", rep.Quarantined, "quarantine_new", rep.NewQuarantine, "held", rep.Held, "kept_published", len(rep.KeptPublished), "ms", rep.ElapsedMs)
	writeJSON(w, http.StatusOK, rep)
}

type traceResponse struct {
	Record traces.Record           `json:"record"`
	Usage  []usageJSON             `json:"usage"`
	Hints  []traces.DiagnosticHint `json:"hints,omitempty"`
}

type usageJSON struct {
	Model        string `json:"model"`
	Calls        int    `json:"calls"`
	InputTokens  int    `json:"input_tokens"`
	OutputTokens int    `json:"output_tokens"`
	CacheRead    int    `json:"cache_read"`
	CacheWrite   int    `json:"cache_write"`
}

func (s *server) traceGet(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	deadline(w, 30*time.Second)
	ctx := contracts.WithTenant(r.Context(), pr.TenantID)
	id := r.PathValue("id")
	rec, err := s.st.Decision(ctx, id)
	if err == nil && rec.Decision.Principal != pr.ID && !s.fullAccess(pr) {
		err = storecontracts.ErrNotFound
	}
	var usage []storecontracts.UsageRecord
	if err == nil {
		usage, err = s.st.Usage(ctx, id)
	}
	if errors.Is(err, storecontracts.ErrNotFound) {
		writeJSON(w, http.StatusNotFound, errBody{Error: "không có vết với mã này", Fault: contracts.FaultInput})
		return
	}
	if err != nil {
		fault, msg := traces.SanitizeError(err)
		s.log.Error("đọc vết thất bại", "trace_id", traces.Sanitize(id), "tenant", pr.TenantID, "fault", fault, "lỗi", msg)
		writeJSON(w, contracts.HTTPStatus(err), errBody{Error: publicMessage(fault, msg), Fault: publicFault(fault)})
		return
	}
	if r.URL.Query().Get("format") == "table" {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		fmt.Fprint(w, traces.FormatTable(rec), formatUsage(usage))
		return
	}
	out := traceResponse{
		Record: rec,
		Usage:  []usageJSON{},
		Hints: traces.ComputeHints(traces.TurnSummary{
			TotalMs:        rec.TotalMs,
			ReplyLen:       len([]rune(rec.Decision.Answer)),
			RetrievedCount: len(rec.Decision.Evidence),
			HasKBTool:      rec.Decision.Route == string(contracts.RouteRAG),
			GroundedAnswer: rec.Decision.Outcome == string(contracts.OutcomeResolved),
		}),
	}
	for _, u := range usage {
		out.Usage = append(out.Usage, usageJSON{Model: u.Model, Calls: u.Calls, InputTokens: u.Tokens.InputTokens,
			OutputTokens: u.Tokens.OutputTokens, CacheRead: u.Tokens.CacheRead, CacheWrite: u.Tokens.CacheWrite})
	}
	writeJSON(w, http.StatusOK, out)
}

func formatUsage(usage []storecontracts.UsageRecord) string {
	var b strings.Builder
	b.WriteString("\nUSAGE MODEL\n")
	if len(usage) == 0 {
		b.WriteString("  (chưa có bản ghi)\n")
	}
	for _, u := range usage {
		fmt.Fprintf(&b, "  %s: %d lời gọi, %d token vào, %d token ra\n", u.Model, u.Calls, u.Tokens.InputTokens, u.Tokens.OutputTokens)
	}
	return b.String()
}
