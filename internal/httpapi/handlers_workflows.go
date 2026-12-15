package httpapi

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/platform/pgstore"
)

type workflowRunLister interface {
	workflowRunStore
	ListWorkflowRuns(ctx context.Context, tenantID contracts.TenantID, limit int) ([]pgstore.WorkflowRun, error)
}

type saveWorkflowRunRequest struct {
	RunID      string         `json:"run_id"`
	GraphID    string         `json:"graph_id"`
	Status     string         `json:"status"`
	Checkpoint map[string]any `json:"checkpoint,omitempty"`
	ApprovalID string         `json:"approval_id,omitempty"`
	ErrorText  string         `json:"error_text,omitempty"`
}

func (s *server) workflowRunsList(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if !s.fullAccess(pr) {
		writeJSON(w, http.StatusForbidden, errBody{Error: "cần quyền quản trị toàn phạm vi để xem lịch sử workflow", Fault: contracts.FaultPolicy})
		return
	}
	ws, ok := any(s.st).(workflowRunLister)
	if !ok || ws == nil {
		writeJSON(w, http.StatusOK, map[string]any{"tenant_id": pr.TenantID, "count": 0, "items": []pgstore.WorkflowRun{}})
		return
	}
	items, err := ws.ListWorkflowRuns(r.Context(), pr.TenantID, 50)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errBody{Error: "không đọc được danh sách workflow runs", Fault: contracts.FaultCode})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"tenant_id": pr.TenantID,
		"count":     len(items),
		"items":     items,
	})
}

func (s *server) workflowRunsSave(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if !s.fullAccess(pr) {
		writeJSON(w, http.StatusForbidden, errBody{Error: "cần quyền quản trị toàn phạm vi để lưu checkpoint workflow", Fault: contracts.FaultPolicy})
		return
	}
	ws, ok := any(s.st).(workflowRunStore)
	if !ok || ws == nil {
		writeJSON(w, http.StatusNotImplemented, errBody{Error: "kho lưu trữ chưa hỗ trợ durable workflow runs", Fault: contracts.FaultCode})
		return
	}
	var req saveWorkflowRunRequest
	if status, err := decodeStrict(w, r, &req, "run_id, graph_id, status, checkpoint, approval_id, error_text"); err != nil {
		writeJSON(w, status, errBody{Error: err.Error(), Fault: contracts.FaultInput})
		return
	}
	status := pgstore.WorkflowStatus(strings.TrimSpace(req.Status))
	if status == "" {
		status = pgstore.WorkflowRunning
	}
	if !status.Valid() {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "trạng thái workflow không hợp lệ", Fault: contracts.FaultInput})
		return
	}
	run := pgstore.WorkflowRun{
		RunID:      strings.TrimSpace(req.RunID),
		TenantID:   pr.TenantID,
		GraphID:    strings.TrimSpace(req.GraphID),
		Status:     string(status),
		Checkpoint: req.Checkpoint,
		ApprovalID: strings.TrimSpace(req.ApprovalID),
		ErrorText:  strings.TrimSpace(req.ErrorText),
	}
	if run.RunID == "" || run.GraphID == "" {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "thiếu run_id hoặc graph_id", Fault: contracts.FaultInput})
		return
	}
	if err := ws.SaveWorkflowRun(r.Context(), run); err != nil {
		writeJSON(w, http.StatusInternalServerError, errBody{Error: "không lưu được workflow run", Fault: contracts.FaultCode})
		return
	}
	s.recordAudit(r.Context(), pr.TenantID, run.RunID, "workflow.checkpoint", map[string]any{
		"graph_id":    run.GraphID,
		"status":      run.Status,
		"approval_id": run.ApprovalID,
		"actor":       pr.ID,
	}, time.Now().UTC())
	writeJSON(w, http.StatusOK, run)
}
