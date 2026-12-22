package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/core/policy"
	storecontracts "github.com/luannt2002/eais/internal/store/contracts"
	"github.com/luannt2002/eais/observability/traces"
)

type pgBlockEventStore = storecontracts.BlockEventStore

func (s *server) recordBlockFromTrace(pr contracts.Principal, question string, rec traces.Record, resp contracts.AskResponse) {
	if resp.Outcome == contracts.OutcomeResolved {
		return
	}
	preLLM := ""
	for _, st := range rec.Steps {
		if strings.EqualFold(st.Stage, "S8") || strings.EqualFold(st.Name, "S8") {
			for _, part := range strings.Split(st.Reason, ";") {
				p := strings.TrimSpace(part)
				if strings.Contains(p, "PRE_LLM_PAYLOAD:") {
					preLLM = p
					break
				}
			}
		}
	}
	if pg, ok := any(s.st).(pgBlockEventStore); ok {
		layer, heur, reason := traces.ClassifyBlockHeuristic(string(resp.Outcome), question, preLLM)
		safeQuestion := traces.PrecutWhitespace(traces.Sanitize(strings.TrimSpace(question)), 500)
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if err := pg.UpsertBlockEvent(ctx, pr.TenantID, traces.BlockEvent{
			TraceID:         strings.TrimSpace(resp.TraceID),
			TenantID:        pr.TenantID,
			Question:        safeQuestion,
			Outcome:         strings.ToUpper(strings.TrimSpace(string(resp.Outcome))),
			Route:           strings.ToUpper(strings.TrimSpace(string(resp.Route))),
			BlockLayer:      layer,
			Heuristic:       heur,
			HeuristicReason: reason,
			PreLLMSummary:   strings.TrimSpace(preLLM),
			Verdict:         traces.VerdictUnreviewed,
		}); err != nil && s.log != nil {
			s.log.Warn("không ghi được sự kiện chặn vào PostgreSQL", "tenant", pr.TenantID, "trace_id", resp.TraceID, "err", traces.Sanitize(err.Error()))
		}
		return
	}
	if s.blockMonitor != nil {
		s.blockMonitor.Record(pr.TenantID, resp.TraceID, question, string(resp.Outcome), string(resp.Route), preLLM)
	}
}

func (s *server) auditBlocksList(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	a, ok := s.appFor(pr)
	if !ok || (!s.fullAccess(pr) && !a.RT.Policy.Allows(pr, policy.CapMetricsRead)) {
		writeJSON(w, http.StatusForbidden, errBody{Error: "không có quyền xem danh sách chặn (cần quyền metrics.read)", Fault: contracts.FaultPolicy})
		return
	}
	filter := strings.TrimSpace(r.URL.Query().Get("filter"))
	limit := 100
	if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 && n <= 200 {
			limit = n
		}
	}
	if pg, ok := any(s.st).(pgBlockEventStore); ok {
		snap, err := pg.BlockEventsSnapshot(r.Context(), pr.TenantID, filter, limit)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, errBody{Error: "không đọc được danh sách chặn từ PostgreSQL", Fault: contracts.FaultData})
			return
		}
		writeJSON(w, http.StatusOK, snap)
		return
	}
	if s.blockMonitor == nil {
		writeJSON(w, http.StatusNotImplemented, errBody{Error: "kho lưu trữ sự kiện chặn chưa được khởi tạo", Fault: contracts.FaultCode})
		return
	}
	writeJSON(w, http.StatusOK, s.blockMonitor.Snapshot(pr.TenantID, filter, limit))
}

type blockVerdictReq struct {
	Verdict string `json:"verdict"`
	Note    string `json:"note"`
}

func (s *server) auditBlockVerdict(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if _, ok := s.appFor(pr); !ok || !s.fullAccess(pr) {
		writeJSON(w, http.StatusForbidden, errBody{Error: "cần quyền quản trị toàn phạm vi để gắn nhãn chặn", Fault: contracts.FaultPolicy})
		return
	}
	traceID := strings.TrimSpace(r.PathValue("trace_id"))
	if traceID == "" {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "thiếu trace_id", Fault: contracts.FaultInput})
		return
	}
	var req blockVerdictReq
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16*1024)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "payload JSON không hợp lệ", Fault: contracts.FaultInput})
		return
	}
	verdict := traces.BlockVerdict(strings.ToUpper(strings.TrimSpace(req.Verdict)))
	if verdict != traces.VerdictTrueBlock && verdict != traces.VerdictFalseBlock && verdict != traces.VerdictUnreviewed {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "verdict phải là TRUE_BLOCK, FALSE_BLOCK hoặc UNREVIEWED", Fault: contracts.FaultInput})
		return
	}
	if pg, ok := any(s.st).(pgBlockEventStore); ok {
		updated, found, err := pg.SetBlockEventVerdict(r.Context(), pr.TenantID, traceID, verdict, req.Note, pr.ID)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, errBody{Error: "không cập nhật được verdict trong PostgreSQL", Fault: contracts.FaultData})
			return
		}
		if !found {
			writeJSON(w, http.StatusNotFound, errBody{Error: "không tìm thấy bản ghi chặn với trace_id này", Fault: contracts.FaultInput})
			return
		}
		writeJSON(w, http.StatusOK, updated)
		return
	}
	if s.blockMonitor == nil {
		writeJSON(w, http.StatusNotImplemented, errBody{Error: "kho lưu trữ sự kiện chặn chưa được khởi tạo", Fault: contracts.FaultCode})
		return
	}
	updated, ok := s.blockMonitor.SetVerdict(pr.TenantID, traceID, verdict, req.Note, pr.ID)
	if !ok {
		writeJSON(w, http.StatusNotFound, errBody{Error: "không tìm thấy bản ghi chặn với trace_id này", Fault: contracts.FaultInput})
		return
	}
	writeJSON(w, http.StatusOK, updated)
}
