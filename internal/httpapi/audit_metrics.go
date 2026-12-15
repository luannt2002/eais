package httpapi

import (
	"net/http"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/core/policy"
	"github.com/luannt2002/eais/observability/traces"
)

func (s *server) auditChainGet(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	a, ok := s.appFor(pr)
	if !ok || !a.RT.Policy.Allows(pr, policy.CapMetricsRead) {
		writeJSON(w, http.StatusForbidden, errBody{Error: "không có quyền xem chuỗi kiểm toán (cần quyền metrics.read)", Fault: contracts.FaultPolicy})
		return
	}
	rows, err := s.auditChain.Rows(r.Context(), pr.TenantID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errBody{Error: "không đọc được chuỗi kiểm toán", Fault: contracts.FaultCode})
		return
	}
	anchor := ""
	if anchored, ok := s.auditChain.(interface {
		AnchorPrevHash(contracts.TenantID) string
	}); ok {
		anchor = anchored.AnchorPrevHash(pr.TenantID)
	}
	mismatches := traces.VerifyAuditChainFrom(rows, anchor)
	headHash := ""
	if len(rows) > 0 {
		headHash = rows[len(rows)-1].RowHash
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"tenant_id":  pr.TenantID,
		"count":      len(rows),
		"valid":      len(mismatches) == 0,
		"head_hash":  headHash,
		"mismatches": mismatches,
		"rows":       rows,
	})
}
