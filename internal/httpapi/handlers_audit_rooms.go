package httpapi

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/luannt2002/eais/core/contracts"
	storecontracts "github.com/luannt2002/eais/internal/store/contracts"
	"github.com/luannt2002/eais/observability/traces"
)

type auditRoomsStore = storecontracts.AuditRoomsStore

func (s *server) agentAuditRooms(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	a, ok := s.appFor(pr)
	if !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	wid := strings.ToLower(strings.TrimSpace(r.PathValue("id")))
	aid := strings.ToLower(strings.TrimSpace(r.PathValue("agent_id")))
	if wid == "" || aid == "" {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "thiếu workspace_id hoặc agent_id", Fault: contracts.FaultInput})
		return
	}
	actorLevel := a.RT.Policy.RoleLevel(pr)
	if ws, okWS := any(s.st).(workspaceStore); okWS {
		if !s.ensureWorkspaceAccess(r.Context(), ws, pr, actorLevel, wid) {
			writeJSON(w, http.StatusForbidden, errBody{Error: "không có quyền xem audit workspace này", Fault: contracts.FaultPolicy})
			return
		}
	}
	as, okAS := any(s.st).(auditRoomsStore)
	if !okAS {
		writeJSON(w, http.StatusOK, storecontracts.AuditRoomsReport{Rooms: []storecontracts.AuditRoomGroup{}})
		return
	}
	limit := 80
	if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 && n <= 200 {
			limit = n
		}
	}
	report, err := as.ListAgentAuditRooms(r.Context(), pr.TenantID, wid, aid, limit)
	if err != nil {
		fault, msg := traces.SanitizeError(err)
		writeJSON(w, contracts.HTTPStatus(err), errBody{Error: msg, Fault: publicFault(fault)})
		return
	}
	writeJSON(w, http.StatusOK, report)
}
