package httpapi

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	storecontracts "github.com/luannt2002/eais/internal/store/contracts"
)

type sheetOpsHistoryStore = storecontracts.SheetOpsHistoryStore

func (s *server) sheetOpsHistoryStore() (sheetOpsHistoryStore, bool) {
	st, ok := any(s.st).(sheetOpsHistoryStore)
	return st, ok
}

func (s *server) sheetOpsRunsList(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if _, ok := s.appFor(pr); !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	st, ok := s.sheetOpsHistoryStore()
	if !ok {
		writeJSON(w, http.StatusOK, map[string]any{"runs": []storecontracts.SheetOpsRunRow{}, "source": "local"})
		return
	}
	rows, err := st.ListSheetOpsRuns(r.Context(), pr.TenantID, 40)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errBody{Error: err.Error(), Fault: contracts.FaultCode})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"runs": rows, "source": "postgres"})
}

func (s *server) sheetOpsRunRecord(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if _, ok := s.appFor(pr); !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	st, ok := s.sheetOpsHistoryStore()
	if !ok {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "persisted": false})
		return
	}
	var body storecontracts.SheetOpsRunRow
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
	if err := st.RecordSheetOpsRun(r.Context(), pr.TenantID, body); err != nil {
		writeJSON(w, http.StatusInternalServerError, errBody{Error: err.Error(), Fault: contracts.FaultCode})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "persisted": true})
}

func (s *server) sheetOpsScenariosList(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if _, ok := s.appFor(pr); !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	st, ok := s.sheetOpsHistoryStore()
	if !ok {
		writeJSON(w, http.StatusOK, map[string]any{"scenarios": []storecontracts.SheetOpsScenarioRow{}, "source": "local"})
		return
	}
	rows, err := st.ListSheetOpsScenarios(r.Context(), pr.TenantID, 30)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errBody{Error: err.Error(), Fault: contracts.FaultCode})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"scenarios": rows, "source": "postgres"})
}

func (s *server) sheetOpsScenarioUpsert(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if _, ok := s.appFor(pr); !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	st, ok := s.sheetOpsHistoryStore()
	if !ok {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "persisted": false})
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" || strings.Contains(id, "..") || strings.ContainsAny(id, `/\`) {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "id phương án không hợp lệ", Fault: contracts.FaultInput})
		return
	}
	var body storecontracts.SheetOpsScenarioRow
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "JSON phương án không hợp lệ", Fault: contracts.FaultInput})
		return
	}
	body.ID = id
	body.TenantID = string(pr.TenantID)
	body.UpdatedBy = pr.ID
	if err := st.UpsertSheetOpsScenario(r.Context(), pr.TenantID, body); err != nil {
		writeJSON(w, http.StatusInternalServerError, errBody{Error: err.Error(), Fault: contracts.FaultCode})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "persisted": true, "id": id})
}

func (s *server) sheetOpsScenarioDelete(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if _, ok := s.appFor(pr); !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	st, ok := s.sheetOpsHistoryStore()
	if !ok {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "persisted": false})
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "thiếu id phương án", Fault: contracts.FaultInput})
		return
	}
	if err := st.DeleteSheetOpsScenario(r.Context(), pr.TenantID, id); err != nil {
		writeJSON(w, http.StatusInternalServerError, errBody{Error: err.Error(), Fault: contracts.FaultCode})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
