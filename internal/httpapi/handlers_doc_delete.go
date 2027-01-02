package httpapi

import (
	"net/http"
	"strings"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	storecontracts "github.com/luannt2002/eais/internal/store/contracts"
	"github.com/luannt2002/eais/observability/traces"
)

type documentLister = storecontracts.DocumentLister

type documentDeleter = storecontracts.DocumentDeleter

func (s *server) documentDelete(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if _, ok := s.appFor(pr); !ok || !s.fullAccess(pr) {
		writeJSON(w, http.StatusForbidden, errBody{Error: "cần quyền quản trị toàn phạm vi để xóa tài liệu", Fault: contracts.FaultPolicy})
		return
	}
	docID := strings.TrimSpace(r.PathValue("id"))
	if docID == "" {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "thiếu mã tài liệu cần xóa", Fault: contracts.FaultInput})
		return
	}
	dd, ok := any(s.st).(documentDeleter)
	if !ok {
		writeJSON(w, http.StatusNotImplemented, errBody{Error: "kho lưu trữ hiện tại chưa hỗ trợ xóa tài liệu", Fault: contracts.FaultCode})
		return
	}
	deleted, err := dd.DeleteDocument(contracts.WithTenant(r.Context(), pr.TenantID), docID)
	if err != nil {
		fault, msg := traces.SanitizeError(err)
		writeJSON(w, contracts.HTTPStatus(err), errBody{Error: msg, Fault: publicFault(fault)})
		return
	}
	if deleted == 0 {
		writeJSON(w, http.StatusNotFound, errBody{Error: "không tìm thấy tài liệu với mã này", Fault: contracts.FaultInput})
		return
	}
	if s.answerCache != nil {
		s.answerCache.InvalidateTenant(pr.TenantID)
	}
	invalidateCatalogCacheForTenant(pr.TenantID)
	invalidateDocAdvisoryCacheForTenant(pr.TenantID)
	s.notifyTenantIngest(pr.TenantID)
	s.recordAudit(r.Context(), pr.TenantID, "doc-delete:"+docID, "document.delete", map[string]any{
		"principal":   pr.ID,
		"document_id": docID,
		"rows":        deleted,
	}, time.Now().UTC())
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true, "document_id": docID, "rows": deleted})
}

func canReadDocumentACL(pr contracts.Principal, acl []string, full bool) bool {
	if full {
		return true
	}
	if len(acl) == 0 {
		return false
	}
	for _, allowed := range acl {
		if allowed == "*" {
			return true
		}
		for _, role := range pr.Roles {
			if role == allowed {
				return true
			}
		}
	}
	return false
}
