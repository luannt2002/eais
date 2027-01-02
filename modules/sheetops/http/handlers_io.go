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

func (h *Handler) parseLines(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if !h.hasTenant(pr) {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxSheetOpsUploadBytes)
	if err := r.ParseMultipartForm(maxSheetOpsUploadBytes); err != nil {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "không đọc được dữ liệu upload excel", Fault: contracts.FaultInput})
		return
	}
	raw, err := h.readWorkbookFromRequest(r, pr.TenantID, "file", "sheet_url", "asset_name")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errBody{Error: err.Error(), Fault: contracts.FaultInput})
		return
	}
	startRow, _ := strconv.Atoi(strings.TrimSpace(r.FormValue("start_row")))
	sheetHint := strings.TrimSpace(r.FormValue("sheet"))
	if sheetHint == "" {
		if tCfg, _ := h.loadConfig(r.Context(), pr.TenantID); strings.TrimSpace(tCfg.DefaultSheetFilter) != "" {
			sheetHint = tCfg.DefaultSheetFilter
		}
	}
	parsed, err := sheetops.ParseWorkbookLines(raw, sheetHint, r.FormValue("name_col"), r.FormValue("value_col"), startRow)
	if err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, errBody{Error: err.Error(), Fault: contracts.FaultInput})
		return
	}
	writeJSON(w, http.StatusOK, parsed)
}

func (h *Handler) patchXlsx(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if !h.hasTenant(pr) {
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
	h.recordAudit(r, pr, "sheetops.patch_xlsx", map[string]any{"sheet": r.FormValue("sheet"), "patched_cells": len(patches)})
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", `attachment; filename="sheetops_patched.xlsx"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(patched)
}
