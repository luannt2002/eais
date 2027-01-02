package reconcilehttp

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/core/module"
	"github.com/luannt2002/eais/plugins/reconcile"
)

type batchReconcileRequest struct {
	Left      []reconcile.BatchEntry `json:"left"`
	Right     []reconcile.BatchEntry `json:"right"`
	Tolerance string                 `json:"tolerance,omitempty"`
	Unit      string                 `json:"unit,omitempty"`
}

type errBody struct {
	Error string `json:"error"`
	Fault string `json:"fault,omitempty"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func RegisterRoutes(mux *http.ServeMux, deps module.CoreDeps) {
	mux.HandleFunc("POST /v1/reports/reconcile/batch", deps.AdminOnly(func(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
		handleReconcileBatch(w, r, pr, deps)
	}))
}

func handleReconcileBatch(w http.ResponseWriter, r *http.Request, pr contracts.Principal, deps module.CoreDeps) {
	if deps.HasTenant != nil && !deps.HasTenant(pr) {
		writeJSON(w, http.StatusForbidden, errBody{Error: "cần quyền quản trị toàn phạm vi để đối soát hàng loạt", Fault: contracts.FaultPolicy})
		return
	}
	var req batchReconcileRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		if errors.Is(err, io.EOF) {
			writeJSON(w, http.StatusBadRequest, errBody{Error: "thân yêu cầu rỗng", Fault: contracts.FaultInput})
			return
		}
		writeJSON(w, http.StatusBadRequest, errBody{Error: err.Error(), Fault: contracts.FaultInput})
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
	if deps.RecordAudit != nil {
		deps.RecordAudit(r.Context(), pr.TenantID, "reconcile.reconcile_batch", pr.ID, map[string]any{
			"principal":  pr.ID,
			"matched":    res.Matched,
			"mismatches": len(res.Mismatches),
			"balanced":   res.Balanced,
			"unit":       req.Unit,
		}, time.Now().UTC())
	}
	writeJSON(w, http.StatusOK, res)
}
