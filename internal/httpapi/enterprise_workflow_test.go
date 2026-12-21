package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/core/policy"
	"github.com/luannt2002/eais/core/tenant/meta"
	"github.com/luannt2002/eais/internal/packloader"
	"github.com/luannt2002/eais/internal/runtime"
	"github.com/luannt2002/eais/plugins/reconcile"
)

func TestBatchReconcileHTTPAdapter(t *testing.T) {
	var pol policy.Policy
	pol.SetRole("admin", policy.RoleDef{Capabilities: []string{"knowledge.read", "metrics.read"}, Scope: "all"})
	pol.SetRole("staff", policy.RoleDef{Capabilities: []string{"knowledge.read"}, Scope: "own"})

	rt := &packloader.Runtime{Policy: pol, Meta: meta.Meta{Tenant: "t1"}}
	s := &server{runtimeState: runtimeState{app: &runtime.App{RT: rt}}}

	admin := contracts.Principal{ID: "u-admin", TenantID: "t1", Kind: contracts.PrincipalUser, Roles: []string{"admin"}}
	staff := contracts.Principal{ID: "u-staff", TenantID: "t1", Kind: contracts.PrincipalUser, Roles: []string{"staff"}}

	body := `{"left":[{"ref_id":"INV-1","amount":"1000"},{"ref_id":"INV-2","amount":"2500"}],"right":[{"ref_id":"INV-1","amount":"1000"},{"ref_id":"INV-2","amount":"2400"}],"tolerance":"0","unit":"VND"}`

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v1/reports/reconcile/batch", bytes.NewBufferString(body))
	s.reportsReconcileBatchRun(rec, req, staff)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected staff 403, got %d: %s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/v1/reports/reconcile/batch", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	s.reportsReconcileBatchRun(rec, req, admin)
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
	req.Header.Set("Content-Type", "application/json")
	s.reportsReconcileBatchRun(rec, req, admin)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 for invalid amount, got %d", rec.Code)
	}
}
