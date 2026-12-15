package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/execution/commands/catalog"
	"github.com/luannt2002/eais/execution/sqlguard"
	"github.com/luannt2002/eais/execution/workflow"
	"github.com/luannt2002/eais/observability/traces"
	"github.com/luannt2002/eais/platform/safenet"
)

type toolExecuteBody struct {
	Arguments        string `json:"arguments"`
	DryRun           bool   `json:"dry_run"`
	RequiresApproval bool   `json:"requires_approval"`
	Summary          string `json:"summary"`
}

func (s *server) toolBindingExecute(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if _, ok := s.appFor(pr); !ok || !s.fullAccess(pr) {
		writeJSON(w, http.StatusForbidden, errBody{Error: "cần quyền quản trị toàn phạm vi để thực thi công cụ", Fault: contracts.FaultPolicy})
		return
	}
	st, ok := any(s.st).(toolCatalogStore)
	if !ok {
		writeJSON(w, http.StatusNotImplemented, errBody{Error: "kho lưu trữ chưa hỗ trợ Tool Catalog", Fault: contracts.FaultCode})
		return
	}
	toolName := strings.TrimSpace(r.PathValue("tool_name"))
	var body toolExecuteBody
	if r.Body != nil {
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 128<<10)).Decode(&body); err != nil && !errors.Is(err, io.EOF) {
			writeJSON(w, http.StatusBadRequest, errBody{Error: "JSON thực thi công cụ không hợp lệ", Fault: contracts.FaultInput})
			return
		}
	}
	bindings, err := st.ListTenantToolBindings(r.Context(), pr.TenantID)
	if err != nil {
		fault, msg := traces.SanitizeError(err)
		writeJSON(w, contracts.HTTPStatus(err), errBody{Error: msg, Fault: publicFault(fault)})
		return
	}
	var bound catalog.Binding
	foundBind := false
	for _, b := range bindings {
		if b.ToolName == toolName {
			bound = b
			foundBind = true
			break
		}
	}
	if !foundBind {
		writeJSON(w, http.StatusNotFound, errBody{Error: "tenant chưa gắn công cụ này", Fault: contracts.FaultData})
		return
	}
	if !bound.Enabled {
		writeJSON(w, http.StatusForbidden, errBody{Error: "công cụ đang bị tạm tắt", Fault: contracts.FaultPolicy})
		return
	}
	tpl, foundTpl, err := st.GetToolTemplate(r.Context(), bound.TemplateName)
	if err != nil || !foundTpl {
		writeJSON(w, http.StatusNotFound, errBody{Error: "không tìm thấy template gốc của công cụ", Fault: contracts.FaultData})
		return
	}
	merged := catalog.MergeConfig(tpl.Config, bound.OverrideConfig)
	targetURL := extractConnectorURL(merged)
	if targetURL != "" {
		if _, uErr := safenet.ValidatePublicURL(targetURL, false); uErr != nil {
			writeJSON(w, http.StatusUnprocessableEntity, errBody{Error: "bị chặn SSRF: " + uErr.Error(), Fault: contracts.FaultPolicy})
			return
		}
	}
	needsApproval := body.RequiresApproval || boolFlag(tpl.Config["requires_approval"]) || boolFlag(bound.OverrideConfig["requires_approval"])
	if needsApproval {
		if s.approvals == nil {
			writeJSON(w, http.StatusNotImplemented, errBody{Error: "hàng đợi phê duyệt 4 mắt chưa bật", Fault: contracts.FaultCode})
			return
		}
		summary := strings.TrimSpace(body.Summary)
		if summary == "" {
			summary = fmt.Sprintf("Thực thi công cụ %s (%s)", toolName, tpl.Kind)
		}
		rec, appErr := s.approvals.Submit(r.Context(), pr.TenantID, pr.ID, "tool.execute:"+toolName, summary, map[string]any{
			"tool_name": toolName,
			"template":  tpl.Name,
			"arguments": body.Arguments,
		})
		if appErr != nil {
			fault, msg := traces.SanitizeError(appErr)
			writeJSON(w, contracts.HTTPStatus(appErr), errBody{Error: msg, Fault: publicFault(fault)})
			return
		}
		s.recordAudit(r.Context(), pr.TenantID, "tool-apr-"+rec.ID, "tool.execute_pending_approval", map[string]any{
			"principal":   pr.ID,
			"tool_name":   toolName,
			"approval_id": rec.ID,
		}, time.Now().UTC())
		writeJSON(w, http.StatusAccepted, map[string]any{
			"status":      "PENDING_APPROVAL",
			"approval_id": rec.ID,
			"tool_name":   toolName,
			"summary":     summary,
		})
		return
	}

	argsRaw := strings.TrimSpace(body.Arguments)
	if argsRaw == "" {
		argsRaw = "{}"
	}
	dispatcher := workflow.NewParallelToolDispatcher(1)
	dispatcher.Register(toolName, workflow.RegisteredTool{
		Handler: func(hctx context.Context, args map[string]any) (any, error) {
			if body.DryRun || targetURL == "" {
				return map[string]any{
					"executed":     true,
					"dry_run":      body.DryRun,
					"tool_name":    toolName,
					"kind":         tpl.Kind,
					"resolved_url": targetURL,
					"args":         args,
				}, nil
			}
			if _, err := safenet.ValidatePublicURL(targetURL, false); err != nil {
				return nil, fmt.Errorf("SSRF firewall chặn kết nối tới %s: %w", targetURL, err)
			}
			payload, err := json.Marshal(args)
			if err != nil {
				return nil, err
			}
			httpReq, err := http.NewRequestWithContext(hctx, http.MethodPost, targetURL, bytes.NewReader(payload))
			if err != nil {
				return nil, err
			}
			httpReq.Header.Set("Content-Type", "application/json")
			client := safenet.NewClient(safenet.Options{Timeout: 15 * time.Second})
			httpResp, err := client.Do(httpReq)
			if err != nil {
				return nil, err
			}
			defer httpResp.Body.Close()
			respBytes, _ := io.ReadAll(io.LimitReader(httpResp.Body, 64<<10))
			return map[string]any{
				"executed":      true,
				"dry_run":       false,
				"tool_name":     toolName,
				"kind":          tpl.Kind,
				"resolved_url":  targetURL,
				"status_code":   httpResp.StatusCode,
				"response_body": string(respBytes),
			}, nil
		},
	})
	res := dispatcher.Dispatch(r.Context(), []workflow.ToolCallRequest{
		{CallID: "exec-" + toolName, ToolName: toolName, Arguments: argsRaw},
	}, 0)
	if len(res) == 0 || res[0].Err != nil {
		errText := "lỗi thực thi workflow công cụ"
		feedback := ""
		fault := contracts.FaultInput
		if len(res) > 0 {
			feedback = res[0].CorrectionFeedback
			if res[0].Err != nil {
				errText = res[0].Err.Error()
				if strings.Contains(errText, "safenet:") {
					errText = "bị chặn bởi chính sách SSRF"
					fault = contracts.FaultPolicy
				}
			}
		}
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
			"error":               errText,
			"fault":               fault,
			"correction_feedback": feedback,
		})
		return
	}
	s.recordAudit(r.Context(), pr.TenantID, "tool-exec-"+toolName, "tool.execute", map[string]any{
		"principal": pr.ID,
		"tool_name": toolName,
		"dry_run":   body.DryRun,
	}, time.Now().UTC())
	writeJSON(w, http.StatusOK, map[string]any{
		"status": "EXECUTED",
		"result": res[0].Output,
	})
}

type sqlValidateBody struct {
	SQL string `json:"sql"`
}

func (s *server) toolSQLValidate(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if _, ok := s.appFor(pr); !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	var body sqlValidateBody
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "JSON kiểm tra SQL không hợp lệ", Fault: contracts.FaultInput})
		return
	}
	prep, err := sqlguard.Prepare(body.SQL, sqlguard.Options{})
	if err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
			"ok":    false,
			"error": err.Error(),
			"fault": contracts.FaultPolicy,
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":           true,
		"prepared_sql": sqlguard.WrapReadOnlyLimit(prep.SQL, sqlguard.DefaultLimit, sqlguard.MaxLimit),
		"tables":       prep.Tables,
		"has_star":     prep.HasStar,
	})
}

func boolFlag(v any) bool {
	b, ok := v.(bool)
	return ok && b
}
