package httpapi

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/luannt2002/eais/core/contracts"
	storecontracts "github.com/luannt2002/eais/internal/store/contracts"
	"github.com/luannt2002/eais/observability/traces"
)

type qaFeedbackStore = storecontracts.QAFeedbackStore

type qaFeedbackCreateInput struct {
	TraceID        string `json:"trace_id"`
	ConversationID string `json:"conversation_id"`
	Question       string `json:"question"`
	Answer         string `json:"answer"`
	Outcome        string `json:"outcome"`
	Verdict        string `json:"verdict"`
	Category       string `json:"category"`
	Severity       string `json:"severity"`
	Comment        string `json:"comment"`
	Status         string `json:"status"`
	HandlerNote    string `json:"handler_note"`
}

type qaFeedbackUpdateInput struct {
	Verdict     *string `json:"verdict"`
	Category    *string `json:"category"`
	Severity    *string `json:"severity"`
	Comment     *string `json:"comment"`
	Status      *string `json:"status"`
	HandlerNote *string `json:"handler_note"`
}

var (
	validFeedbackVerdicts = map[string]bool{"pass": true, "issue": true, "suggestion": true}
	validFeedbackSeverity = map[string]bool{"P0": true, "P1": true, "P2": true, "P3": true}
	validFeedbackStatuses = map[string]bool{"open": true, "in_progress": true, "fixed": true, "wont_fix": true}
)

func (s *server) ensureFeedbackScope(w http.ResponseWriter, r *http.Request, pr contracts.Principal) (qaFeedbackStore, string, string, bool) {
	a, ok := s.appFor(pr)
	if !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return nil, "", "", false
	}
	wid := strings.ToLower(strings.TrimSpace(r.PathValue("id")))
	aid := strings.ToLower(strings.TrimSpace(r.PathValue("agent_id")))
	if wid == "" || aid == "" {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "thiếu workspace_id hoặc agent_id", Fault: contracts.FaultInput})
		return nil, "", "", false
	}
	actorLevel := a.RT.Policy.RoleLevel(pr)
	if ws, okWS := any(s.st).(workspaceStore); okWS {
		if !s.ensureWorkspaceAccess(r.Context(), ws, pr, actorLevel, wid) {
			writeJSON(w, http.StatusForbidden, errBody{Error: "không có quyền truy cập workspace này", Fault: contracts.FaultPolicy})
			return nil, "", "", false
		}
	}
	fs, okFS := any(s.st).(qaFeedbackStore)
	if !okFS {
		writeJSON(w, http.StatusNotImplemented, errBody{Error: "store chưa hỗ trợ ghi nhận QA", Fault: contracts.FaultCode})
		return nil, "", "", false
	}
	return fs, wid, aid, true
}

func (s *server) qaFeedbackList(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	fs, wid, aid, ok := s.ensureFeedbackScope(w, r, pr)
	if !ok {
		return
	}
	status := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("status")))
	rows, err := fs.ListQAFeedback(r.Context(), pr.TenantID, wid, aid, status)
	if err != nil {
		fault, msg := traces.SanitizeError(err)
		writeJSON(w, contracts.HTTPStatus(err), errBody{Error: msg, Fault: publicFault(fault)})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"tenant_id":    pr.TenantID,
		"workspace_id": wid,
		"agent_id":     aid,
		"items":        rows,
	})
}

func (s *server) qaFeedbackCreate(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	fs, wid, aid, ok := s.ensureFeedbackScope(w, r, pr)
	if !ok {
		return
	}
	var in qaFeedbackCreateInput
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&in); err != nil {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "JSON không hợp lệ", Fault: contracts.FaultInput})
		return
	}
	comment := strings.TrimSpace(in.Comment)
	if comment == "" {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "vui lòng nhập nội dung nhận xét / bình luận", Fault: contracts.FaultInput})
		return
	}
	verdict := strings.ToLower(strings.TrimSpace(in.Verdict))
	if verdict == "" {
		verdict = "issue"
	}
	if !validFeedbackVerdicts[verdict] {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "verdict không hợp lệ (pass|issue|suggestion)", Fault: contracts.FaultInput})
		return
	}
	severity := strings.ToUpper(strings.TrimSpace(in.Severity))
	if severity == "" {
		severity = "P2"
	}
	if !validFeedbackSeverity[severity] {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "severity không hợp lệ (P0|P1|P2|P3)", Fault: contracts.FaultInput})
		return
	}
	status := strings.ToLower(strings.TrimSpace(in.Status))
	if status == "" {
		status = "open"
	}
	if !validFeedbackStatuses[status] {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "status không hợp lệ (open|in_progress|fixed|wont_fix)", Fault: contracts.FaultInput})
		return
	}
	category := strings.ToLower(strings.TrimSpace(in.Category))
	if category == "" {
		category = "wrong_answer"
	}
	row, err := fs.CreateQAFeedback(r.Context(), pr.TenantID, storecontracts.QAFeedbackRow{
		WorkspaceID:    wid,
		AgentID:        aid,
		TraceID:        strings.TrimSpace(in.TraceID),
		ConversationID: strings.TrimSpace(in.ConversationID),
		Question:       strings.TrimSpace(in.Question),
		Answer:         strings.TrimSpace(in.Answer),
		Outcome:        strings.TrimSpace(in.Outcome),
		Verdict:        verdict,
		Category:       category,
		Severity:       severity,
		Comment:        comment,
		Status:         status,
		HandlerNote:    strings.TrimSpace(in.HandlerNote),
		CreatedBy:      pr.ID,
		UpdatedBy:      pr.ID,
	})
	if err != nil {
		fault, msg := traces.SanitizeError(err)
		writeJSON(w, contracts.HTTPStatus(err), errBody{Error: msg, Fault: publicFault(fault)})
		return
	}
	writeJSON(w, http.StatusCreated, row)
}

func (s *server) qaFeedbackUpdate(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	fs, wid, aid, ok := s.ensureFeedbackScope(w, r, pr)
	if !ok {
		return
	}
	fid := strings.TrimSpace(r.PathValue("feedback_id"))
	if fid == "" {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "thiếu feedback_id", Fault: contracts.FaultInput})
		return
	}
	var in qaFeedbackUpdateInput
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&in); err != nil {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "JSON không hợp lệ", Fault: contracts.FaultInput})
		return
	}
	patch := storecontracts.QAFeedbackPatch{UpdatedBy: pr.ID}
	if in.Verdict != nil {
		v := strings.ToLower(strings.TrimSpace(*in.Verdict))
		if !validFeedbackVerdicts[v] {
			writeJSON(w, http.StatusBadRequest, errBody{Error: "verdict không hợp lệ", Fault: contracts.FaultInput})
			return
		}
		patch.Verdict = &v
	}
	if in.Severity != nil {
		sv := strings.ToUpper(strings.TrimSpace(*in.Severity))
		if !validFeedbackSeverity[sv] {
			writeJSON(w, http.StatusBadRequest, errBody{Error: "severity không hợp lệ", Fault: contracts.FaultInput})
			return
		}
		patch.Severity = &sv
	}
	if in.Status != nil {
		st := strings.ToLower(strings.TrimSpace(*in.Status))
		if !validFeedbackStatuses[st] {
			writeJSON(w, http.StatusBadRequest, errBody{Error: "status không hợp lệ", Fault: contracts.FaultInput})
			return
		}
		patch.Status = &st
	}
	if in.Category != nil {
		cat := strings.ToLower(strings.TrimSpace(*in.Category))
		patch.Category = &cat
	}
	if in.Comment != nil {
		c := strings.TrimSpace(*in.Comment)
		if c == "" {
			writeJSON(w, http.StatusBadRequest, errBody{Error: "bình luận không được để trống", Fault: contracts.FaultInput})
			return
		}
		patch.Comment = &c
	}
	if in.HandlerNote != nil {
		hn := strings.TrimSpace(*in.HandlerNote)
		patch.HandlerNote = &hn
	}
	row, found, err := fs.UpdateQAFeedback(r.Context(), pr.TenantID, wid, aid, fid, patch)
	if err != nil {
		fault, msg := traces.SanitizeError(err)
		writeJSON(w, contracts.HTTPStatus(err), errBody{Error: msg, Fault: publicFault(fault)})
		return
	}
	if !found {
		writeJSON(w, http.StatusNotFound, errBody{Error: "không tìm thấy ghi nhận QA", Fault: contracts.FaultInput})
		return
	}
	writeJSON(w, http.StatusOK, row)
}

func (s *server) qaFeedbackDelete(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	fs, wid, aid, ok := s.ensureFeedbackScope(w, r, pr)
	if !ok {
		return
	}
	fid := strings.TrimSpace(r.PathValue("feedback_id"))
	if fid == "" {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "thiếu feedback_id", Fault: contracts.FaultInput})
		return
	}
	affected, err := fs.DeleteQAFeedback(r.Context(), pr.TenantID, wid, aid, fid)
	if err != nil {
		fault, msg := traces.SanitizeError(err)
		writeJSON(w, contracts.HTTPStatus(err), errBody{Error: msg, Fault: publicFault(fault)})
		return
	}
	if affected == 0 {
		writeJSON(w, http.StatusNotFound, errBody{Error: "không tìm thấy ghi nhận QA", Fault: contracts.FaultInput})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true, "feedback_id": fid})
}
