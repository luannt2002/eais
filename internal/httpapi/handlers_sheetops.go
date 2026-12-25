package httpapi

import (
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/plugins/sheetops"
)

const maxSheetOpsUploadBytes = 25 << 20

func (s *server) sheetOpsProfiles(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if _, ok := s.appFor(pr); !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	rules, templates, ruleLabels, assetsFromDB := s.listSheetOpsAssets(r.Context(), pr.TenantID)
	cfg, cfgFromDB := s.loadSheetOpsConfig(r.Context(), pr.TenantID)
	fromDB := assetsFromDB || cfgFromDB
	source := "none"
	if fromDB {
		source = "postgres"
	} else if strings.TrimSpace(s.tenantsDir) != "" {
		source = "filesystem"
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"tenant_id":      pr.TenantID,
		"configured":     fromDB || strings.TrimSpace(s.tenantsDir) != "",
		"source":         source,
		"rule_profiles":  rules,
		"rule_labels":    ruleLabels,
		"docx_templates": templates,
		"workbooks":      s.listSheetOpsWorkbooks(r.Context(), pr.TenantID),
		"config":         cfg,
	})
}

func (s *server) sheetOpsAudit(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if _, ok := s.appFor(pr); !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxSheetOpsUploadBytes)
	if err := r.ParseMultipartForm(maxSheetOpsUploadBytes); err != nil {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "không đọc được multipart upload Excel", Fault: contracts.FaultInput})
		return
	}
	primaryBytes, err := s.readWorkbookFromRequest(r, pr.TenantID, "file", "sheet_url", "asset_name")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errBody{Error: err.Error(), Fault: contracts.FaultInput})
		return
	}

	secondaryBytes, _ := s.readWorkbookFromRequest(r, pr.TenantID, "secondary_file", "secondary_sheet_url", "")

	var rules sheetops.AuditRuleSet
	var matchedRuleName string
	if rawRules := strings.TrimSpace(r.FormValue("rules_json")); rawRules != "" {
		if jerr := json.Unmarshal([]byte(rawRules), &rules); jerr != nil {
			writeJSON(w, http.StatusBadRequest, errBody{Error: "rules_json không hợp lệ", Fault: contracts.FaultInput})
			return
		}
	} else if profile := strings.TrimSpace(r.FormValue("rule_profile")); profile != "" {
		loaded, lerr := s.loadSheetOpsRule(r.Context(), pr.TenantID, profile)
		if lerr != nil {
			status := http.StatusBadRequest
			if _, okDB := s.sheetOpsStore(); !okDB && strings.TrimSpace(s.tenantsDir) == "" {
				status = http.StatusServiceUnavailable
			}
			writeJSON(w, status, errBody{Error: lerr.Error(), Fault: contracts.FaultInput})
			return
		}
		rules = loaded
		matchedRuleName = profile
	} else {
		allRules := s.loadAllSheetOpsRules(r.Context(), pr.TenantID)
		if name, matched, okMatch := sheetops.SelectBestRuleProfile(primaryBytes, allRules); okMatch {
			rules = matched
			matchedRuleName = name
		}
	}
	if sf := strings.TrimSpace(r.FormValue("sheet_filter")); sf != "" {
		rules.SheetFilter = sf
	} else if strings.TrimSpace(rules.SheetFilter) == "" {
		if tcfg, _ := s.loadSheetOpsConfig(r.Context(), pr.TenantID); strings.TrimSpace(tcfg.DefaultSheetFilter) != "" {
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
	s.recordAudit(r.Context(), pr.TenantID, "sheetops.audit", pr.ID, map[string]any{
		"ok":            rep.OK,
		"error_count":   rep.ErrorCount,
		"warning_count": rep.WarningCount,
		"file_sha256":   rep.FileSHA256,
	}, time.Now())
	writeJSON(w, http.StatusOK, rep)
}

type sheetOpsSolveHTTPRequest struct {
	Mode           string                      `json:"mode"`
	Allocation     *sheetops.AllocationRequest `json:"allocation,omitempty"`
	Balance        *sheetops.BalanceRequest    `json:"balance,omitempty"`
	SubmitApproval bool                        `json:"submit_approval,omitempty"`
	ApprovalTitle  string                      `json:"approval_title,omitempty"`
}

func (s *server) sheetOpsSolve(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if _, ok := s.appFor(pr); !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	var body sheetOpsSolveHTTPRequest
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
	if body.SubmitApproval && s.approvals != nil {
		title := strings.TrimSpace(body.ApprovalTitle)
		if title == "" {
			title = "SheetOps " + mode
		}
		rec, aerr := s.approvals.Submit(r.Context(), pr.TenantID, pr.ID, "sheetops."+mode, title, map[string]any{
			"mode":   mode,
			"result": result,
		})
		if aerr != nil {
			writeJSON(w, http.StatusUnprocessableEntity, errBody{Error: aerr.Error(), Fault: contracts.FaultInput})
			return
		}
		approvalID = rec.ID
	}

	s.recordAudit(r.Context(), pr.TenantID, "sheetops.solve", pr.ID, map[string]any{
		"mode":        mode,
		"approval_id": approvalID,
	}, time.Now())
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":          true,
		"mode":        mode,
		"result":      result,
		"approval_id": approvalID,
	})
}

func (s *server) sheetOpsExport(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if _, ok := s.appFor(pr); !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	var body sheetops.ExportRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<20)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "JSON xuất hồ sơ không hợp lệ", Fault: contracts.FaultInput})
		return
	}
	var xlsxTplBytes []byte
	if name := strings.TrimSpace(body.XlsxTemplate); name != "" {
		raw, err := s.loadSheetOpsTemplate(r.Context(), pr.TenantID, name)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, errBody{Error: err.Error(), Fault: contracts.FaultInput})
			return
		}
		xlsxTplBytes = raw
	}
	var tplBytes []byte
	if name := strings.TrimSpace(body.DocxTemplate); name != "" {
		raw, err := s.loadSheetOpsTemplate(r.Context(), pr.TenantID, name)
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
		cfg, _ := s.loadSheetOpsConfig(r.Context(), pr.TenantID)
		if code := strings.TrimSpace(cfg.TemplateDocCodes[strings.TrimSpace(body.DocxTemplate)]); code != "" {
			body.Placeholders["doc_code"] = code
		} else {
			body.Placeholders["doc_code"] = "..../...."
		}
	}
	if masterVars := s.loadSheetOpsMasterVars(r.Context(), pr.TenantID); len(masterVars) > 0 {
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
	s.recordAudit(r.Context(), pr.TenantID, "sheetops.export", pr.ID, map[string]any{
		"title":       body.Title,
		"bundle_size": len(zipBytes),
	}, time.Now())
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="sheetops_bundle.zip"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(zipBytes)
}

func (s *server) sheetOpsParseLines(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if _, ok := s.appFor(pr); !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxSheetOpsUploadBytes)
	if err := r.ParseMultipartForm(maxSheetOpsUploadBytes); err != nil {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "không đọc được dữ liệu upload excel", Fault: contracts.FaultInput})
		return
	}
	raw, err := s.readWorkbookFromRequest(r, pr.TenantID, "file", "sheet_url", "asset_name")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errBody{Error: err.Error(), Fault: contracts.FaultInput})
		return
	}
	startRow, _ := strconv.Atoi(strings.TrimSpace(r.FormValue("start_row")))
	sheetHint := strings.TrimSpace(r.FormValue("sheet"))
	if sheetHint == "" {
		if tCfg, _ := s.loadSheetOpsConfig(r.Context(), pr.TenantID); strings.TrimSpace(tCfg.DefaultSheetFilter) != "" {
			sheetHint = tCfg.DefaultSheetFilter
		}
	}
	parsed, err := sheetops.ParseWorkbookLines(
		raw,
		sheetHint,
		r.FormValue("name_col"),
		r.FormValue("value_col"),
		startRow,
	)
	if err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, errBody{Error: err.Error(), Fault: contracts.FaultInput})
		return
	}
	writeJSON(w, http.StatusOK, parsed)
}

func (s *server) sheetOpsPatchXlsx(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if _, ok := s.appFor(pr); !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxSheetOpsUploadBytes)
	if err := r.ParseMultipartForm(maxSheetOpsUploadBytes); err != nil {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "không đọc được dữ liệu upload excel", Fault: contracts.FaultInput})
		return
	}
	file, _, err := r.FormFile("file")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "thiếu tệp excel gốc (field 'file')", Fault: contracts.FaultInput})
		return
	}
	raw, err := io.ReadAll(file)
	_ = file.Close()
	if err != nil || len(raw) == 0 {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "tệp excel gốc trống hoặc lỗi đọc", Fault: contracts.FaultInput})
		return
	}
	var patches map[string]int64
	if err := json.Unmarshal([]byte(r.FormValue("patches_json")), &patches); err != nil || len(patches) == 0 {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "patches_json không hợp lệ hoặc trống", Fault: contracts.FaultInput})
		return
	}
	patched, err := sheetops.PatchWorkbookCells(raw, r.FormValue("sheet"), patches)
	if err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, errBody{Error: err.Error(), Fault: contracts.FaultCode})
		return
	}
	s.recordAudit(r.Context(), pr.TenantID, "sheetops.patch_xlsx", pr.ID, map[string]any{
		"sheet":         r.FormValue("sheet"),
		"patched_cells": len(patches),
	}, time.Now())
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", `attachment; filename="sheetops_patched.xlsx"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(patched)
}

func (s *server) readWorkbookFromRequest(r *http.Request, tenantID contracts.TenantID, fileField, urlField, assetField string) ([]byte, error) {
	if file, hdr, err := r.FormFile(fileField); err == nil {
		defer file.Close()
		raw, rerr := io.ReadAll(io.LimitReader(file, maxSheetOpsUploadBytes))
		if rerr != nil || len(raw) == 0 {
			return nil, io.ErrUnexpectedEOF
		}
		filename := ""
		if hdr != nil {
			filename = hdr.Filename
		}
		if normalized, _, nerr := sheetops.NormalizeTabularToXLSX(raw, filename); nerr != nil {
			return nil, nerr
		} else {
			return normalized, nil
		}
	}
	if assetField != "" {
		if assetName := strings.TrimSpace(r.FormValue(assetField)); assetName != "" {
			raw, aerr := s.loadSheetOpsWorkbook(r.Context(), tenantID, assetName)
			if aerr != nil {
				return nil, aerr
			}
			if normalized, _, nerr := sheetops.NormalizeTabularToXLSX(raw, assetName); nerr == nil {
				return normalized, nil
			}
			return raw, nil
		}
	}
	if link := strings.TrimSpace(r.FormValue(urlField)); link != "" {
		return sheetops.FetchWorkbookFromHTTPS(r.Context(), link, maxSheetOpsUploadBytes)
	}
	return nil, io.ErrUnexpectedEOF
}
