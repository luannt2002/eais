package pipeline

import (
	"context"
	"strings"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/observability/traces"
	"github.com/luannt2002/eais/reliability/validation"
)

type ToolExecutor interface {
	ExecuteTool(ctx context.Context, pr contracts.Principal, plan contracts.RoutePlan, in contracts.NormalizedInput) (contracts.Draft, []contracts.GeneratedArtifact, error)
}

func (a *Ask) execTool(ctx context.Context, rc *routeExecContext) error {
	if a.Deps.ToolExecutor == nil {
		rc.resp.Outcome = contracts.OutcomeSystemFailure
		rc.resp.Answer = "Hệ thống chưa cấu hình bộ thực thi công cụ cho tuyến TOOL."
		rc.resp.Verdict = contracts.Verdict{
			Pass:   false,
			Action: contracts.ActionFallback,
			Violations: []contracts.Violation{{
				Validator: "tool_executor",
				Code:      "TOOL_EXECUTOR_UNAVAILABLE",
				Severity:  contracts.SeverityS1,
				Detail:    "ToolExecutor is not wired in pipeline.Deps",
			}},
		}
		rc.why.Execute.Reject("tuyến TOOL chưa có ToolExecutor được gắn")
		return nil
	}
	type toolOut struct {
		draft     contracts.Draft
		artifacts []contracts.GeneratedArtifact
	}
	res, err := traces.Measure(rc.tr, "execute", func() (toolOut, error) {
		d, arts, err := a.Deps.ToolExecutor.ExecuteTool(ctx, rc.pr, *rc.plan, rc.in)
		return toolOut{draft: d, artifacts: arts}, err
	})
	if err != nil {
		return err
	}
	caps := a.effectiveCapabilities()
	for _, art := range res.artifacts {
		if !caps.AllowsOutput(art.Kind) {
			rc.resp.Outcome = contracts.OutcomePermissionDenied
			rc.resp.Answer = "Bot hiện không được bật quyền xuất loại tệp/media này."
			rc.resp.Verdict = contracts.Verdict{
				Pass:   false,
				Action: contracts.ActionFallback,
				Violations: []contracts.Violation{{
					Validator: "media_gate",
					Code:      "OUTPUT_CAPABILITY_DISABLED",
					Severity:  contracts.SeverityS1,
					Detail:    "artifact output kind disabled by bot capabilities",
				}},
			}
			rc.why.Execute.Reject("chặn artifact đầu ra loại %q do bot không bật quyền", art.Kind)
			return nil
		}
	}
	checked := validation.InspectToolOutput(strings.TrimSpace(res.draft.Text), a.Deps.DLP)
	if checked.Blocked {
		rc.resp.Outcome = contracts.OutcomeOutOfScope
		rc.resp.Answer = a.render("out_of_scope", nil)
		rc.resp.Verdict = contracts.Verdict{
			Pass:   false,
			Action: contracts.ActionFallback,
			Violations: []contracts.Violation{{
				Validator: "tool_output_guard",
				Code:      checked.Reason,
				Severity:  contracts.SeverityS1,
				Detail:    "phản hồi từ công cụ chứa dấu hiệu prompt injection ẩn",
			}},
		}
		rc.why.Execute.Reject("chặn đầu ra công cụ do phát hiện indirect prompt injection")
		return nil
	}
	rc.resp.Answer = checked.Clean
	rc.resp.Artifacts = res.artifacts
	rc.resp.Outcome = contracts.OutcomeResolved
	rc.resp.Verdict = contracts.Verdict{Pass: true, Action: contracts.ActionAccept}
	rc.why.Execute.Reason("thực thi tuyến TOOL thành công (%d artifact)", len(res.artifacts))
	return nil
}
