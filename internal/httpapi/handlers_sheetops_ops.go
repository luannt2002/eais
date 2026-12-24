package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/intelligence/models"
	"github.com/luannt2002/eais/plugins/sheetops"
)

func (s *server) sheetOpsAutoFix(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if _, ok := s.appFor(pr); !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxSheetOpsUploadBytes)
	if err := r.ParseMultipartForm(maxSheetOpsUploadBytes); err != nil {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "không đọc được tệp Excel tải lên", Fault: contracts.FaultInput})
		return
	}
	primaryBytes, err := readWorkbookFromFormOrURL(r, "file", "sheet_url")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errBody{Error: err.Error(), Fault: contracts.FaultInput})
		return
	}
	var rules sheetops.AuditRuleSet
	if allRules := s.loadAllSheetOpsRules(r.Context(), pr.TenantID); len(allRules) > 0 {
		if _, matched, ok := sheetops.SelectBestRuleProfile(primaryBytes, allRules); ok {
			rules = matched
		}
	}
	fixedBytes, changes, err := sheetops.AutoFixWorkbook(primaryBytes, rules)
	if err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, errBody{Error: err.Error(), Fault: contracts.FaultCode})
		return
	}
	s.recordAudit(r.Context(), pr.TenantID, "sheetops.autofix", pr.ID, map[string]any{
		"change_count": len(changes),
	}, time.Now())
	if strings.EqualFold(r.FormValue("format"), "json") {
		rawChanges, _ := json.Marshal(changes)
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":           true,
			"change_count": len(changes),
			"changes":      json.RawMessage(rawChanges),
		})
		return
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", `attachment; filename="sheetops_autofixed.xlsx"`)
	w.Header().Set("X-SheetOps-Fix-Count", strconv.Itoa(len(changes)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(fixedBytes)
}

func (s *server) sheetOpsRouteIntent(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if _, ok := s.appFor(pr); !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	var body struct {
		Query    string `json:"query"`
		Filename string `json:"filename"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "JSON định tuyến không hợp lệ", Fault: contracts.FaultInput})
		return
	}
	h, found := s.loadSheetOpsHarness(r.Context(), pr.TenantID)
	if !found {
		writeJSON(w, http.StatusOK, sheetops.RouteDecision{Matched: false})
		return
	}
	decision := sheetops.RouteTenantIntent(h, body.Query, body.Filename)
	writeJSON(w, http.StatusOK, decision)
}

func (s *server) sheetOpsAssist(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	app, ok := s.appFor(pr)
	if !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	if app.Model == nil {
		writeJSON(w, http.StatusServiceUnavailable, errBody{Error: "máy chủ chưa cấu hình LLM gateway cho tenant này", Fault: contracts.FaultCode})
		return
	}
	var body struct {
		Query       string `json:"query"`
		Filename    string `json:"filename,omitempty"`
		ContextText string `json:"context_text,omitempty"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "JSON yêu cầu trợ lý không hợp lệ", Fault: contracts.FaultInput})
		return
	}
	rawQuery := strings.TrimSpace(body.Query)
	if rawQuery == "" {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "vui lòng nhập câu hỏi hoặc chỉ đạo cần AI hỗ trợ", Fault: contracts.FaultInput})
		return
	}

	dlpRedacted := false
	safeQuery := rawQuery
	safeContext := strings.TrimSpace(body.ContextText)
	if app.DLP != nil {
		if scrubbed, hit := app.DLP.Scrub(safeQuery); hit {
			safeQuery = scrubbed
			dlpRedacted = true
		}
		if safeContext != "" {
			if scrubbed, hit := app.DLP.Scrub(safeContext); hit {
				safeContext = scrubbed
				dlpRedacted = true
			}
		}
	}

	cfg, _ := s.loadSheetOpsConfig(r.Context(), pr.TenantID)
	h, _ := s.loadSheetOpsHarness(r.Context(), pr.TenantID)
	masterVars := s.loadSheetOpsMasterVars(r.Context(), pr.TenantID)
	decision := sheetops.RouteTenantIntent(h, safeQuery, body.Filename)
	sysPrompt := sheetops.BuildAssistSystemPrompt(cfg, h, decision, masterVars)

	userPrompt := safeQuery
	if safeContext != "" {
		userPrompt = safeQuery + "\n\n[VERIFIED CONTEXT]\n" + safeContext
	}

	ctx, cancel := context.WithTimeout(r.Context(), s.askTimeout)
	defer cancel()
	draft, err := app.Model.Generate(ctx, models.Request{
		Question:  userPrompt,
		Role:      sysPrompt,
		RawPrompt: true,
	})
	if err != nil {
		writeJSON(w, http.StatusBadGateway, errBody{Error: "không thể gọi LLM gateway: " + err.Error(), Fault: contracts.FaultCode})
		return
	}
	modelName := strings.TrimSpace(draft.Model)
	if modelName == "" {
		modelName = app.Model.Name
	}
	s.recordAudit(r.Context(), pr.TenantID, "sheetops.assist", pr.ID, map[string]any{
		"matched":      decision.Matched,
		"dlp_redacted": dlpRedacted,
		"model":        modelName,
	}, time.Now())
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":           true,
		"answer":       strings.TrimSpace(draft.Text),
		"model":        modelName,
		"dlp_redacted": dlpRedacted,
		"route":        decision,
	})
}
