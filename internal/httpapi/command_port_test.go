package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/core/module"
	"github.com/luannt2002/eais/observability/traces"
)

const (
	cmdPath = "/v1/commands/open_discrepancy_ticket"
	dayAgo  = "2026-10-19"
)

type cmdTestResult struct {
	TraceID       string   `json:"trace_id"`
	Status        string   `json:"status"`
	Reason        string   `json:"reason,omitempty"`
	Fault         string   `json:"fault,omitempty"`
	Retry         string   `json:"retry,omitempty"`
	Detail        string   `json:"detail,omitempty"`
	InvalidFields []string `json:"invalid_fields,omitempty"`
}

func cmdUUID(n int) string { return fmt.Sprintf("6f1c0d52-0000-4000-8000-%012d", n) }

func cmdReq(n int, key, day string) map[string]string {
	return map[string]string{"command_id": cmdUUID(n), "subject_key": key, "metric": "issue_vs_measured", "day": day}
}

func (e *env) cmd(token string, body any) reply { e.t.Helper(); return e.post(cmdPath, token, body) }

func newCmdEnv(t *testing.T) (*env, *memStore) {
	t.Helper()
	ms := newMemStore()
	return newEnv(t, ms), ms
}

func wantResult(t *testing.T, r reply, status int, st, reason, fault, retry string) cmdTestResult {
	t.Helper()
	if r.status != status {
		t.Fatalf("HTTP %d %s, want %d", r.status, r.body, status)
	}
	res := decodeAs[cmdTestResult](t, r)
	if res.Status != st || res.Reason != reason || res.Fault != fault || res.Retry != retry {
		t.Fatalf("command result = %+v, want status=%q reason=%q fault=%q retry=%q", res, st, reason, fault, retry)
	}
	return res
}

type coreStubCmdPipeline struct {
	tenant string
}

func (p coreStubCmdPipeline) Run(_ context.Context, pr contracts.Principal, req module.CommandRequest, at time.Time, packVersion, codeVersion, dataVersion string, elapsedMs int64) module.CommandExecution {
	tid := uuid.NewString()
	httpStatus := http.StatusOK
	res := cmdTestResult{TraceID: tid, Status: "DONE", Retry: "NONE"}
	outcome := "EXECUTED"
	steps := []traces.Step{
		{TraceID: tid, Stage: "C0", Name: "receive", Status: traces.StatusOK, PackVersion: packVersion, CodeVersion: codeVersion, DataVersion: dataVersion},
		{TraceID: tid, Stage: "C4", Name: "permission", Status: traces.StatusOK, PackVersion: packVersion, CodeVersion: codeVersion, DataVersion: dataVersion},
	}
	if string(pr.TenantID) != p.tenant || (len(pr.Roles) > 0 && pr.Roles[0] == "driver") {
		httpStatus = http.StatusForbidden
		res = cmdTestResult{TraceID: tid, Status: "FAILED", Reason: "PERMISSION_DENIED", Fault: "policy", Retry: "NONE", Detail: "denied"}
		outcome = "DENIED"
		steps[1] = traces.Step{TraceID: tid, Stage: "C4", Name: "permission", Status: traces.StatusDeviant, Reason: "permission denied", PackVersion: packVersion, CodeVersion: codeVersion, DataVersion: dataVersion}
	}
	rec := traces.Record{
		Decision: traces.Decision{
			TraceID:     tid,
			Tenant:      string(pr.TenantID),
			Principal:   pr.ID,
			Kind:        string(pr.Kind),
			Roles:       pr.Roles,
			Question:    "open_discrepancy_ticket " + req.SubjectKey,
			Route:       "COMMAND",
			Outcome:     outcome,
			PackVersion: packVersion,
			CodeVersion: codeVersion,
			DataVersion: dataVersion,
			Now:         at,
		},
		Steps:   steps,
		Spans:   []traces.Span{},
		TotalMs: elapsedMs,
	}
	return module.CommandExecution{HTTPStatus: httpStatus, Payload: res, TraceID: tid, Record: rec}
}

func (p coreStubCmdPipeline) Malformed(pr contracts.Principal, at time.Time, packVersion, codeVersion, dataVersion string, elapsedMs int64, badFields ...string) module.CommandExecution {
	tid := uuid.NewString()
	res := cmdTestResult{TraceID: tid, Status: "FAILED", Reason: "INVALID_REQUEST", Fault: "input", Retry: "FIX_REQUEST", Detail: "malformed", InvalidFields: badFields}
	rec := traces.Record{
		Decision: traces.Decision{
			TraceID:     tid,
			Tenant:      string(pr.TenantID),
			Principal:   pr.ID,
			Kind:        string(pr.Kind),
			Roles:       pr.Roles,
			Route:       "COMMAND",
			Outcome:     "INVALID_REQUEST",
			PackVersion: packVersion,
			CodeVersion: codeVersion,
			DataVersion: dataVersion,
			Now:         at,
		},
		Steps:   []traces.Step{{TraceID: tid, Stage: "C0", Name: "receive", Status: traces.StatusDeviant, PackVersion: packVersion, CodeVersion: codeVersion, DataVersion: dataVersion}},
		Spans:   []traces.Span{},
		TotalMs: elapsedMs,
	}
	return module.CommandExecution{HTTPStatus: http.StatusBadRequest, Payload: res, TraceID: tid, Record: rec}
}

func init() {
	module.RegisterCommandLoader(func(in module.CommandBuildInput) (module.CommandBundle, error) {
		return module.CommandBundle{
			Names: []string{"open_discrepancy_ticket"},
			Tools: map[string]module.CommandToolInfo{
				"open_discrepancy_ticket": {Name: "open_discrepancy_ticket", Capability: "tickets.create", Metrics: []string{"issue_vs_measured"}},
			},
			Pipelines: map[string]module.CommandPipeline{
				"open_discrepancy_ticket": coreStubCmdPipeline{tenant: in.Tenant},
			},
		}, nil
	})
}
