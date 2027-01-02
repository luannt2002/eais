package sheetopshttp

import (
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/plugins/sheetops"
)

func (h *Handler) readWorkbookFromRequest(r *http.Request, tenantID contracts.TenantID, fileField, urlField, assetField string) ([]byte, error) {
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
			raw, aerr := h.loadWorkbook(r.Context(), tenantID, assetName)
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

func (h *Handler) autoFix(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if !h.hasTenant(pr) {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxSheetOpsUploadBytes)
	if err := r.ParseMultipartForm(maxSheetOpsUploadBytes); err != nil {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "không đọc được tệp Excel tải lên", Fault: contracts.FaultInput})
		return
	}
	primaryBytes, err := h.readWorkbookFromRequest(r, pr.TenantID, "file", "sheet_url", "asset_name")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errBody{Error: err.Error(), Fault: contracts.FaultInput})
		return
	}
	var rules sheetops.AuditRuleSet
	if allRules := h.loadAllRules(r.Context(), pr.TenantID); len(allRules) > 0 {
		if _, matched, ok := sheetops.SelectBestRuleProfile(primaryBytes, allRules); ok {
			rules = matched
		}
	}
	fixedBytes, changes, err := sheetops.AutoFixWorkbook(primaryBytes, rules)
	if err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, errBody{Error: err.Error(), Fault: contracts.FaultCode})
		return
	}
	h.recordAudit(r, pr, "sheetops.autofix", map[string]any{"change_count": len(changes)})
	if strings.EqualFold(r.FormValue("format"), "json") {
		rawChanges, _ := json.Marshal(changes)
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "change_count": len(changes), "changes": json.RawMessage(rawChanges)})
		return
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", `attachment; filename="sheetops_autofixed.xlsx"`)
	w.Header().Set("X-SheetOps-Fix-Count", strconv.Itoa(len(changes)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(fixedBytes)
}

func (h *Handler) routeIntent(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if !h.hasTenant(pr) {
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
	th, found := h.loadHarness(r.Context(), pr.TenantID)
	if !found {
		writeJSON(w, http.StatusOK, sheetops.RouteDecision{Matched: false})
		return
	}
	writeJSON(w, http.StatusOK, sheetops.RouteTenantIntent(th, body.Query, body.Filename))
}

func (h *Handler) detectHandler(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if !h.hasTenant(pr) {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	th, found := h.loadHarness(r.Context(), pr.TenantID)
	if !found || len(th.Handlers) == 0 {
		writeJSON(w, http.StatusOK, sheetops.HandlerDetection{Matched: false})
		return
	}
	var filename, sheetURL string
	var sheets, headers []string
	ct := strings.ToLower(strings.TrimSpace(r.Header.Get("Content-Type")))
	if strings.HasPrefix(ct, "multipart/form-data") {
		r.Body = http.MaxBytesReader(w, r.Body, maxSheetOpsUploadBytes)
		if err := r.ParseMultipartForm(maxSheetOpsUploadBytes); err != nil {
			writeJSON(w, http.StatusBadRequest, errBody{Error: "không đọc được dữ liệu tải lên", Fault: contracts.FaultInput})
			return
		}
		sheetURL = strings.TrimSpace(r.FormValue("sheet_url"))
		filename = strings.TrimSpace(r.FormValue("filename"))
		if file, hdr, err := r.FormFile("file"); err == nil {
			defer file.Close()
			if filename == "" && hdr != nil {
				filename = hdr.Filename
			}
			if strings.HasSuffix(strings.ToLower(filename), ".xlsx") {
				if raw, rerr := readLimitedBytes(file, maxSheetOpsUploadBytes); rerr == nil && len(raw) > 0 {
					sheets, headers = sheetops.ExtractWorkbookSignatures(raw)
				}
			}
		} else if sheetURL != "" {
			if raw, ferr := sheetops.FetchWorkbookFromHTTPS(r.Context(), sheetURL, maxSheetOpsUploadBytes); ferr == nil && len(raw) > 0 {
				sheets, headers = sheetops.ExtractWorkbookSignatures(raw)
			}
		}
	} else {
		var body struct {
			Filename string   `json:"filename"`
			SheetURL string   `json:"sheet_url"`
			Sheets   []string `json:"sheets"`
			Headers  []string `json:"headers"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, errBody{Error: "JSON nhận diện đầu việc không hợp lệ", Fault: contracts.FaultInput})
			return
		}
		filename, sheetURL, sheets, headers = body.Filename, body.SheetURL, body.Sheets, body.Headers
	}
	writeJSON(w, http.StatusOK, sheetops.DetectWorkflowHandler(th, filename, sheets, headers, sheetURL))
}

func (h *Handler) diff(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if !h.hasTenant(pr) {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxSheetOpsUploadBytes*2)
	if err := r.ParseMultipartForm(maxSheetOpsUploadBytes * 2); err != nil {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "không đọc được 2 tệp Excel tải lên", Fault: contracts.FaultInput})
		return
	}
	baseBytes, err := h.readWorkbookFromRequest(r, pr.TenantID, "base_file", "base_url", "base_asset")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "bản gốc: " + err.Error(), Fault: contracts.FaultInput})
		return
	}
	targetBytes, err := h.readWorkbookFromRequest(r, pr.TenantID, "target_file", "target_url", "target_asset")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "bản mới: " + err.Error(), Fault: contracts.FaultInput})
		return
	}
	rep, err := sheetops.CompareWorkbooks(baseBytes, targetBytes, r.FormValue("sheet"), r.FormValue("key_col"), r.FormValue("value_col"))
	if err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, errBody{Error: err.Error(), Fault: contracts.FaultCode})
		return
	}
	h.recordAudit(r, pr, "sheetops.diff", map[string]any{"added": rep.AddedCount, "removed": rep.RemovedCount, "changed": rep.ChangedCount})
	writeJSON(w, http.StatusOK, rep)
}

func (h *Handler) merge(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if !h.hasTenant(pr) {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxSheetOpsUploadBytes*4)
	if err := r.ParseMultipartForm(maxSheetOpsUploadBytes * 4); err != nil {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "không đọc được danh sách tệp Excel tải lên", Fault: contracts.FaultInput})
		return
	}
	headers := r.MultipartForm.File["files"]
	if len(headers) == 0 {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "vui lòng chọn ít nhất 1 tệp Excel (.xlsx) để gộp", Fault: contracts.FaultInput})
		return
	}
	named := make([]sheetops.NamedWorkbook, 0, len(headers))
	for _, hdr := range headers {
		if hdr == nil {
			continue
		}
		f, err := hdr.Open()
		if err != nil {
			writeJSON(w, http.StatusBadRequest, errBody{Error: "không mở được tệp " + hdr.Filename, Fault: contracts.FaultInput})
			return
		}
		raw, rerr := readLimitedBytes(f, maxSheetOpsUploadBytes)
		_ = f.Close()
		if rerr != nil || len(raw) == 0 {
			writeJSON(w, http.StatusBadRequest, errBody{Error: "không đọc được nội dung tệp " + hdr.Filename, Fault: contracts.FaultInput})
			return
		}
		if normalized, _, nerr := sheetops.NormalizeTabularToXLSX(raw, hdr.Filename); nerr != nil {
			writeJSON(w, http.StatusBadRequest, errBody{Error: hdr.Filename + ": " + nerr.Error(), Fault: contracts.FaultInput})
			return
		} else {
			raw = normalized
		}
		named = append(named, sheetops.NamedWorkbook{Name: hdr.Filename, Data: raw})
	}
	mergedBytes, summary, err := sheetops.MergeWorkbooks(named, r.FormValue("sheet"))
	if err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, errBody{Error: err.Error(), Fault: contracts.FaultCode})
		return
	}
	h.recordAudit(r, pr, "sheetops.merge", map[string]any{"file_count": summary.FileCount, "total_rows": summary.TotalRows})
	if strings.EqualFold(r.FormValue("format"), "json") {
		writeJSON(w, http.StatusOK, summary)
		return
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", `attachment; filename="sheetops_tong_hop.xlsx"`)
	w.Header().Set("X-SheetOps-Merge-Rows", strconv.Itoa(summary.TotalRows))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(mergedBytes)
}

func (h *Handler) templatePlaceholders(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if !h.hasTenant(pr) {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	name := strings.TrimSpace(r.PathValue("name"))
	if name == "" {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "thiếu tên mẫu văn bản", Fault: contracts.FaultInput})
		return
	}
	raw, err := h.loadTemplate(r.Context(), pr.TenantID, name)
	if err != nil {
		writeJSON(w, http.StatusNotFound, errBody{Error: err.Error(), Fault: contracts.FaultInput})
		return
	}
	vars, rowFields, err := sheetops.ExtractDocxPlaceholders(raw)
	if err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, errBody{Error: err.Error(), Fault: contracts.FaultCode})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"name": name, "placeholders": vars, "row_fields": rowFields})
}

func (h *Handler) compareScenarios(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if !h.hasTenant(pr) {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	var body struct {
		Title     string                    `json:"title"`
		Scenarios []sheetops.ScenarioColumn `json:"scenarios"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<20)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "JSON so sánh phương án không hợp lệ", Fault: contracts.FaultInput})
		return
	}
	if len(body.Scenarios) == 0 {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "cần ít nhất 1 phương án để xuất bảng so sánh", Fault: contracts.FaultInput})
		return
	}
	xlsxBytes, err := sheetops.BuildScenarioComparisonXLSX(body.Title, body.Scenarios)
	if err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, errBody{Error: err.Error(), Fault: contracts.FaultCode})
		return
	}
	h.recordAudit(r, pr, "sheetops.compare_scenarios", map[string]any{"scenario_count": len(body.Scenarios)})
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", `attachment; filename="so_sanh_phuong_an.xlsx"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(xlsxBytes)
}

func (h *Handler) aggregate(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if !h.hasTenant(pr) {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxSheetOpsUploadBytes)
	if err := r.ParseMultipartForm(maxSheetOpsUploadBytes); err != nil {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "không đọc được tệp bảng tính tải lên", Fault: contracts.FaultInput})
		return
	}
	raw, err := h.readWorkbookFromRequest(r, pr.TenantID, "file", "sheet_url", "asset_name")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errBody{Error: err.Error(), Fault: contracts.FaultInput})
		return
	}
	rep, xlsxBytes, err := sheetops.AggregateWorkbook(raw, r.FormValue("sheet"), r.FormValue("group_col"), r.FormValue("value_col"))
	if err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, errBody{Error: err.Error(), Fault: contracts.FaultCode})
		return
	}
	h.recordAudit(r, pr, "sheetops.aggregate", map[string]any{"group_count": rep.GroupCount, "total_rows": rep.TotalRows})
	if strings.EqualFold(r.FormValue("format"), "json") {
		writeJSON(w, http.StatusOK, rep)
		return
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", `attachment; filename="tong_hop_nhom.xlsx"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(xlsxBytes)
}
