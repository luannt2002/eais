package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/execution/approvals"
	"github.com/luannt2002/eais/pkg/sqlguard"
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

	var execOut any
	var execErr error
	if decision == "approve" {
		execOut, execErr = s.runApprovedAction(r.Context(), pr, rec)
	}
	s.syncApprovalWorkflow(w, r.Context(), pr, rec, decision, req.Reason, execOut, execErr)
	if execOut != nil || execErr != nil {
		resp := map[string]any{"approval": rec, "id": rec.ID, "status": rec.Status}
		if execErr != nil {
			resp["execution_error"] = execErr.Error()
		} else {
			resp["execution"] = execOut
		}
		writeJSON(w, http.StatusOK, resp)
		return
	}
	writeJSON(w, http.StatusOK, rec)
}

func (s *server) approvalActionRegistry() *approvals.ActionRegistry {
	reg := approvals.NewActionRegistry()
	reg.RegisterPrefix("tool.execute:", s.execApprovedToolAction)
	reg.RegisterPrefix("sql.write:", s.execApprovedSQLWriteAction)
	return reg
}

func (s *server) runApprovedAction(ctx context.Context, pr contracts.Principal, rec approvals.Record) (any, error) {
	res, matched, err := s.approvalActionRegistry().Execute(ctx, pr, rec)
	if !matched {
		return nil, nil
	}
	meta := res.AuditMeta
	if meta == nil {
		meta = map[string]any{}
	}
	meta["ok"] = err == nil
	if err != nil {
		meta["error"] = err.Error()
	}
	s.recordAudit(ctx, pr.TenantID, res.AuditID, res.AuditKind, meta, time.Now().UTC())
	return res.Output, err
}

func (s *server) execApprovedToolAction(ctx context.Context, pr contracts.Principal, rec approvals.Record, toolName string) (approvals.ActionResult, error) {
	argsRaw, _ := rec.Payload["arguments"].(string)
	out, err := s.executeApprovedTool(ctx, pr.TenantID, toolName, argsRaw)
	return approvals.ActionResult{
		Output:    out,
		AuditID:   "tool-exec-apr-" + rec.ID,
		AuditKind: "tool.execute_after_approval",
		AuditMeta: map[string]any{"approval_id": rec.ID, "tool_name": toolName, "decided_by": pr.ID},
	}, err
}

func (s *server) execApprovedSQLWriteAction(ctx context.Context, pr contracts.Principal, rec approvals.Record, _ string) (approvals.ActionResult, error) {
	res := approvals.ActionResult{
		AuditID:   "sql-write-apr-" + rec.ID,
		AuditKind: "sql.write_after_approval",
		AuditMeta: map[string]any{"approval_id": rec.ID, "action": rec.Action, "decided_by": pr.ID},
	}
	renderedWrite, _ := rec.Payload["rendered_write"].(string)
	dsnEnv, _ := rec.Payload["dsn_env"].(string)
	connMode, _ := rec.Payload["connection_mode"].(string)
	allowedTables := extractStringSlice(rec.Payload["allowed_tables"])
	writeArgs, _ := rec.Payload["write_args"].([]any)

	var vaultDSN string
	pack, ok, pErr := s.loadSQLPack(ctx, pr)
	if pErr != nil {
		return res, pErr
	}
	if ok {
		if strings.TrimSpace(dsnEnv) != "" && strings.TrimSpace(pack.DSNEnv) != "" && strings.TrimSpace(dsnEnv) != strings.TrimSpace(pack.DSNEnv) {
			return res, contracts.Errorf(contracts.FaultPolicy, "dsn_env trong approval payload không khớp với SQL pack của tenant")
		}
		if len(pack.AllowedTables) > 0 {
			allowedTables = pack.AllowedTables
		}
		if strings.TrimSpace(pack.EncryptedDSN) != "" {
			d, hasVault, derr := decryptSQLPackDSN(pr, pack)
			if hasVault {
				if derr != nil {
					return res, contracts.Errorf(contracts.FaultCode, "không giải mã được kết nối DB Vault khi thực thi lệnh ghi SQL")
				}
				vaultDSN = d
			}
		}
	}

	if err := sqlguard.ValidateApprovedWriteSQL(renderedWrite, allowedTables...); err != nil {
		return res, err
	}
	if vaultDSN != "" && (strings.TrimSpace(dsnEnv) == "" || strings.EqualFold(strings.TrimSpace(connMode), "vault")) {
		res.AuditMeta["connection_mode"] = "vault"
		affected, err := pgstore.ExecApprovedWriteSQLFromDSN(ctx, vaultDSN, renderedWrite, allowedTables, writeArgs...)
		if err != nil {
			return res, err
		}
		res.Output = map[string]any{"status": "executed", "connection_mode": "vault", "rows_affected": affected}
		return res, nil
	}
	if strings.TrimSpace(dsnEnv) == "" {
		res.AuditMeta["connection_mode"] = "dry_run"
		res.Output = map[string]any{"status": "approved_dry_run", "sql": renderedWrite, "args": len(writeArgs)}
		return res, nil
	}
	res.AuditMeta["connection_mode"] = "env"
	affected, err := pgstore.ExecApprovedWriteSQL(ctx, dsnEnv, renderedWrite, allowedTables, writeArgs...)
	if err != nil {
		return res, err
	}
	res.Output = map[string]any{"status": "executed", "connection_mode": "env", "rows_affected": affected}
	return res, nil
}

func extractStringSlice(raw any) []string {
	if ss, ok := raw.([]string); ok {
		return ss
	}
	items, ok := raw.([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(items))
	for _, item := range items {
		if s, ok := item.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func (s *server) syncApprovalWorkflow(w http.ResponseWriter, ctx context.Context, pr contracts.Principal, rec approvals.Record, decision, reason string, execOut any, execErr error) {
	ws, ok := any(s.st).(workflowRunStore)
	if !ok || ws == nil {
		return
	}
	run, found, err := ws.GetWorkflowRunByApproval(ctx, pr.TenantID, rec.ID)
	if err != nil {
		s.log.Warn("không đọc được workflow run gắn approval", "tenant", pr.TenantID, "approval_id", rec.ID, "err", err)
		return
	}
	if !found {
		return
	}
	if decision == "approve" {
		switch {
		case execErr != nil:
			run.Status, run.ErrorText = string(pgstore.WorkflowFailed), execErr.Error()
		case execOut != nil:
			run.Status = string(pgstore.WorkflowCompleted)
		default:
			run.Status = string(pgstore.WorkflowResumed)
		}
	} else {
		run.Status, run.ErrorText = string(pgstore.WorkflowRejected), strings.TrimSpace(reason)
	}
	if err := ws.SaveWorkflowRun(ctx, run); err != nil {
		s.log.Warn("không cập nhật được trạng thái workflow run", "tenant", pr.TenantID, "run_id", run.RunID, "err", err)
		return
	}
	w.Header().Set("X-Workflow-Run-Id", run.RunID)
	w.Header().Set("X-Workflow-Status", run.Status)
	s.recordAudit(ctx, pr.TenantID, run.RunID, "workflow."+run.Status, map[string]any{
		"approval_id": rec.ID,
		"graph_id":    run.GraphID,
		"decided_by":  pr.ID,
	}, time.Now().UTC())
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
