package httpapi

import (
	"net/http"
	"os"

	"github.com/luannt2002/eais/core/policy"
	"github.com/luannt2002/eais/internal/config"
	"github.com/luannt2002/eais/internal/httpapi/middleware"
	"github.com/luannt2002/eais/pkg/httpsec"
)

func (s *server) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /livez", s.livez)
	mux.HandleFunc("GET /readyz", s.readyz)
	mux.HandleFunc("GET /healthz", s.healthz)
	mux.HandleFunc("GET /.well-known/oauth-authorization-server", s.oauthWellKnown)

	s.registerAuthRoutes(mux)
	s.registerQueryRoutes(mux)
	s.registerDocumentRoutes(mux)
	s.registerConfigRoutes(mux)
	s.registerObservabilityRoutes(mux)
	s.registerGovernanceRoutes(mux)
	s.registerCommandRoutes(mux)
	s.registerBriefRoutes(mux)
	s.registerConfirmRoutes(mux)

	return s.logged(s.recoverPanic(httpsec.SecurityHeaders(os.Getenv("EAIS_CORS_ORIGINS"), s.guardHost(middleware.QA(middleware.QAControlsEnabled(os.Getenv), mux)))))
}

func (s *server) opsHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /livez", s.livez)
	mux.HandleFunc("GET /readyz", s.readyz)
	mux.HandleFunc("GET /healthz", s.healthz)
	mux.HandleFunc("GET /metrics", s.opsMetrics)
	return mux
}

func (s *server) registerAuthRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /v1/auth/me", s.authed(s.authMe))
	mux.HandleFunc("POST /v1/auth/session-cookie", s.authed(s.authSessionCookieSet))
	mux.HandleFunc("POST /v1/auth/logout", s.authSessionCookieClear)
	mux.HandleFunc("GET /v1/members", s.authed(s.tenantMembersList))
	mux.HandleFunc("GET /v1/workspaces", s.authed(s.workspacesList))
	mux.HandleFunc("POST /v1/workspaces", s.requireCap(policy.CapWorkspacesManage, s.workspacesUpsert))
	mux.HandleFunc("PUT /v1/workspaces/{id}", s.requireCap(policy.CapWorkspacesManage, s.workspacesUpsert))
	mux.HandleFunc("DELETE /v1/workspaces/{id}", s.requireHumanCap(policy.CapWorkspacesManage, s.workspacesDelete))
	mux.HandleFunc("GET /v1/workspaces/{id}/members", s.authed(s.workspaceMembersList))
	mux.HandleFunc("PUT /v1/workspaces/{id}/members", s.requireHumanCap(policy.CapWorkspacesManage, s.workspaceMembersUpsert))
	mux.HandleFunc("DELETE /v1/workspaces/{id}/members/{sub}", s.requireHumanCap(policy.CapWorkspacesManage, s.workspaceMembersDelete))
	mux.HandleFunc("GET /v1/workspaces/{id}/agents", s.authed(s.agentsList))
	mux.HandleFunc("POST /v1/workspaces/{id}/agents", s.requireHumanCap(policy.CapAgentsManage, s.agentsCreate))
	mux.HandleFunc("PUT /v1/workspaces/{id}/agents/{agent_id}", s.requireHumanCap(policy.CapAgentsManage, s.agentsUpdate))
	mux.HandleFunc("POST /v1/workspaces/{id}/agents/{agent_id}/draft-prompt", s.requireHumanCap(policy.CapAgentsManage, s.agentDraftPrompt))
	mux.HandleFunc("DELETE /v1/workspaces/{id}/agents/{agent_id}", s.requireHumanCap(policy.CapAgentsManage, s.agentsDelete))
	mux.HandleFunc("GET /v1/workspaces/{id}/agents/{agent_id}/keys", s.authed(s.scopedAgentKeysList))
	mux.HandleFunc("POST /v1/workspaces/{id}/agents/{agent_id}/keys", s.requireHumanCap(policy.CapAgentsManage, s.scopedAgentKeysCreate))
	mux.HandleFunc("DELETE /v1/workspaces/{id}/agents/{agent_id}/keys/{key_id}", s.requireHumanCap(policy.CapAgentsManage, s.scopedAgentKeysRevoke))
	mux.HandleFunc("GET /v1/workspaces/{id}/agents/{agent_id}/qa-feedback", s.authed(s.qaFeedbackList))
	mux.HandleFunc("POST /v1/workspaces/{id}/agents/{agent_id}/qa-feedback", s.requireHumanCap(policy.CapAgentsManage, s.qaFeedbackCreate))
	mux.HandleFunc("POST /v1/workspaces/{id}/agents/{agent_id}/qa-feedback/replay", s.requireHumanCap(policy.CapAgentsManage, s.qaFeedbackReplay))
	mux.HandleFunc("PATCH /v1/workspaces/{id}/agents/{agent_id}/qa-feedback/{feedback_id}", s.requireHumanCap(policy.CapAgentsManage, s.qaFeedbackUpdate))
	mux.HandleFunc("DELETE /v1/workspaces/{id}/agents/{agent_id}/qa-feedback/{feedback_id}", s.requireHumanCap(policy.CapAgentsManage, s.qaFeedbackDelete))
	mux.HandleFunc("GET /v1/workspaces/{id}/agents/{agent_id}/audit-rooms", s.authed(s.agentAuditRooms))
	if s.delegation != nil {
		mux.HandleFunc("POST /v1/auth/delegate", s.authed(s.authDelegate))
		mux.HandleFunc("POST /v1/auth/delegate/revoke", s.authed(s.authRevokeDelegation))
	}
	mux.HandleFunc("POST /v1/auth/sessions/revoke", s.adminOnly(s.authRevokeSubjectSessions))
	mux.HandleFunc("GET /v1/auth/keyvault/status", s.authed(s.authKeyVaultStatus))
	mux.HandleFunc("POST /v1/auth/keyvault/rotate-check", s.adminOnly(s.authKeyVaultRotateCheck))
	mux.HandleFunc("PUT /v1/members", s.requireHumanCap(policy.CapMembersManage, s.tenantMembersUpsert))
	mux.HandleFunc("DELETE /v1/members/{sub}", s.requireHumanCap(policy.CapMembersManage, s.tenantMembersDelete))
	mux.HandleFunc("GET /v1/rbac/org-units", s.authed(s.rbacOrgUnitsList))
	mux.HandleFunc("PUT /v1/rbac/org-units", s.requireCap(policy.CapRBACManage, s.rbacOrgUnitsUpsert))
	mux.HandleFunc("DELETE /v1/rbac/org-units/{id}", s.requireCap(policy.CapRBACManage, s.rbacOrgUnitsDelete))
	mux.HandleFunc("GET /v1/rbac/shares", s.authed(s.rbacSharesList))
	mux.HandleFunc("POST /v1/rbac/shares", s.requireCap(policy.CapRBACManage, s.rbacSharesUpsert))
	mux.HandleFunc("DELETE /v1/rbac/shares/{id}", s.requireCap(policy.CapRBACManage, s.rbacSharesDelete))
	mux.HandleFunc("POST /v1/rbac/explain", s.authed(s.rbacExplainRecord))
	mux.HandleFunc("GET /v1/workspaces/{id}/agents/{agent_id}/sources", s.authed(s.agentSourcesList))
	mux.HandleFunc("POST /v1/workspaces/{id}/agents/{agent_id}/sources", s.requireHumanCap(policy.CapAgentsManage, s.agentSourcesUpsert))
	mux.HandleFunc("POST /v1/workspaces/{id}/agents/{agent_id}/sources/test-db", s.requireHumanCap(policy.CapAgentsManage, s.agentSourcesTestDB))
	mux.HandleFunc("DELETE /v1/workspaces/{id}/agents/{agent_id}/sources/{source_id}", s.requireHumanCap(policy.CapAgentsManage, s.agentSourcesDelete))
	mux.HandleFunc("GET /v1/agent-keys", s.humanAdminOnly(s.agentKeysList))
	mux.HandleFunc("POST /v1/agent-keys", s.humanAdminOnly(s.agentKeysCreate))
	mux.HandleFunc("DELETE /v1/agent-keys/{id}", s.humanAdminOnly(s.agentKeysRevoke))
}

func (s *server) registerQueryRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /v1/ask", s.authed(s.limitPrincipal(s.askLimiter, s.ask)))
	mux.HandleFunc("POST /v1/ask/stream", s.authed(s.limitPrincipal(s.askLimiter, s.askStream)))
	mux.HandleFunc("GET /v1/rooms/{room_id}/context", s.authed(s.roomContextGet))
	mux.HandleFunc("DELETE /v1/rooms/{room_id}/context", s.authed(s.roomContextReset))
	mux.HandleFunc("POST /v1/rooms/{room_id}/summarize", s.authed(s.roomSummarize))
	mux.HandleFunc("POST /v1/evidence", s.authed(s.limitPrincipal(s.askLimiter, s.evidence)))
	mux.HandleFunc("POST /v1/mcp", s.authed(s.limitPrincipal(s.askLimiter, s.mcpPost)))
	if s.features.EnableEvalAPI {
		mux.HandleFunc("POST /v1/eval/grade", s.authed(s.limitPrincipal(s.askLimiter, s.evalGrade)))
		mux.HandleFunc("GET /v1/eval/readiness", s.authed(s.evalReadiness))
		mux.HandleFunc("POST /v1/eval/redteam", s.adminOnly(s.limitPrincipal(s.askLimiter, s.evalRedTeamRun)))
		mux.HandleFunc("POST /v1/eval/mcnemar", s.authed(s.evalMcNemarPost))
		mux.HandleFunc("POST /v1/eval/compare", s.adminOnly(s.limitPrincipal(s.askLimiter, s.evalComparePost)))
	}
	mux.HandleFunc("GET /v1/channels/status", s.authed(s.channelsStatusGet))
	mux.HandleFunc("GET /v1/channels/config", s.authed(s.channelsConfigGet))
	mux.HandleFunc("PUT /v1/channels/config", s.adminOnly(s.channelsConfigPut))
}

func (s *server) registerDocumentRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /v1/ingest", s.authed(s.limitPrincipal(s.askLimiter, s.ingest)))
	mux.HandleFunc("POST /v1/ingest/upload", s.authed(s.limitPrincipal(s.askLimiter, s.uploadDocument)))
	mux.HandleFunc("POST /v1/ingest/sync-url", s.adminOnly(s.ingestSyncURL))
	mux.HandleFunc("GET /v1/documents", s.authed(s.documentsList))
	mux.HandleFunc("GET /v1/documents/{id}/inspect", s.authed(s.documentInspect))
	mux.HandleFunc("DELETE /v1/documents/{id}", s.adminOnly(s.documentDelete))
	mux.HandleFunc("GET /v1/jobs/{id}", s.authed(s.jobGet))
}

func (s *server) registerConfigRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /v1/tenants", s.humanAdminOnly(s.tenantProvision))
	mux.HandleFunc("GET /v1/config", s.authed(s.tenantConfigGet))
	mux.HandleFunc("PUT /v1/config", s.adminOnly(s.tenantConfigUpdate))
	mux.HandleFunc("GET /v1/config/versions", s.authed(s.tenantConfigVersions))
	mux.HandleFunc("POST /v1/config/versions/{version}/rollback", s.adminOnly(s.tenantConfigRollback))
	mux.HandleFunc("GET /v1/config/draft", s.adminOnly(s.tenantConfigDraftGet))
	mux.HandleFunc("PUT /v1/config/draft", s.adminOnly(s.tenantConfigDraftSave))
	mux.HandleFunc("DELETE /v1/config/draft", s.adminOnly(s.tenantConfigDraftDiscard))
	mux.HandleFunc("POST /v1/config/publish", s.adminOnly(s.tenantConfigDraftPublish))
	mux.HandleFunc("GET /v1/config/diff", s.authed(s.tenantConfigDiff))
	mux.HandleFunc("POST /v1/config/lint", s.authed(s.tenantConfigLint))
	mux.HandleFunc("GET /v1/runtime/models", s.authed(s.runtimeModelsGet))
	mux.HandleFunc("GET /v1/byok/keys", s.humanAdminOnly(s.byokKeysList))
	mux.HandleFunc("POST /v1/byok/keys", s.humanAdminOnly(s.byokKeysUpsert))
	mux.HandleFunc("DELETE /v1/byok/keys/{provider}", s.humanAdminOnly(s.byokKeysDelete))
}

func (s *server) registerObservabilityRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /v1/trace/{id}", s.authed(s.traceGet))
	mux.HandleFunc("GET /v1/metrics", s.authed(s.metricsGet))
	mux.HandleFunc("GET /v1/telemetry", s.adminOnly(s.telemetryExport))
	mux.HandleFunc("GET /v1/analytics/overview", s.authed(s.analyticsOverview))
	mux.HandleFunc("GET /v1/analytics/bot", s.authed(s.analyticsBotDetail))
	mux.HandleFunc("GET /v1/analytics/bot/timeline", s.authed(s.analyticsBotTimeline))
	mux.HandleFunc("GET /v1/analytics/bot/gaps", s.authed(s.analyticsBotGaps))
	mux.HandleFunc("GET /v1/analytics/quota", s.authed(s.analyticsQuota))
}

func (s *server) registerGovernanceRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /v1/approvals", s.authed(s.approvalsSubmit))
	mux.HandleFunc("GET /v1/approvals", s.authed(s.approvalsList))
	mux.HandleFunc("POST /v1/approvals/{id}/decide", s.authed(s.approvalsDecide))
	mux.HandleFunc("GET /v1/audit/chain", s.authed(s.auditChainGet))
	mux.HandleFunc("GET /v1/audit/risk-summary", s.authed(s.auditRiskSummary))
	mux.HandleFunc("GET /v1/audit/blocks", s.authed(s.auditBlocksList))
	mux.HandleFunc("POST /v1/audit/blocks/{trace_id}/verdict", s.adminOnly(s.auditBlockVerdict))
	mux.HandleFunc("GET /v1/audit/consents", s.authed(s.consentsList))
	mux.HandleFunc("POST /v1/audit/consents", s.adminOnly(s.consentsRecord))
	mux.HandleFunc("POST /v1/governance/compliance-export", s.requireCap(policy.CapComplianceExport, s.governanceComplianceExport))
	mux.HandleFunc("GET /v1/governance/pricing", s.authed(s.governancePricingList))
	mux.HandleFunc("PUT /v1/governance/pricing", s.adminOnly(s.governancePricingUpsert))
	mux.HandleFunc("GET /v1/workflows/runs", s.adminOnly(s.workflowRunsList))
	mux.HandleFunc("POST /v1/workflows/runs", s.adminOnly(s.workflowRunsSave))
}

func (s *server) registerCommandRoutes(mux *http.ServeMux) {
	if s.features.PluginEnabled(config.PluginDiscrepancy) {
		mux.HandleFunc("GET /v1/commands", s.authed(s.commandsList))
	}
	mux.HandleFunc("GET /v1/tools/templates", s.authed(s.toolTemplatesList))
	mux.HandleFunc("POST /v1/tools/templates", s.adminOnly(s.toolTemplatesUpsert))
	mux.HandleFunc("POST /v1/tools/templates/{name}/test", s.adminOnly(s.toolTemplatesTest))
	mux.HandleFunc("DELETE /v1/tools/templates/{name}", s.adminOnly(s.toolTemplatesDelete))
	mux.HandleFunc("GET /v1/tools/bindings", s.authed(s.toolBindingsList))
	mux.HandleFunc("PUT /v1/tools/bindings", s.adminOnly(s.toolBindingsUpsert))
	mux.HandleFunc("DELETE /v1/tools/bindings/{tool_name}", s.adminOnly(s.toolBindingsDelete))
	mux.HandleFunc("POST /v1/tools/execute/{tool_name}", s.adminOnly(s.toolBindingExecute))
	mux.HandleFunc("POST /v1/tools/sql/validate", s.authed(s.toolSQLValidate))
	mux.HandleFunc("POST /v1/tools/sql/introspect", s.adminOnly(s.limitPrincipal(s.askLimiter, s.toolSQLIntrospect)))
	mux.HandleFunc("POST /v1/tools/sql/generate", s.adminOnly(s.limitPrincipal(s.askLimiter, s.toolSQLGenerate)))
	mux.HandleFunc("POST /v1/tools/sql/plan", s.authed(s.limitPrincipal(s.askLimiter, s.toolSQLPlan)))
	mux.HandleFunc("GET /v1/tools/sql/templates", s.authed(s.toolSQLTemplatesList))
	mux.HandleFunc("POST /v1/tools/sql/templates", s.adminOnly(s.toolSQLTemplatesSave))
	mux.HandleFunc("POST /v1/tools/sql/templates/{id}/run", s.authed(s.limitPrincipal(s.askLimiter, s.toolSQLTemplatesRun)))
	mux.HandleFunc("POST /v1/tools/sql/pack", s.adminOnly(s.toolSQLPackSave))
	mux.HandleFunc("GET /v1/tools/sql/connection", s.authed(s.toolSQLConnectionGet))
	mux.HandleFunc("POST /v1/tools/sql/connection", s.adminOnly(s.toolSQLConnectionSave))
	mux.HandleFunc("DELETE /v1/tools/sql/connection", s.adminOnly(s.toolSQLConnectionDelete))
	mux.HandleFunc("POST /v1/tools/sql/write-preview", s.authed(s.limitPrincipal(s.askLimiter, s.toolSQLWritePreview)))
	mux.HandleFunc("GET /v1/plugins/sheetops/profiles", s.requireCap(policy.CapSheetOpsUse, s.sheetOpsProfiles))
	mux.HandleFunc("POST /v1/plugins/sheetops/audit", s.requireCap(policy.CapSheetOpsUse, s.limitPrincipal(s.askLimiter, s.sheetOpsAudit)))
	mux.HandleFunc("POST /v1/plugins/sheetops/solve", s.requireCap(policy.CapSheetOpsUse, s.limitPrincipal(s.askLimiter, s.sheetOpsSolve)))
	mux.HandleFunc("POST /v1/plugins/sheetops/export", s.requireCap(policy.CapSheetOpsUse, s.limitPrincipal(s.askLimiter, s.sheetOpsExport)))
	mux.HandleFunc("POST /v1/plugins/sheetops/parse-lines", s.requireCap(policy.CapSheetOpsUse, s.limitPrincipal(s.askLimiter, s.sheetOpsParseLines)))
	mux.HandleFunc("POST /v1/plugins/sheetops/patch-xlsx", s.requireCap(policy.CapSheetOpsUse, s.limitPrincipal(s.askLimiter, s.sheetOpsPatchXlsx)))
	mux.HandleFunc("POST /v1/plugins/sheetops/autofix", s.requireCap(policy.CapSheetOpsUse, s.limitPrincipal(s.askLimiter, s.sheetOpsAutoFix)))
	mux.HandleFunc("POST /v1/plugins/sheetops/diff", s.requireCap(policy.CapSheetOpsUse, s.limitPrincipal(s.askLimiter, s.sheetOpsDiff)))
	mux.HandleFunc("POST /v1/plugins/sheetops/merge", s.requireCap(policy.CapSheetOpsUse, s.limitPrincipal(s.askLimiter, s.sheetOpsMerge)))
	mux.HandleFunc("POST /v1/plugins/sheetops/aggregate", s.requireCap(policy.CapSheetOpsUse, s.limitPrincipal(s.askLimiter, s.sheetOpsAggregate)))
	mux.HandleFunc("POST /v1/plugins/sheetops/compare-scenarios", s.requireCap(policy.CapSheetOpsUse, s.limitPrincipal(s.askLimiter, s.sheetOpsCompareScenarios)))
	mux.HandleFunc("GET /v1/plugins/sheetops/templates/{name}/placeholders", s.requireCap(policy.CapSheetOpsUse, s.sheetOpsTemplatePlaceholders))
	mux.HandleFunc("POST /v1/plugins/sheetops/route", s.requireCap(policy.CapSheetOpsUse, s.sheetOpsRouteIntent))
	mux.HandleFunc("POST /v1/plugins/sheetops/detect-handler", s.requireCap(policy.CapSheetOpsUse, s.sheetOpsDetectHandler))
	mux.HandleFunc("POST /v1/plugins/sheetops/assist", s.requireCap(policy.CapSheetOpsUse, s.limitPrincipal(s.askLimiter, s.sheetOpsAssist)))
	mux.HandleFunc("GET /v1/plugins/sheetops/assets/{kind}/{name}", s.requireCap(policy.CapSheetOpsUse, s.sheetOpsAssetGet))
	mux.HandleFunc("PUT /v1/plugins/sheetops/assets/{kind}/{name}", s.requireCap(policy.CapSheetOpsManage, s.sheetOpsAssetUpsert))
	mux.HandleFunc("DELETE /v1/plugins/sheetops/assets/{kind}/{name}", s.requireCap(policy.CapSheetOpsManage, s.sheetOpsAssetDelete))
	mux.HandleFunc("GET /v1/plugins/sheetops/runs", s.requireCap(policy.CapSheetOpsUse, s.sheetOpsRunsList))
	mux.HandleFunc("POST /v1/plugins/sheetops/runs", s.requireCap(policy.CapSheetOpsUse, s.sheetOpsRunRecord))
	mux.HandleFunc("GET /v1/plugins/sheetops/scenarios", s.requireCap(policy.CapSheetOpsUse, s.sheetOpsScenariosList))
	mux.HandleFunc("PUT /v1/plugins/sheetops/scenarios/{id}", s.requireCap(policy.CapSheetOpsUse, s.sheetOpsScenarioUpsert))
	mux.HandleFunc("DELETE /v1/plugins/sheetops/scenarios/{id}", s.requireCap(policy.CapSheetOpsUse, s.sheetOpsScenarioDelete))
	if s.features.PluginEnabled(config.PluginReconcile) {
		mux.HandleFunc("GET /v1/reports/records", s.authed(s.reportsRecordsList))
		mux.HandleFunc("POST /v1/reports/records/{unit_key}/decide", s.adminOnly(s.reportsRecordDecide))
		mux.HandleFunc("GET /v1/reports/tickets", s.authed(s.reportsTicketsList))
		mux.HandleFunc("POST /v1/reports/tickets/{id}/resolve", s.adminOnly(s.reportsTicketResolve))
		mux.HandleFunc("POST /v1/reports/reconcile", s.adminOnly(s.reportsReconcileRun))
		mux.HandleFunc("POST /v1/reports/reconcile/batch", s.adminOnly(s.reportsReconcileBatchRun))
	}
	if s.features.PluginEnabled(config.PluginDiscrepancy) {
		for _, name := range s.app.Tools.Names() {
			if p := s.app.Cmds[name]; p != nil {
				mux.HandleFunc("POST /v1/commands/"+name, s.authed(s.command(p)))
			}
		}
	}
}

func (s *server) registerBriefRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /v1/brief", s.authed(s.briefGet))
	mux.HandleFunc("PATCH /v1/brief", s.authed(s.briefPatch))
	mux.HandleFunc("DELETE /v1/brief", s.authed(s.briefReset))
	mux.HandleFunc("DELETE /v1/brief/{key}", s.authed(s.briefDeleteKey))
	mux.HandleFunc("POST /v1/brief/session", s.authed(s.briefNewSession))
	mux.HandleFunc("POST /v1/brief/conflicts/{key}/resolve", s.authed(s.briefResolve))
}

func (s *server) registerConfirmRoutes(mux *http.ServeMux) {
	if s.confirm == nil {
		return
	}
	mux.HandleFunc("POST /v1/confirm/issue", s.authed(s.confirmIssue))
	mux.HandleFunc("POST /v1/confirm/redeem", s.authed(s.confirmRedeem))
}
