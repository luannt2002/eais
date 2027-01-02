package reconcilehttp

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/core/module"
	"github.com/luannt2002/eais/plugins/reconcile"
)

func TestBatchReconcileHTTPAdapter(t *testing.T) {
	admin := contracts.Principal{ID: "u-admin", TenantID: "t1", Kind: contracts.PrincipalUser, Roles: []string{"admin"}}
	staff := contracts.Principal{ID: "u-staff", TenantID: "t1", Kind: contracts.PrincipalUser, Roles: []string{"staff"}}

	deps := module.CoreDeps{
		HasTenant: func(pr contracts.Principal) bool { return pr.TenantID == "t1" },
		AdminOnly: func(h func(http.ResponseWriter, *http.Request, contracts.Principal)) http.HandlerFunc {
			return func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("X-Test-Role") != "admin" {
					writeJSON(w, http.StatusForbidden, errBody{Error: "forbidden", Fault: contracts.FaultPolicy})
					return
				}
				h(w, r, admin)
			}
		},
	}
	mux := http.NewServeMux()
	RegisterRoutes(mux, deps)

	body := `{"left":[{"ref_id":"INV-1","amount":"1000"},{"ref_id":"INV-2","amount":"2500"}],"right":[{"ref_id":"INV-1","amount":"1000"},{"ref_id":"INV-2","amount":"2400"}],"tolerance":"0","unit":"VND"}`

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v1/reports/reconcile/batch", bytes.NewBufferString(body))
	req.Header.Set("X-Test-Role", "staff")
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected staff 403, got %d: %s", rec.Code, rec.Body.String())
	}
	_ = staff

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/v1/reports/reconcile/batch", bytes.NewBufferString(body))
	req.Header.Set("X-Test-Role", "admin")
	req.Header.Set("Content-Type", "application/json")
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected admin 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var got reconcile.BatchReconcileResult
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("invalid json response: %v", err)
	}
	if got.Matched != 1 || len(got.Mismatches) != 1 || got.Mismatches[0].Diff != "100" || got.Balanced {
		t.Fatalf("unexpected batch reconcile result: %+v", got)
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/v1/reports/reconcile/batch", bytes.NewBufferString(`{"left":[{"ref_id":"INV-1","amount":"not-a-num"}]}`))
	req.Header.Set("X-Test-Role", "admin")
	req.Header.Set("Content-Type", "application/json")
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 for invalid amount, got %d", rec.Code)
	}

	res, err := reconcile.ReconcileBatch(
		[]reconcile.BatchEntry{{RefID: "HD-01", Amount: "1000000.50"}, {RefID: "HD-01", Amount: "500000.50"}, {RefID: "HD-02", Amount: "2000000"}},
		[]reconcile.BatchEntry{{RefID: "HD-01", Amount: "1500001"}, {RefID: "HD-02", Amount: "1950000"}},
		"0",
	)
	if err != nil || res.Matched != 1 || len(res.Mismatches) != 1 || res.Mismatches[0].Diff != "50000" {
		t.Fatalf("exact *big.Rat batch reconciliation failed: res=%+v err=%v", res, err)
	}
}
