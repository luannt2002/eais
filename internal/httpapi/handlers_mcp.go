package httpapi

import (
	"context"
	"github.com/luannt2002/eais/internal/runtime"
	"io"
	"net/http"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/execution/mcp"
	"github.com/luannt2002/eais/execution/pipeline"
	"github.com/luannt2002/eais/observability/traces"
)

const maxMCPBodyBytes = 1 << 20

type guardedMCPRetriever struct {
	app *runtime.App
}

func (g guardedMCPRetriever) Retrieve(ctx context.Context, pr contracts.Principal, query string, k int) ([]contracts.Evidence, error) {
	if err := pr.Validate(); err != nil {
		return nil, err
	}
	if string(pr.TenantID) != g.app.TenantID() {
		return nil, contracts.Errorf(contracts.FaultPolicy, "principal không thuộc tenant của máy chủ")
	}
	capName := ""
	if g.app.RT.KnowledgeFallback != "" {
		if def, ok := g.app.RT.Intents.Def(g.app.RT.KnowledgeFallback); ok {
			capName = def.Capability
		}
	}
	if capName != "" && !g.app.RT.Policy.Allows(pr, capName) {
		if fl := traces.FlowLoggerFrom(ctx); fl.Enabled() {
			fl.Decision(traces.TraceIDFrom(ctx), "MCP_GUARD", "deny", "missing capability", map[string]any{"capability": capName, "principal_id": pr.ID})
		}
		return nil, contracts.Errorf(contracts.FaultPolicy, "không đủ quyền truy xuất tri thức qua MCP")
	}
	if g.app.DLP != nil {
		query, _ = g.app.DLP.Scrub(query)
	}
	held := g.app.RT.Policy.Holding(pr, capName)
	kq, _ := contracts.KnowledgeQueryFrom(ctx)
	kq.InScope = g.app.RT.Policy.InScope
	kq.EpochSignature = g.app.RT.PackVersion
	kctx := contracts.WithKnowledgeQuery(ctx, kq)
	ev, err := g.app.Store.Retrieve(kctx, held, query, k)
	if err != nil {
		return nil, err
	}
	if g.app.DLP != nil {
		for i := range ev {
			ev[i].Text, _ = g.app.DLP.Scrub(ev[i].Text)
		}
	}
	return ev, nil
}

func (s *server) mcpPost(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	deadline(w, 2*s.askTimeout)
	ctx, cancel := context.WithTimeout(r.Context(), s.askTimeout)
	defer cancel()

	body, err := io.ReadAll(io.LimitReader(r.Body, maxMCPBodyBytes+1))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "không đọc được thân yêu cầu MCP", Fault: contracts.FaultInput})
		return
	}
	if len(body) > maxMCPBodyBytes {
		writeJSON(w, http.StatusRequestEntityTooLarge, errBody{Error: "thân yêu cầu MCP quá lớn", Fault: contracts.FaultInput})
		return
	}

	targetApp, ok := s.appFor(pr)
	if !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant không thuộc danh mục máy chủ hỗ trợ", Fault: contracts.FaultPolicy})
		return
	}
	adapter := mcp.NewAdapter(guardedMCPRetriever{app: targetApp}, func(c context.Context, p contracts.Principal, req contracts.AskRequest) (pipeline.Outcome, error) {
		return s.executeAndPersistMCPAsk(c, r.Context(), p, req)
	})
	respBytes, hasResp := adapter.HandleJSONRPC(ctx, pr, body)
	if !hasResp {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(respBytes)
}

func (s *server) executeAndPersistMCPAsk(ctx, reqCtx context.Context, pr contracts.Principal, req contracts.AskRequest) (pipeline.Outcome, error) {
	start := time.Now()
	tenantKey := string(pr.TenantID)
	targetApp, ok := s.appFor(pr)
	if !ok {
		return pipeline.Outcome{}, contracts.Errorf(contracts.FaultPolicy, "tenant không thuộc danh mục máy chủ hỗ trợ")
	}
	dv, err := targetApp.LoadedVersion(ctx, pr.TenantID)
	if err != nil {
		s.metrics.Record(tenantKey, "ERROR", time.Since(start), true)
		return pipeline.Outcome{}, err
	}
	ctx, acc := runtime.WithUsage(ctx)
	out, err := s.handle(ctx, pr, req, dv)
	if err != nil {
		s.metrics.Record(tenantKey, "ERROR", time.Since(start), true)
		return pipeline.Outcome{}, err
	}
	out.Decision.CodeVersion = runtime.BuildRevision()
	rec := traces.NewRecord(traces.Turn{
		Decision:      out.Decision,
		Spans:         out.Spans,
		TotalMs:       out.TotalMs,
		UnaccountedMs: out.UnaccountedMs,
		Plan:          out.Plan,
		Response:      out.Response,
	})
	if err := s.persist(reqCtx, pr, rec, acc); err != nil {
		s.metrics.Record(tenantKey, "PERSIST_ERROR", time.Since(start), true)
		return pipeline.Outcome{}, contracts.Errorf(contracts.FaultOf(err), "không lưu được vết của lượt MCP này nên không giao câu trả lời")
	}
	s.metrics.Record(tenantKey, string(out.Response.Outcome), time.Since(start), out.Response.Outcome == contracts.OutcomeSystemFailure)
	return out, nil
}
