package sheetopshttp

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/core/module"
	"github.com/luannt2002/eais/modules/sheetops/store"
	"github.com/luannt2002/eais/plugins/sheetops"
)

const (
	CapUse                 = "sheetops.use"
	CapManage              = "sheetops.manage"
	maxSheetOpsUploadBytes = 25 << 20
)

type errBody struct {
	Error string `json:"error"`
	Fault string `json:"fault,omitempty"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func readLimitedBytes(r io.Reader, limit int64) ([]byte, error) {
	return io.ReadAll(io.LimitReader(r, limit))
}

type Handler struct {
	deps  module.CoreDeps
	store *store.Store
}

func NewHandler(deps module.CoreDeps) *Handler {
	return &Handler{
		deps:  deps,
		store: store.New(deps.DB),
	}
}

func (h *Handler) hasTenant(pr contracts.Principal) bool {
	if h.deps.HasTenant == nil {
		return true
	}
	return h.deps.HasTenant(pr)
}

func (h *Handler) recordAudit(r *http.Request, pr contracts.Principal, action string, detail map[string]any) {
	if h.deps.RecordAudit != nil {
		h.deps.RecordAudit(r.Context(), pr.TenantID, action, pr.ID, detail, time.Now())
	}
}

func (h *Handler) limit(fn func(http.ResponseWriter, *http.Request, contracts.Principal)) func(http.ResponseWriter, *http.Request, contracts.Principal) {
	if h.deps.LimitPrincipal != nil {
		return h.deps.LimitPrincipal(fn)
	}
	return fn
}

func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	guard := h.deps.RequireCap
	mux.HandleFunc("GET /v1/plugins/sheetops/profiles", guard(CapUse, h.profiles))
	mux.HandleFunc("POST /v1/plugins/sheetops/audit", guard(CapUse, h.limit(h.audit)))
	mux.HandleFunc("POST /v1/plugins/sheetops/solve", guard(CapUse, h.limit(h.solve)))
	mux.HandleFunc("POST /v1/plugins/sheetops/export", guard(CapUse, h.limit(h.export)))
	mux.HandleFunc("POST /v1/plugins/sheetops/parse-lines", guard(CapUse, h.limit(h.parseLines)))
	mux.HandleFunc("POST /v1/plugins/sheetops/patch-xlsx", guard(CapUse, h.limit(h.patchXlsx)))
	mux.HandleFunc("POST /v1/plugins/sheetops/autofix", guard(CapUse, h.limit(h.autoFix)))
	mux.HandleFunc("POST /v1/plugins/sheetops/diff", guard(CapUse, h.limit(h.diff)))
	mux.HandleFunc("POST /v1/plugins/sheetops/merge", guard(CapUse, h.limit(h.merge)))
	mux.HandleFunc("POST /v1/plugins/sheetops/aggregate", guard(CapUse, h.limit(h.aggregate)))
	mux.HandleFunc("POST /v1/plugins/sheetops/compare-scenarios", guard(CapUse, h.limit(h.compareScenarios)))
	mux.HandleFunc("GET /v1/plugins/sheetops/templates/{name}/placeholders", guard(CapUse, h.templatePlaceholders))
	mux.HandleFunc("POST /v1/plugins/sheetops/route", guard(CapUse, h.routeIntent))
	mux.HandleFunc("POST /v1/plugins/sheetops/detect-handler", guard(CapUse, h.detectHandler))
	mux.HandleFunc("POST /v1/plugins/sheetops/assist", guard(CapUse, h.limit(h.assist)))
	mux.HandleFunc("GET /v1/plugins/sheetops/assets/{kind}/{name}", guard(CapUse, h.assetGet))
	mux.HandleFunc("PUT /v1/plugins/sheetops/assets/{kind}/{name}", guard(CapManage, h.assetUpsert))
	mux.HandleFunc("DELETE /v1/plugins/sheetops/assets/{kind}/{name}", guard(CapManage, h.assetDelete))
	mux.HandleFunc("GET /v1/plugins/sheetops/runs", guard(CapUse, h.runsList))
	mux.HandleFunc("POST /v1/plugins/sheetops/runs", guard(CapUse, h.runRecord))
	mux.HandleFunc("GET /v1/plugins/sheetops/scenarios", guard(CapUse, h.scenariosList))
	mux.HandleFunc("PUT /v1/plugins/sheetops/scenarios/{id}", guard(CapUse, h.scenarioUpsert))
	mux.HandleFunc("DELETE /v1/plugins/sheetops/scenarios/{id}", guard(CapUse, h.scenarioDelete))
}

func (h *Handler) profiles(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if !h.hasTenant(pr) {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	rules, templates, ruleLabels, assetsFromDB := h.listAssets(r.Context(), pr.TenantID)
	cfg, cfgFromDB := h.loadConfig(r.Context(), pr.TenantID)
	fromDB := assetsFromDB || cfgFromDB
	source := "none"
	if fromDB {
		source = "postgres"
	} else if strings.TrimSpace(h.deps.TenantsDir) != "" {
		source = "filesystem"
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"tenant_id":      pr.TenantID,
		"configured":     fromDB || strings.TrimSpace(h.deps.TenantsDir) != "",
		"source":         source,
		"rule_profiles":  rules,
		"rule_labels":    ruleLabels,
		"docx_templates": templates,
		"workbooks":      h.listWorkbooks(r.Context(), pr.TenantID),
		"config":         cfg,
	})
}

func (h *Handler) audit(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if !h.hasTenant(pr) {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxSheetOpsUploadBytes)
	if err := r.ParseMultipartForm(maxSheetOpsUploadBytes); err != nil {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "không đọc được multipart upload Excel", Fault: contracts.FaultInput})
		return
	}
	primaryBytes, err := h.readWorkbookFromRequest(r, pr.TenantID, "file", "sheet_url", "asset_name")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errBody{Error: err.Error(), Fault: contracts.FaultInput})
		return
	}
	secondaryBytes, _ := h.readWorkbookFromRequest(r, pr.TenantID, "secondary_file", "secondary_sheet_url", "")

	var rules sheetops.AuditRuleSet
	var matchedRuleName string
	if rawRules := strings.TrimSpace(r.FormValue("rules_json")); rawRules != "" {
		if jerr := json.Unmarshal([]byte(rawRules), &rules); jerr != nil {
			writeJSON(w, http.StatusBadRequest, errBody{Error: "rules_json không hợp lệ", Fault: contracts.FaultInput})
			return
		}
	} else if profile := strings.TrimSpace(r.FormValue("rule_profile")); profile != "" {
		loaded, lerr := h.loadRule(r.Context(), pr.TenantID, profile)
		if lerr != nil {
			status := http.StatusBadRequest
			if !h.store.Ready() && strings.TrimSpace(h.deps.TenantsDir) == "" {
				status = http.StatusServiceUnavailable
			}
			writeJSON(w, status, errBody{Error: lerr.Error(), Fault: contracts.FaultInput})
			return
		}
		rules = loaded
		matchedRuleName = profile
	} else {
		allRules := h.loadAllRules(r.Context(), pr.TenantID)
		if name, matched, okMatch := sheetops.SelectBestRuleProfile(primaryBytes, allRules); okMatch {
			rules = matched
			matchedRuleName = name
		}
	}
	if sf := strings.TrimSpace(r.FormValue("sheet_filter")); sf != "" {
		rules.SheetFilter = sf
	} else if strings.TrimSpace(rules.SheetFilter) == "" {
		if tcfg, _ := h.loadConfig(r.Context(), pr.TenantID); strings.TrimSpace(tcfg.DefaultSheetFilter) != "" {
			rules.SheetFilter = strings.TrimSpace(tcfg.DefaultSheetFilter)
		}
	}

	rep, err := sheetops.AuditWorkbook(primaryBytes, secondaryBytes, rules)
	if err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, errBody{Error: err.Error(), Fault: contracts.FaultInput})
		return
	}
	if hygiene := sheetops.ScanWorkbookHygiene(primaryBytes); len(hygiene) > 0 {
		rep.Findings = append(rep.Findings, hygiene...)
		rep.WarningCount += len(hygiene)
		rep.SummaryText = sheetops.FormatAuditSummary(rep)
	}
	rep.MatchedRule = matchedRuleName
	rep.MatchedRuleLabel = strings.TrimSpace(rules.Label)
	h.recordAudit(r, pr, "sheetops.audit", map[string]any{
		"ok": rep.OK, "error_count": rep.ErrorCount, "warning_count": rep.WarningCount, "file_sha256": rep.FileSHA256,
	})
	writeJSON(w, http.StatusOK, rep)
}

type solveHTTPRequest struct {
	Mode           string                      `json:"mode"`
	Allocation     *sheetops.AllocationRequest `json:"allocation,omitempty"`
	Balance        *sheetops.BalanceRequest    `json:"balance,omitempty"`
	SubmitApproval bool                        `json:"submit_approval,omitempty"`
	ApprovalTitle  string                      `json:"approval_title,omitempty"`
}

func (h *Handler) solve(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if !h.hasTenant(pr) {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	var body solveHTTPRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "JSON tham số tính toán không hợp lệ", Fault: contracts.FaultInput})
		return
	}
	var result any
	var err error
	mode := strings.ToLower(strings.TrimSpace(body.Mode))
	switch mode {
	case "reverse_allocation":
		if body.Allocation == nil {
			writeJSON(w, http.StatusBadRequest, errBody{Error: "thiếu đối tượng allocation", Fault: contracts.FaultInput})
			return
		}
		result, err = sheetops.SolveReverseAllocation(*body.Allocation)
	case "locked_balance":
		if body.Balance == nil {
			writeJSON(w, http.StatusBadRequest, errBody{Error: "thiếu đối tượng balance", Fault: contracts.FaultInput})
			return
		}
		result, err = sheetops.SolveLockedBalance(*body.Balance)
	default:
		writeJSON(w, http.StatusBadRequest, errBody{Error: "mode phải là reverse_allocation hoặc locked_balance", Fault: contracts.FaultInput})
		return
	}
	if err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, errBody{Error: err.Error(), Fault: contracts.FaultInput})
		return
	}

	var approvalID string
	if body.SubmitApproval && h.deps.SubmitApproval != nil {
		title := strings.TrimSpace(body.ApprovalTitle)
		if title == "" {
			title = "SheetOps " + mode
		}
		id, aerr := h.deps.SubmitApproval(r.Context(), pr.TenantID, pr.ID, "sheetops."+mode, title, map[string]any{"mode": mode, "result": result})
		if aerr != nil {
			writeJSON(w, http.StatusUnprocessableEntity, errBody{Error: aerr.Error(), Fault: contracts.FaultInput})
			return
		}
		approvalID = id
	}
	h.recordAudit(r, pr, "sheetops.solve", map[string]any{"mode": mode, "approval_id": approvalID})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "mode": mode, "result": result, "approval_id": approvalID})
}

func (h *Handler) export(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if !h.hasTenant(pr) {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	var body sheetops.ExportRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<20)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "JSON xuất hồ sơ không hợp lệ", Fault: contracts.FaultInput})
		return
	}
	var xlsxTplBytes, tplBytes []byte
	if name := strings.TrimSpace(body.XlsxTemplate); name != "" {
		raw, err := h.loadTemplate(r.Context(), pr.TenantID, name)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, errBody{Error: err.Error(), Fault: contracts.FaultInput})
			return
		}
		xlsxTplBytes = raw
	}
	if name := strings.TrimSpace(body.DocxTemplate); name != "" {
		raw, err := h.loadTemplate(r.Context(), pr.TenantID, name)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, errBody{Error: err.Error(), Fault: contracts.FaultInput})
			return
		}
		tplBytes = raw
	}
	if body.Placeholders == nil {
		body.Placeholders = make(map[string]string)
	}
	if strings.TrimSpace(body.Placeholders["doc_code"]) == "" {
		cfg, _ := h.loadConfig(r.Context(), pr.TenantID)
		if code := strings.TrimSpace(cfg.TemplateDocCodes[strings.TrimSpace(body.DocxTemplate)]); code != "" {
			body.Placeholders["doc_code"] = code
		} else {
			body.Placeholders["doc_code"] = "..../...."
		}
	}
	if masterVars := h.loadMasterVars(r.Context(), pr.TenantID); len(masterVars) > 0 {
		merged := make(map[string]string, len(masterVars)+len(body.Placeholders))
		for k, v := range masterVars {
			merged[k] = v
		}
		for k, v := range body.Placeholders {
			merged[k] = v
		}
		body.Placeholders = merged
	}
	zipBytes, err := sheetops.BuildExportBundleWithTemplates(r.Context(), body, xlsxTplBytes, tplBytes)
	if err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, errBody{Error: err.Error(), Fault: contracts.FaultCode})
		return
	}
	h.recordAudit(r, pr, "sheetops.export", map[string]any{"title": body.Title, "bundle_size": len(zipBytes)})
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="sheetops_bundle.zip"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(zipBytes)
}
