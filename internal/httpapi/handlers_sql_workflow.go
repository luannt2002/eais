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
	"github.com/luannt2002/eais/platform/pgstore"
)

func (s *server) toolSQLPlan(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	app, ok := s.appFor(pr)
	if !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	if !requireDelegatedScope(w, pr, "sql.read", "metrics.read") {
		return
	}
	var body sqlPlanHTTPRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 128<<10)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "JSON lập kế hoạch SQL không hợp lệ", Fault: contracts.FaultInput})
		return
	}
	if app.Model == nil {
		writeJSON(w, http.StatusServiceUnavailable, errBody{Error: "chưa cấu hình model LLM (EAIS_ANSWER_*) để lập kế hoạch SQL", Fault: contracts.FaultCode})
		return
	}
	scope := nl2sql.ScopeKey(string(pr.TenantID), string(pr.WorkspaceID))
	var slotSpecs []nl2sql.SlotSpec
	var entityLookups []nl2sql.EntityLookupSpec
	var sensitiveCols []string
	var rowScopeFilters map[string]string
	var vaultDSN string
	pack, hasPack, pErr := s.loadSQLPack(r.Context(), pr)
	if pErr != nil {
		s.writeSQLStoreError(w, pErr)
		return
	}
	if hasPack {
		isAdmin := pr.HasRole("admin") || pr.HasRole("platform_super_admin")
		if len(body.AllowedTables) == 0 || !isAdmin {
			body.AllowedTables = pack.AllowedTables
		}
		if len(body.Schema.Tables) == 0 || !isAdmin {
			body.Schema = pack.SchemaSnapshot()
		}
		if len(body.RequiredSlots) == 0 {
			body.RequiredSlots = pack.RequiredSlots
		}
		if body.Breakdown == nil {
			body.Breakdown = pack.Breakdown
		}
		if strings.TrimSpace(body.DSNEnv) == "" || !isAdmin {
			body.DSNEnv = pack.DSNEnv
			if d, hasVault, derr := decryptSQLPackDSN(pr, pack); derr == nil && hasVault {
				vaultDSN = d
			}
		}
		slotSpecs = pack.SlotSpecs
		entityLookups = pack.EntityLookups
		sensitiveCols = pack.SensitiveColumns
		rowScopeFilters = nl2sql.ExtractRowScopeFilters(pack.RowScopeRules, pr.Attributes)
	}
	dryRun := true
	if body.DryRun != nil {
		dryRun = *body.DryRun
	}
	snap := body.Schema
	var runner sqlguard.ReadOnlyRunner
	if vaultDSN != "" && (!dryRun || len(body.Schema.Tables) == 0) {
		liveSnap, err := pgstore.IntrospectSchemaFromDSN(r.Context(), vaultDSN, body.AllowedTables)
		if err != nil {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"ok": false, "error": err.Error(), "fault": contracts.FaultPolicy})
			return
		}
		snap = nl2sql.MergeSchemaSemantic(liveSnap, body.Schema)
		runner = pgstore.ReadOnlySQLRunner{DirectDSN: vaultDSN}
	} else if dsnEnv := strings.TrimSpace(body.DSNEnv); dsnEnv != "" && (!dryRun || len(body.Schema.Tables) == 0) {
		liveSnap, err := pgstore.IntrospectSchemaFromEnv(r.Context(), dsnEnv, body.AllowedTables)
		if err != nil {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"ok": false, "error": err.Error(), "fault": contracts.FaultPolicy})
			return
		}
		snap = nl2sql.MergeSchemaSemantic(liveSnap, body.Schema)
		runner = pgstore.ReadOnlySQLRunner{DSNEnv: dsnEnv}
	}
	sid := strings.TrimSpace(body.SessionID)
	var prevState nl2sql.SQLSessionState
	hasPrevHistory := false
	if sid != "" {
		prev, ok, sErr := s.loadSQLSession(r.Context(), pr, sid)
		if sErr != nil {
			s.writeSQLStoreError(w, sErr)
			return
		}
		if ok {
			prevState = prev
			hasPrevHistory = len(prev.History) > 0
		}
	}
	cacheable := !hasPrevHistory && len(rowScopeFilters) == 0 && !body.RequireConfirmation && dryRun && s.sqlPlanCache != nil && len(body.Filters) == 0 && strings.TrimSpace(body.EntityID) == "" && strings.TrimSpace(body.EntityQuery) == ""
	if cacheable {
		if cached, ok := s.sqlPlanCache.Get(scope, body.Question, time.Now()); ok {
			cached.SessionID = sid
			if sid != "" {
				_ = s.saveSQLSession(r.Context(), pr, nl2sql.NextSessionState(prevState, scope, sid, body.Question, nl2sql.SQLWorkflowRequest{Breakdown: body.Breakdown}, cached, time.Now()))
			}
			s.recordAudit(r.Context(), pr.TenantID, "sql.plan.cached", pr.ID, map[string]any{"scope": scope, "tables": cached.Tables}, time.Now())
			writeJSON(w, http.StatusOK, map[string]any{"ok": true, "plan": cached, "cached": true})
			return
		}
	}
	wfReq := nl2sql.SQLWorkflowRequest{
		SessionID:           sid,
		Question:            body.Question,
		AllowedTables:       body.AllowedTables,
		RequiredSlots:       body.RequiredSlots,
		SlotSpecs:           slotSpecs,
		EntityQuery:         body.EntityQuery,
		EntityID:            body.EntityID,
		EntityLookup:        body.EntityLookup,
		EntityLookups:       entityLookups,
		TimeText:            body.TimeText,
		Filters:             body.Filters,
		RowScopeFilters:     rowScopeFilters,
		SensitiveColumns:    sensitiveCols,
		Breakdown:           body.Breakdown,
		RequireConfirmation: body.RequireConfirmation,
		Confirm:             body.Confirm,
		MaxLimit:            body.MaxLimit,
		DryRun:              dryRun,
	}
	if hasPrevHistory || prevState.SessionID != "" {
		nl2sql.ApplySessionToRequest(prevState, &wfReq)
	}
	usageCtx, usageAcc := runtime.WithUsage(r.Context())
	now := time.Now()
	plan, err := nl2sql.PlanSQLWorkflow(usageCtx, wfReq, snap, modelSQLGenerator{gw: app.Model}, runner, now)
	if err != nil {
		s.recordAudit(r.Context(), pr.TenantID, "sql.plan.blocked", pr.ID, map[string]any{
			"scope": scope,
			"error": err.Error(),
		}, now)
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"ok": false, "error": err.Error(), "fault": contracts.FaultPolicy})
		return
	}
	usageRec := usageAcc.Record("", "")
	if plan.Diagnostic != nil {
		if tpls, tErr := s.listSQLTemplates(r.Context(), pr); tErr == nil {
			if tpl, matched := nl2sql.MatchTemplateForQuestion(tpls, body.Question); matched {
				plan.Diagnostic.MatchedTemplateID = tpl.ID
			}
		}
		enrichSQLDiagnostic(plan.Diagnostic, usageRec.Tokens, s.sqlPricing)
	}
	if sid != "" {
		_ = s.saveSQLSession(r.Context(), pr, nl2sql.NextSessionState(prevState, scope, sid, body.Question, wfReq, plan, now))
	}
	if cacheable {
		s.sqlPlanCache.Set(scope, body.Question, plan, now)
	}
	s.recordAudit(r.Context(), pr.TenantID, "sql.plan", pr.ID, map[string]any{
		"scope":      scope,
		"session_id": sid,
		"status":     plan.Status,
		"tables":     plan.Tables,
		"dry_run":    plan.DryRun,
		"tokens":     usageRec.Tokens.InputTokens + usageRec.Tokens.OutputTokens,
	}, time.Now())
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "plan": plan, "usage": usageRec.Tokens})
}

func (s *server) toolSQLTemplatesList(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if _, ok := s.appFor(pr); !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	items, err := s.listSQLTemplates(r.Context(), pr)
	if err != nil {
		s.writeSQLStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *server) toolSQLTemplatesSave(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if _, ok := s.appFor(pr); !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	var tpl nl2sql.SQLReportTemplate
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&tpl); err != nil {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "JSON template SQL không hợp lệ", Fault: contracts.FaultInput})
		return
	}
	scope := nl2sql.ScopeKey(string(pr.TenantID), string(pr.WorkspaceID))
	if err := s.saveSQLTemplate(r.Context(), pr, tpl); err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, errBody{Error: err.Error(), Fault: contracts.FaultInput})
		return
	}
	s.recordAudit(r.Context(), pr.TenantID, "sql.template.save", pr.ID, map[string]any{"scope": scope, "template_id": tpl.ID}, time.Now())
	writeJSON(w, http.StatusCreated, map[string]any{"ok": true, "template": tpl})
}

func (s *server) toolSQLTemplatesRun(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if _, ok := s.appFor(pr); !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	if !requireDelegatedScope(w, pr, "sql.read", "metrics.read") {
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	tpl, ok, err := s.getSQLTemplate(r.Context(), pr, id)
	if err != nil {
		s.writeSQLStoreError(w, err)
		return
	}
	if !ok {
		writeJSON(w, http.StatusNotFound, errBody{Error: "không tìm thấy template SQL", Fault: contracts.FaultInput})
		return
	}
	var body sqlTemplateRunBody
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<10)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "JSON tham số chạy template không hợp lệ", Fault: contracts.FaultInput})
		return
	}
	sqlStr, logicStr, err := nl2sql.RenderTemplateSQL(tpl, body.Params, time.Now())
	if err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"ok": false, "error": err.Error(), "fault": contracts.FaultPolicy})
		return
	}
	dryRun := true
	if body.DryRun != nil {
		dryRun = *body.DryRun
	}
	var cols []string
	var rows []map[string]any
	if !dryRun && strings.TrimSpace(body.DSNEnv) != "" {
		runner := pgstore.ReadOnlySQLRunner{DSNEnv: strings.TrimSpace(body.DSNEnv)}
		cols, rows, err = runner.QueryReadOnly(r.Context(), sqlStr)
		if err != nil {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"ok": false, "error": err.Error(), "fault": contracts.FaultPolicy})
			return
		}
		var extraSens []string
		pack, hasPack, pErr := s.loadSQLPack(r.Context(), pr)
		if pErr != nil {
			s.writeSQLStoreError(w, pErr)
			return
		}
		if hasPack {
			extraSens = pack.SensitiveColumns
		}
		for i, row := range rows {
			rows[i] = sqlguard.StripSensitiveRowWithExtra(row, extraSens)
		}
	} else {
		dryRun = true
	}
	s.recordAudit(r.Context(), pr.TenantID, "sql.template.run", pr.ID, map[string]any{"template_id": id, "dry_run": dryRun, "row_count": len(rows)}, time.Now())
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":          true,
		"template_id": id,
		"human_logic": logicStr,
		"sql":         sqlStr,
		"dry_run":     dryRun,
		"columns":     cols,
		"rows":        rows,
		"row_count":   len(rows),
	})
}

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
		}
		rowScope = nl2sql.ExtractRowScopeFilters(pack.RowScopeRules, pr.Attributes)
	}
	var runner sqlguard.ReadOnlyRunner
	if dsn := strings.TrimSpace(body.DSNEnv); dsn != "" {
		runner = pgstore.ReadOnlySQLRunner{DSNEnv: dsn}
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
			"rendered_write": preview.RenderedWrite,
			"write_args":     preview.WriteArgs,
			"allowed_tables": body.Template.AllowedTables,
			"before_rows":    preview.BeforeRows,
			"dsn_env":        strings.TrimSpace(body.DSNEnv),
		})
		if err != nil {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"ok": false, "error": err.Error(), "fault": contracts.FaultInput})
			return
		}
		approvalID = rec.ID
	}
	s.recordAudit(r.Context(), pr.TenantID, "sql.write.preview", pr.ID, map[string]any{"template_id": body.Template.ID, "approval_id": approvalID}, time.Now())
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "preview": preview, "approval_id": approvalID})
}
