package httpapi

import (
	"bytes"
	"context"
	"github.com/luannt2002/eais/internal/runtime"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/luannt2002/eais/core/auth"
	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/execution/pipeline"
	"github.com/luannt2002/eais/internal/packloader"
	"github.com/luannt2002/eais/observability/traces"
)

func TestFlowLogConfigFromEnv(t *testing.T) {
	env := func(m map[string]string) func(string) string {
		return func(k string) string { return m[k] }
	}

	off := runtime.LoadFlowLogConfig(env(nil))
	if off.Enabled || off.NewLogger(&bytes.Buffer{}).Enabled() {
		t.Fatal("default flow log config must be disabled")
	}

	on := runtime.LoadFlowLogConfig(env(map[string]string{"EAIS_FLOW_LOG": "true"}))
	if !on.Enabled || !on.NewLogger(&bytes.Buffer{}).Enabled() {
		t.Fatal("EAIS_FLOW_LOG=true must enable flow logger")
	}
}

func TestFlowLogSilenceParityAndFullTrace(t *testing.T) {
	rt, err := packloader.Load("../../internal/testkit/kb/pack")
	if err != nil {
		t.Fatalf("packloader.Load: %v", err)
	}
	pr := contracts.Principal{
		ID:       "u-staff",
		Kind:     contracts.PrincipalUser,
		TenantID: contracts.TenantID(rt.Meta.Tenant),
		Roles:    []string{"staff"},
	}
	ask := &pipeline.Ask{RT: rt}
	req := contracts.AskRequest{Text: "chính sách nghỉ phép", ConversationID: "conv-1", MessageID: "TRACE-1"}

	var silentBuf bytes.Buffer
	silentLog := (runtime.FlowLogConfig{Enabled: false}).NewLogger(&silentBuf)
	silentCtx := traces.WithTraceID(traces.WithFlowLogger(context.Background(), silentLog), "TRACE-SILENT-1")
	silentOut, err := ask.Handle(silentCtx, pr, req)
	if err != nil {
		t.Fatalf("silent ask.Handle: %v", err)
	}
	if silentBuf.Len() != 0 {
		t.Fatalf("disabled flow log must emit 0 bytes, got:\n%s", silentBuf.String())
	}

	var traceBuf bytes.Buffer
	traceLog := (runtime.FlowLogConfig{Enabled: true}).NewLogger(&traceBuf)
	traceCtx := traces.WithTraceID(traces.WithFlowLogger(context.Background(), traceLog), "TRACE-ON-1")
	traceOut, err := ask.Handle(traceCtx, pr, req)
	if err != nil {
		t.Fatalf("trace ask.Handle: %v", err)
	}

	if silentOut.Response.Outcome != traceOut.Response.Outcome || silentOut.Response.Answer != traceOut.Response.Answer {
		t.Fatalf("flow log parity broken: silent=(%s,%q) trace=(%s,%q)",
			silentOut.Response.Outcome, silentOut.Response.Answer, traceOut.Response.Outcome, traceOut.Response.Answer)
	}

	srv := &server{
		authState: authState{authenticator: auth.NewStaticAuthenticator(map[string]contracts.Principal{"secret-bearer-token-999999": pr})},
		obsState: obsState{
			log:     slog.New(slog.NewTextHandler(io.Discard, nil)),
			flowLog: traceLog,
		},
	}
	h := srv.logged(srv.authed(func(w http.ResponseWriter, r *http.Request, p contracts.Principal) {
		w.WriteHeader(http.StatusOK)
	}))
	httpReq := httptest.NewRequest(http.MethodGet, "/v1/ping", nil)
	httpReq.Header.Set("Authorization", "Bearer secret-bearer-token-999999")
	h.ServeHTTP(httptest.NewRecorder(), httpReq)

	logs := traceBuf.String()
	for _, want := range []string{"[TRACE-ON-1] [S0_NORMALIZE] START", "[TRACE-ON-1] [S0_NORMALIZE] END", "[TRACE-ON-1] [S4_ROUTER] DECISION", "[TRACE-ON-1] [S9_VALIDATE] DECISION", "[TRACE-ON-1] [S10_COMPLETE] END", "[AUTH] DECISION allow"} {
		if !strings.Contains(logs, want) {
			t.Errorf("missing %q in flow trace:\n%s", want, logs)
		}
	}
	if strings.Contains(logs, "secret-bearer-token-999999") {
		t.Fatalf("raw bearer token leaked into flow log:\n%s", logs)
	}
}

func TestServeFailClosedEnvGuards(t *testing.T) {
	t.Setenv("EAIS_SSO_JWKS_URL", "")
	t.Setenv("EAIS_SSO_ISSUER", "")
	t.Setenv("EAIS_SSO_SIGNING_KEY", "0123456789abcdef0123456789abcdef")
	var out, errBuf bytes.Buffer
	if code := Serve(context.Background(), runtime.Config{}, ServeOptions{}, &out, &errBuf); code != 2 || !strings.Contains(errBuf.String(), "EAIS_SSO_ISSUER") {
		t.Fatalf("expected fail-closed on missing EAIS_SSO_ISSUER, code=%d err=%q", code, errBuf.String())
	}

	t.Setenv("EAIS_SSO_ISSUER", "https://sso.test.local")
	t.Setenv("EAIS_SSO_SIGNING_KEY", "short-key")
	errBuf.Reset()
	if code := Serve(context.Background(), runtime.Config{Pack: "p", Data: "d"}, ServeOptions{}, &out, &errBuf); code != 2 || (!strings.Contains(errBuf.String(), "EAIS_SSO_SIGNING_KEY") && !strings.Contains(errBuf.String(), "JWT signer")) {
		t.Fatalf("expected fail-closed on <32B signing key, code=%d err=%q", code, errBuf.String())
	}

	t.Setenv("EAIS_SSO_SIGNING_KEY", "0123456789abcdef0123456789abcdef")
	t.Setenv("EAIS_PACK", "")
	t.Setenv("EAIS_DATA", "")
	t.Setenv("EAIS_PG_DSN", "")
	errBuf.Reset()
	if code := Serve(context.Background(), runtime.Config{}, ServeOptions{}, &out, &errBuf); code != 1 || !strings.Contains(errBuf.String(), "EAIS_PG_DSN") {
		t.Fatalf("expected fail-closed on missing EAIS_PG_DSN in DB-first mode, code=%d err=%q", code, errBuf.String())
	}

	t.Setenv("EAIS_HOST_GUARD", "true")
	errBuf.Reset()
	if code := Serve(context.Background(), runtime.Config{Pack: "p", Data: "d"}, ServeOptions{Addr: "0.0.0.0:8080"}, &out, &errBuf); code != 2 || !strings.Contains(errBuf.String(), "không phải loopback") {
		t.Fatalf("expected host guard fail-closed on non-loopback addr, code=%d err=%q", code, errBuf.String())
	}
}
