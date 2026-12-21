package pipeline

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/core/policy"
	"github.com/luannt2002/eais/core/tenant"
	"github.com/luannt2002/eais/data/entityresolution"
	"github.com/luannt2002/eais/data/normalization"
	"github.com/luannt2002/eais/data/sourceoftruth"
	"github.com/luannt2002/eais/intelligence/intent"
	"github.com/luannt2002/eais/intelligence/models"
	"github.com/luannt2002/eais/observability/traces"
	"github.com/luannt2002/eais/reliability/guard"
)

const MaxTextRunes = 2000

const knowledgeK = 3

func (a *Ask) contextK() int {
	if k := a.RT.Meta.KnowledgeK; k > 0 {
		return k
	}
	return knowledgeK
}

const howLongTie = 0.75

type KnowledgeRetriever interface {
	Retrieve(ctx context.Context, pr contracts.Principal, query string, k int) ([]contracts.Evidence, error)
}

type IntentFallback interface {
	Intent() string
	Fallback(ctx context.Context, pr contracts.Principal, in contracts.NormalizedInput, cls intent.Result) (use bool, conf float64, why string, err error)
}

type StructuredQueryExecutor interface {
	TryStructuredQuery(ctx context.Context, pr contracts.Principal, sessionID, question string) (handled bool, answer string, err error)
}

type Deps struct {
	Directory       entityresolution.Directory
	Facts           sourceoftruth.Store
	Knowledge       KnowledgeRetriever
	Model           models.Gateway
	Vision          VisionExtractor
	FileExtractor   FileAttachmentExtractor
	Audio           AudioTranscriber
	ToolExecutor    ToolExecutor
	StructuredQuery StructuredQueryExecutor
	IntentFallback  IntentFallback
	Rewriter        QueryRewriter
	History         ConversationHistory
	DLP             *guard.DLPGuard
	Brief           BriefObserver
	LeakBaseline    *guard.LeakBaseline
	DataVersion     string
	Now             func() time.Time
}

type Ask struct {
	RT                *tenant.Runtime
	Deps              Deps
	DocsOnly           bool
	LeadHandoffEnabled bool
	GroundedFallback   bool
	BriefHistoryTurns int
	noWhy             bool
	beforeDecision    func(resp *contracts.AskResponse)
	afterDecision     func(d *traces.Decision)
}

type Outcome struct {
	Response contracts.AskResponse
	Plan     contracts.RoutePlan

	Decision traces.Decision
	Spans    []traces.Span
	TotalMs  int64

	UnaccountedMs int64
}

func (a *Ask) Handle(ctx context.Context, pr contracts.Principal, req contracts.AskRequest) (Outcome, error) {
	tr := traces.New(nil)
	now := a.now()
	var why traces.Why

	if err := validateRequest(req); err != nil {
		return Outcome{}, err
	}

	if err := pr.Validate(); err != nil {
		return Outcome{}, err
	}
	if string(pr.TenantID) != a.RT.Meta.Tenant {
		return Outcome{}, contracts.Errorf(contracts.FaultPolicy, "principal không thuộc tenant của runtime")
	}

	ctx = contracts.WithTenant(ctx, pr.TenantID)
	if pr.WorkspaceID != "" {
		ctx = contracts.WithWorkspace(ctx, pr.WorkspaceID)
	}
	ctx = context.WithValue(ctx, askedKey{}, req.Text)
	ctx = context.WithValue(ctx, conversationKey{}, req.ConversationID)
	var led *draftLedger
	if !a.noWhy {
		ctx, led = withLedger(ctx)
	}

	fl := traces.FlowLoggerFrom(ctx)
	traceID := traces.TraceIDFrom(ctx)
	if traceID == "" {
		traceID = uuid.NewString()
	}
	if out, hit := a.checkPreLLMGuards(pr, req.Text, traceID, tr, now); hit {
		return out, nil
	}
	mediaPrep, earlyMedia, err := a.prepareMedia(ctx, pr, req, traceID, tr, fl, now)
	if err != nil {
		return Outcome{}, err
	}
	if earlyMedia != nil {
		return *earlyMedia, nil
	}
	effectiveText := mediaPrep.effectiveText
	if fl.Enabled() {
		fl.StageStart(traceID, "S0_NORMALIZE", map[string]any{"tenant": pr.TenantID, "principal_id": pr.ID, "text": a.scrubText(effectiveText), "attachments": len(req.Attachments)})
	}
	if v, blocked := a.checkPromptExtraction(effectiveText); blocked {
		resp := contracts.AskResponse{Answer: a.render("out_of_scope", nil), Outcome: contracts.OutcomeOutOfScope, Route: contracts.RouteReject,
			Observations: mediaPrep.observations, Verdict: contracts.Verdict{Pass: false, Violations: []contracts.Violation{v}, Action: contracts.ActionFallback},
			PackVersion: a.RT.PackVersion, TraceID: traceID}
		d := a.decision(pr, now, a.scrubText(req.Text), contracts.NormalizedInput{Raw: a.scrubText(effectiveText)}, contracts.Resolution{}, contracts.Intent{}, resp)
		return Outcome{Response: resp, Decision: d, Spans: tr.Spans(), TotalMs: tr.TotalMs()}, nil
	}
	ctx, briefObs := a.observeBrief(ctx, pr, effectiveText, now)
	if briefObs.Question != nil {
		return a.briefConflictOutcome(pr, req.Text, traceID, tr, now, briefObs), nil
	}
	in, _ := traces.Measure(tr, "normalize", func() (contracts.NormalizedInput, error) {
		return a.RT.Normalizer.Normalize(effectiveText, normalization.Options{Now: now}), nil
	})
	if fl.Enabled() {
		fl.StageEnd(traceID, "S0_NORMALIZE", tr.TotalMs(), map[string]any{"spans": len(in.Spans)})
	}

	res, err := traces.Measure(tr, "resolve", func() (contracts.Resolution, error) {
		return entityresolution.Resolve(ctx, a.Deps.Directory, in)
	})
	if err != nil {
		return Outcome{}, err
	}

	in, res, cls, rw, err := a.classifyAndRewrite(ctx, tr, now, pr, req.ConversationID, in, res)
	if err != nil {
		return Outcome{}, err
	}

	plan, err := a.routeWithLineage(ctx, tr, pr, cls, in, res, fl, traceID)
	if err != nil {
		return Outcome{}, err
	}
	routed := plan

	cc := a.applyClaimChecks(&plan, in, res, cls, now)
	a.applyDocsOnlyFallback(&plan)
	if len(mediaPrep.observations) > 0 && a.Deps.Knowledge != nil && plan.Route == contracts.RouteReject && plan.Outcome == contracts.OutcomeOutOfScope {
		plan.Route = contracts.RouteRAG
		plan.Outcome = contracts.OutcomeResolved
		plan.Template = "knowledge_answer"
	}

	reader := a.RT.Policy.Holding(pr, policy.CapMetricsRead)
	var ci clarifyInfo
	vars := map[string]string{"reason": plan.Reason}

	if a.Deps.StructuredQuery != nil && plan.Route == contracts.RouteReject && plan.Outcome == contracts.OutcomeOutOfScope {
		if handled, ans, serr := a.Deps.StructuredQuery.TryStructuredQuery(ctx, pr, req.ConversationID, effectiveText); serr != nil {
			return Outcome{}, serr
		} else if handled {
			checked := guard.InspectToolOutput(ans, a.Deps.DLP)
			if checked.Blocked {
				plan.Route = contracts.RouteReject
				plan.Outcome = contracts.OutcomeOutOfScope
			} else {
				plan.Route = contracts.RouteTool
				plan.Outcome = contracts.OutcomeResolved
				resp := contracts.AskResponse{
					Answer: checked.Clean, Outcome: contracts.OutcomeResolved, Route: contracts.RouteTool,
					Intent: plan.Intent.Name, Observations: mediaPrep.observations,
					Verdict:     contracts.Verdict{Pass: true, Action: contracts.ActionAccept},
					PackVersion: a.RT.PackVersion, TraceID: traceID,
				}
				return a.finalizeOutcome(ctx, tr, now, pr, reader, req, in, res, cls, routed, plan, resp, mediaPrep, ci, why, led, fl, traceID), nil
			}
		}
	}

	resp := contracts.AskResponse{
		Route: plan.Route, Outcome: plan.Outcome, Intent: plan.Intent.Name, Observations: mediaPrep.observations, PackVersion: a.RT.PackVersion, TraceID: traceID,
	}

	execCtx := &routeExecContext{
		tr: tr, now: now, pr: pr, reader: reader,
		in: in, cls: cls, rw: rw, names: cc.names, notes: cc.notes,
		rival: cc.rival, doubt: cc.doubt, group: cc.group,
		plan: &plan, resp: &resp, vars: vars, why: &why, ci: &ci,
	}
	handler, ok := routeExecutors[plan.Route]
	if !ok {
		return Outcome{}, contracts.Errorf(contracts.FaultCode, fmt.Sprintf("route %s chưa có capability trong luồng hỏi", plan.Route))
	}
	if err := handler(a, ctx, execCtx); err != nil {
		return Outcome{}, err
	}

	return a.finalizeOutcome(ctx, tr, now, pr, reader, req, in, res, cls, routed, plan, resp, mediaPrep, ci, why, led, fl, traceID), nil
}
