package httpapi

import (
	"net/http"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/execution/reconcile"
)

type batchReconcileRequest struct {
	Left      []reconcile.BatchEntry `json:"left"`
	Right     []reconcile.BatchEntry `json:"right"`
	Tolerance string                 `json:"tolerance,omitempty"`
	Unit      string                 `json:"unit,omitempty"`
}

func (s *server) reportsReconcileBatchRun(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if _, ok := s.appFor(pr); !ok || !s.fullAccess(pr) {
		writeJSON(w, http.StatusForbidden, errBody{Error: "cần quyền quản trị toàn phạm vi để đối soát hàng loạt", Fault: contracts.FaultPolicy})
		return
	}
	var req batchReconcileRequest
	if status, err := decodeStrict(w, r, &req, "left, right, tolerance, unit"); err != nil {
		writeJSON(w, status, errBody{Error: err.Error(), Fault: contracts.FaultInput})
		return
	}
	if len(req.Left) > 5000 || len(req.Right) > 5000 {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "tối đa 5000 dòng mỗi bên cho một lượt đối soát", Fault: contracts.FaultInput})
		return
	}
	res, err := reconcile.ReconcileBatch(req.Left, req.Right, req.Tolerance)
	if err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, errBody{Error: err.Error(), Fault: contracts.FaultInput})
		return
	}
	s.recordAudit(r.Context(), pr.TenantID, "rec-batch-"+time.Now().UTC().Format("20060102150405"), "reconcile.reconcile_batch", map[string]any{
		"principal":  pr.ID,
		"matched":    res.Matched,
		"mismatches": len(res.Mismatches),
		"balanced":   res.Balanced,
		"unit":       req.Unit,
	}, time.Now().UTC())
	writeJSON(w, http.StatusOK, res)
}
