package httpapi

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/execution/nl2sql"
	"github.com/luannt2002/eais/internal/runtime"
	"github.com/luannt2002/eais/pkg/sqlguard"
)

type sqlWritePreviewBody struct {
	WritePolicy string                     `json:"write_policy"`
	Template    sqlguard.WriteTemplateSpec `json:"template"`
	Params      map[string]string          `json:"params"`
	DSNEnv      string                     `json:"dsn_env,omitempty"`
	Submit      bool                       `json:"submit,omitempty"`
}

func (s *server) toolSQLWritePreview(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if _, ok := s.appFor(pr); !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	if !requireDelegatedScope(w, pr, "sql.write", "sql.update") {
		return
	}
	var body sqlWritePreviewBody
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "JSON xem trước lệnh ghi SQL không hợp lệ", Fault: contracts.FaultInput})
		return
	}
	var extraSens []string
	var rowScope map[string]string
	var vaultDSN string
	pack, hasPack, pErr := s.loadSQLPack(r.Context(), pr)
	if pErr != nil {
		s.writeSQLStoreError(w, pErr)
		return
	}
	if hasPack {
		extraSens = pack.SensitiveColumns
		if strings.TrimSpace(body.WritePolicy) == "" {
			body.WritePolicy = string(pack.WritePolicy)
		}
		if strings.TrimSpace(body.DSNEnv) == "" {
			body.DSNEnv = pack.DSNEnv
			if d, hasVault, derr := decryptSQLPackDSN(pr, pack); hasVault {
				if derr != nil {
					writeJSON(w, http.StatusServiceUnavailable, errBody{Error: "không giải mã được kết nối DB Vault", Fault: contracts.FaultCode})
					return
				}
				vaultDSN = d
			}
		}
		rowScope = nl2sql.ExtractRowScopeFilters(pack.RowScopeRules, pr.Attributes)
	}
	var runner sqlguard.ReadOnlyRunner
	connMode := "dry_run"
	if vaultDSN != "" {
		runner = runtime.NewReadOnlySQLRunnerFromDSN(vaultDSN)
		connMode = "vault"
	} else if dsn := strings.TrimSpace(body.DSNEnv); dsn != "" {
		runner = runtime.NewReadOnlySQLRunnerFromEnv(dsn)
		connMode = "env"
	}
	preview, err := sqlguard.BuildScopedWritePreview(r.Context(), sqlguard.WritePolicy(body.WritePolicy), body.Template, body.Params, rowScope, runner, extraSens...)
	if err != nil {
		s.recordAudit(r.Context(), pr.TenantID, "sql.write.blocked", pr.ID, map[string]any{"reason": err.Error()}, time.Now())
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"ok": false, "error": err.Error(), "fault": contracts.FaultPolicy})
		return
	}
	var approvalID string
	if body.Submit && s.approvals != nil {
		rec, err := s.approvals.Submit(r.Context(), pr.TenantID, pr.ID, preview.ApprovalAction, body.Template.Name, map[string]any{
			"rendered_write":  preview.RenderedWrite,
			"write_args":      preview.WriteArgs,
			"allowed_tables":  body.Template.AllowedTables,
			"before_rows":     preview.BeforeRows,
			"dsn_env":         strings.TrimSpace(body.DSNEnv),
			"connection_mode": connMode,
		})
		if err != nil {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"ok": false, "error": err.Error(), "fault": contracts.FaultInput})
			return
		}
		approvalID = rec.ID
	}
	s.recordAudit(r.Context(), pr.TenantID, "sql.write.preview", pr.ID, map[string]any{
		"template_id":     body.Template.ID,
		"approval_id":     approvalID,
		"connection_mode": connMode,
	}, time.Now())
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "preview": preview, "approval_id": approvalID})
}
