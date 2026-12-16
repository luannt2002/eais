package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/execution/approvals"
	"github.com/luannt2002/eais/execution/sqlguard"
	"github.com/luannt2002/eais/platform/pgstore"
)

type workflowRunStore interface {
	GetWorkflowRunByApproval(ctx context.Context, tenantID contracts.TenantID, approvalID string) (pgstore.WorkflowRun, bool, error)
	SaveWorkflowRun(ctx context.Context, run pgstore.WorkflowRun) error
}

type submitApprovalRequest struct {
	Action  string         `json:"action"`
	Summary string         `json:"summary"`
	Payload map[string]any `json:"payload,omitempty"`
}

type decideApprovalRequest struct {
	Decision string `json:"decision"`
	Reason   string `json:"reason,omitempty"`
}

func (s *server) approvalsSubmit(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if _, ok := s.appFor(pr); !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được cấu hình trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	var req submitApprovalRequest
	if status, err := decodeStrict(w, r, &req, "action, summary, payload"); err != nil {
		writeJSON(w, status, errBody{Error: err.Error(), Fault: contracts.FaultInput})
		return
	}
	rec, err := s.approvals.Submit(r.Context(), pr.TenantID, pr.ID, req.Action, req.Summary, req.Payload)
	if err != nil {
		status, msg := mapApprovalErr(err)
		writeJSON(w, status, errBody{Error: msg, Fault: contracts.FaultInput})
		return
	}
	s.recordAudit(r.Context(), pr.TenantID, rec.ID, "approval.submit", map[string]any{
		"requested_by": pr.ID,
		"action":       rec.Action,
	}, rec.CreatedAt)
	writeJSON(w, http.StatusCreated, rec)
}

func (s *server) approvalsList(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if !s.fullAccess(pr) {
		writeJSON(w, http.StatusForbidden, errBody{Error: "vai của bạn không được phép xem hộp thư phê duyệt", Fault: contracts.FaultPolicy})
		return
	}
	items, err := s.approvals.List(r.Context(), pr.TenantID, r.URL.Query().Get("status"))
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errBody{Error: "không đọc được danh sách phê duyệt", Fault: contracts.FaultCode})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"tenant_id": pr.TenantID,
		"count":     len(items),
		"items":     items,
	})
}

func (s *server) approvalsDecide(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if !s.fullAccess(pr) {
		writeJSON(w, http.StatusForbidden, errBody{Error: "vai của bạn không được phép phê duyệt yêu cầu", Fault: contracts.FaultPolicy})
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	var req decideApprovalRequest
	if status, err := decodeStrict(w, r, &req, "decision, reason"); err != nil {
		writeJSON(w, status, errBody{Error: err.Error(), Fault: contracts.FaultInput})
		return
	}
	decision := strings.ToLower(strings.TrimSpace(req.Decision))
	if decision != "approve" && decision != "reject" {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "decision phải là 'approve' hoặc 'reject'", Fault: contracts.FaultInput})
		return
	}
	rec, err := s.approvals.Decide(r.Context(), pr.TenantID, id, pr.ID, decision == "approve", req.Reason)
	if err != nil {
		status, msg := mapApprovalErr(err)
		writeJSON(w, status, errBody{Error: msg, Fault: contracts.FaultPolicy})
		return
	}
	s.recordAudit(r.Context(), pr.TenantID, rec.ID, "approval."+decision, map[string]any{
		"decided_by": pr.ID,
		"status":     string(rec.Status),
	}, time.Now().UTC())
	var toolExecResult any
	var toolExecErr error
	if decision == "approve" && strings.HasPrefix(rec.Action, "tool.execute:") {
		toolName := strings.TrimPrefix(rec.Action, "tool.execute:")
		argsRaw, _ := rec.Payload["arguments"].(string)
		toolExecResult, toolExecErr = s.executeApprovedTool(r.Context(), pr.TenantID, toolName, argsRaw)
		auditMeta := map[string]any{
			"approval_id": rec.ID,
			"tool_name":   toolName,
			"decided_by":  pr.ID,
			"ok":          toolExecErr == nil,
		}
		if toolExecErr != nil {
			auditMeta["error"] = toolExecErr.Error()
		}
		s.recordAudit(r.Context(), pr.TenantID, "tool-exec-apr-"+rec.ID, "tool.execute_after_approval", auditMeta, time.Now().UTC())
	} else if decision == "approve" && strings.HasPrefix(rec.Action, "sql.write:") {
		renderedWrite, _ := rec.Payload["rendered_write"].(string)
		dsnEnv, _ := rec.Payload["dsn_env"].(string)
		var allowedTables []string
		if rawTables, ok := rec.Payload["allowed_tables"].([]string); ok {
			allowedTables = rawTables
		} else if rawSlice, ok := rec.Payload["allowed_tables"].([]any); ok {
			for _, item := range rawSlice {
				if s, ok := item.(string); ok {
					allowedTables = append(allowedTables, s)
				}
			}
		}
		var writeArgs []any
		if rawArgs, ok := rec.Payload["write_args"].([]any); ok {
			writeArgs = rawArgs
		}
		if strings.EqualFold(strings.TrimSpace(rec.RequestedBy), strings.TrimSpace(pr.ID)) {
			toolExecErr = contracts.Errorf(contracts.FaultPolicy, "người tạo phiếu không thể tự duyệt lệnh ghi SQL")
		} else if err := sqlguard.ValidateApprovedWriteSQL(renderedWrite, allowedTables...); err != nil {
			toolExecErr = err
		} else if strings.TrimSpace(dsnEnv) != "" {
			affected, werr := pgstore.ExecApprovedWriteSQL(r.Context(), dsnEnv, renderedWrite, allowedTables, writeArgs...)
			toolExecErr = werr
			if werr == nil {
				toolExecResult = map[string]any{"status": "executed", "rows_affected": affected}
			}
		} else {
			toolExecResult = map[string]any{"status": "approved_dry_run", "sql": renderedWrite, "args": len(writeArgs)}
		}
		auditMeta := map[string]any{
			"approval_id": rec.ID,
			"action":      rec.Action,
			"decided_by":  pr.ID,
			"ok":          toolExecErr == nil,
		}
		if toolExecErr != nil {
			auditMeta["error"] = toolExecErr.Error()
		}
		s.recordAudit(r.Context(), pr.TenantID, "sql-write-apr-"+rec.ID, "sql.write_after_approval", auditMeta, time.Now().UTC())
	}
	if ws, ok := any(s.st).(workflowRunStore); ok && ws != nil {
		if run, found, werr := ws.GetWorkflowRunByApproval(r.Context(), pr.TenantID, rec.ID); werr != nil {
			s.log.Warn("không đọc được workflow run gắn approval", "tenant", pr.TenantID, "approval_id", rec.ID, "err", werr)
		} else if found {
			if decision == "approve" {
				if toolExecErr != nil {
					run.Status = string(pgstore.WorkflowFailed)
					run.ErrorText = toolExecErr.Error()
				} else if toolExecResult != nil {
					run.Status = string(pgstore.WorkflowCompleted)
				} else {
					run.Status = string(pgstore.WorkflowResumed)
				}
			} else {
				run.Status = string(pgstore.WorkflowRejected)
				run.ErrorText = strings.TrimSpace(req.Reason)
			}
			if serr := ws.SaveWorkflowRun(r.Context(), run); serr != nil {
				s.log.Warn("không cập nhật được trạng thái workflow run", "tenant", pr.TenantID, "run_id", run.RunID, "err", serr)
			} else {
				w.Header().Set("X-Workflow-Run-Id", run.RunID)
				w.Header().Set("X-Workflow-Status", run.Status)
				s.recordAudit(r.Context(), pr.TenantID, run.RunID, "workflow."+run.Status, map[string]any{
					"approval_id": rec.ID,
					"graph_id":    run.GraphID,
					"decided_by":  pr.ID,
				}, time.Now().UTC())
			}
		}
	}
	if toolExecResult != nil || toolExecErr != nil {
		resp := map[string]any{"approval": rec, "id": rec.ID, "status": rec.Status}
		if toolExecErr != nil {
			resp["execution_error"] = toolExecErr.Error()
		} else {
			resp["execution"] = toolExecResult
		}
		writeJSON(w, http.StatusOK, resp)
		return
	}
	writeJSON(w, http.StatusOK, rec)
}

func mapApprovalErr(err error) (int, string) {
	switch {
	case errors.Is(err, approvals.ErrInvalidInput):
		return http.StatusBadRequest, "cần khai báo đầy đủ action và summary cho yêu cầu phê duyệt"
	case errors.Is(err, approvals.ErrNotFound):
		return http.StatusNotFound, "không tìm thấy yêu cầu phê duyệt trong tenant hiện tại"
	case errors.Is(err, approvals.ErrAlreadyDecided):
		return http.StatusConflict, "yêu cầu phê duyệt đã được xử lý trước đó"
	case errors.Is(err, approvals.ErrSelfApproval):
		return http.StatusForbidden, "không thể tự phê duyệt yêu cầu do chính mình tạo (nguyên tắc 4 mắt)"
	default:
		return http.StatusInternalServerError, "lỗi xử lý yêu cầu phê duyệt"
	}
}
