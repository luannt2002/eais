package sheetopshttp

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/modules/sheetops/store"
)

func (h *Handler) runsList(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if !h.hasTenant(pr) {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	if !h.store.Ready() {
		writeJSON(w, http.StatusOK, map[string]any{"runs": []store.RunRow{}, "source": "local"})
		return
	}
	rows, err := h.store.ListRuns(r.Context(), pr.TenantID, 40)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errBody{Error: err.Error(), Fault: contracts.FaultCode})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"runs": rows, "source": "postgres"})
}

func (h *Handler) runRecord(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if !h.hasTenant(pr) {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	if !h.store.Ready() {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "persisted": false})
		return
	}
	var body store.RunRow
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "JSON lịch sử không hợp lệ", Fault: contracts.FaultInput})
		return
	}
	if strings.TrimSpace(body.ID) == "" || strings.TrimSpace(body.Action) == "" {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "thiếu id hoặc action", Fault: contracts.FaultInput})
		return
	}
	body.TenantID = string(pr.TenantID)
	body.UserID = pr.ID
	if body.CreatedAt.IsZero() {
		body.CreatedAt = time.Now()
	}
	if err := h.store.RecordRun(r.Context(), pr.TenantID, body); err != nil {
		writeJSON(w, http.StatusInternalServerError, errBody{Error: err.Error(), Fault: contracts.FaultCode})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "persisted": true})
}

func (h *Handler) scenariosList(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if !h.hasTenant(pr) {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	if !h.store.Ready() {
		writeJSON(w, http.StatusOK, map[string]any{"scenarios": []store.ScenarioRow{}, "source": "local"})
		return
	}
	rows, err := h.store.ListScenarios(r.Context(), pr.TenantID, 30)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errBody{Error: err.Error(), Fault: contracts.FaultCode})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"scenarios": rows, "source": "postgres"})
}

func (h *Handler) scenarioUpsert(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if !h.hasTenant(pr) {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	if !h.store.Ready() {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "persisted": false})
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" || strings.Contains(id, "..") || strings.ContainsAny(id, `/\`) {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "id phương án không hợp lệ", Fault: contracts.FaultInput})
		return
	}
	var body store.ScenarioRow
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "JSON phương án không hợp lệ", Fault: contracts.FaultInput})
		return
	}
	body.ID = id
	body.TenantID = string(pr.TenantID)
	body.UpdatedBy = pr.ID
	if err := h.store.UpsertScenario(r.Context(), pr.TenantID, body); err != nil {
		writeJSON(w, http.StatusInternalServerError, errBody{Error: err.Error(), Fault: contracts.FaultCode})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "persisted": true, "id": id})
}

func (h *Handler) scenarioDelete(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if !h.hasTenant(pr) {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	if !h.store.Ready() {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "persisted": false})
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "thiếu id phương án", Fault: contracts.FaultInput})
		return
	}
	if err := h.store.DeleteScenario(r.Context(), pr.TenantID, id); err != nil {
		writeJSON(w, http.StatusInternalServerError, errBody{Error: err.Error(), Fault: contracts.FaultCode})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
