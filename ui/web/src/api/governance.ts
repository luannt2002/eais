import type {
  ApprovalRecord,
  ApprovalsListResponse,
  AuditChainResponse,
  BotCapabilities,
  DecideApprovalRequest,
  SubmitApprovalRequest,
  TenantMetricsSnapshot,
} from './types'
import { authHeaders, buildUrl, type ClientConfig, parseResponse } from './http'

export interface TenantConfigView {
  tenant_id: string
  version: number
  source: string
  bundle: {
    instructions?: string
    temperature?: number
    max_tokens?: number
    answer_model?: boolean
    dlp_profile?: string
    knowledge_fallback_min_cover?: number
    capabilities?: BotCapabilities
    pack_files?: Record<string, string>
    extra?: Record<string, unknown>
  }
}

export async function getTenantConfig(cfg: ClientConfig): Promise<TenantConfigView> {
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/config'), {
    method: 'GET',
    headers: authHeaders(cfg),
  })
  return parseResponse<TenantConfigView>(res)
}

export async function putTenantConfig(
  cfg: ClientConfig,
  bundle: TenantConfigView['bundle'],
): Promise<TenantConfigView & { changed: boolean }> {
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/config'), {
    method: 'PUT',
    headers: authHeaders(cfg, { 'Content-Type': 'application/json' }),
    body: JSON.stringify({ bundle }),
  })
  return parseResponse<TenantConfigView & { changed: boolean }>(res)
}

export async function getMetrics(cfg: ClientConfig): Promise<TenantMetricsSnapshot> {
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/metrics'), {
    headers: authHeaders(cfg),
  })
  return parseResponse<TenantMetricsSnapshot>(res)
}

export async function getApprovals(
  cfg: ClientConfig,
  status?: string,
): Promise<ApprovalsListResponse> {
  const qs = status ? `?status=${encodeURIComponent(status)}` : ''
  const res = await fetch(buildUrl(cfg.baseUrl, `/v1/approvals${qs}`), {
    headers: authHeaders(cfg),
  })
  return parseResponse<ApprovalsListResponse>(res)
}

export async function postSubmitApproval(
  cfg: ClientConfig,
  req: SubmitApprovalRequest,
): Promise<ApprovalRecord> {
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/approvals'), {
    method: 'POST',
    headers: authHeaders(cfg, { 'Content-Type': 'application/json' }),
    body: JSON.stringify(req),
  })
  return parseResponse<ApprovalRecord>(res)
}

export async function postDecideApproval(
  cfg: ClientConfig,
  id: string,
  req: DecideApprovalRequest,
): Promise<ApprovalRecord> {
  const res = await fetch(buildUrl(cfg.baseUrl, `/v1/approvals/${encodeURIComponent(id)}/decide`), {
    method: 'POST',
    headers: authHeaders(cfg, { 'Content-Type': 'application/json' }),
    body: JSON.stringify(req),
  })
  return parseResponse<ApprovalRecord>(res)
}

export async function postComplianceExport(
  cfg: ClientConfig,
): Promise<Record<string, unknown>> {
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/governance/compliance-export'), {
    method: 'POST',
    headers: authHeaders(cfg, { 'Content-Type': 'application/json' }),
    body: '{}',
  })
  return parseResponse<Record<string, unknown>>(res)
}

export async function getAuditChain(cfg: ClientConfig): Promise<AuditChainResponse> {
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/audit/chain'), {
    headers: authHeaders(cfg),
  })
  return parseResponse<AuditChainResponse>(res)
}

export interface ConfigVersionItem {
  version: number
  source: string
  created_at: string
  has_pack: boolean
  prompt_size: number
}

export async function getConfigVersions(
  cfg: ClientConfig,
): Promise<{ tenant_id: string; versions: ConfigVersionItem[] }> {
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/config/versions'), {
    headers: authHeaders(cfg),
  })
  return parseResponse<{ tenant_id: string; versions: ConfigVersionItem[] }>(res)
}

export async function postRollbackConfigVersion(
  cfg: ClientConfig,
  version: number,
): Promise<{ tenant_id: string; version: number; source: string; bundle: Record<string, unknown> }> {
  const res = await fetch(buildUrl(cfg.baseUrl, `/v1/config/versions/${version}/rollback`), {
    method: 'POST',
    headers: authHeaders(cfg),
  })
  return parseResponse<{ tenant_id: string; version: number; source: string; bundle: Record<string, unknown> }>(res)
}

export interface FlaggedDecisionRow {
  trace_id: string
  asked_at: string
  principal_id: string
  question: string
  outcome: string
  route: string
  verdict: string
}

export interface RiskAuditSummaryResponse {
  days: number
  current_total: number
  current_flagged: number
  current_flag_rate: number
  current_principals_flagged: number
  prev_total: number
  prev_flagged: number
  prev_flag_rate: number
  delta_flag_rate: number
  by_category: Record<string, number>
  recent_flagged: FlaggedDecisionRow[]
}

export async function getRiskAuditSummary(
  cfg: ClientConfig,
  days = 7,
): Promise<RiskAuditSummaryResponse> {
  const res = await fetch(buildUrl(cfg.baseUrl, `/v1/audit/risk-summary?days=${days}`), {
    headers: authHeaders(cfg),
  })
  return parseResponse<RiskAuditSummaryResponse>(res)
}

export interface ConfigDraftResponse {
  has_draft: boolean
  live_version?: number
  draft_stale?: boolean
  diff_count?: number
  draft?: {
    tenant_id: string
    base_version: number
    bundle: Record<string, unknown>
    updated_at: string
  }
}

export interface ConfigDiffItem {
  field: string
  before: unknown
  after: unknown
}

export interface ConfigDiffResponse {
  tenant_id: string
  from: string
  to: string
  diff_count: number
  diffs: ConfigDiffItem[]
}

export interface ConfigLintFinding {
  code: string
  severity: 'error' | 'warning'
  field: string
  line?: number
  masked?: string
  message: string
}

export interface ConfigLintResponse {
  valid: boolean
  has_errors: boolean
  findings: ConfigLintFinding[]
}

export async function getConfigDraft(cfg: ClientConfig): Promise<ConfigDraftResponse> {
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/config/draft'), { headers: authHeaders(cfg) })
  return parseResponse<ConfigDraftResponse>(res)
}

export async function getConfigDiff(
  cfg: ClientConfig,
  from = 'live',
  to = 'draft',
): Promise<ConfigDiffResponse> {
  const params = new URLSearchParams({ from, to })
  const res = await fetch(buildUrl(cfg.baseUrl, `/v1/config/diff?${params.toString()}`), {
    headers: authHeaders(cfg),
  })
  return parseResponse<ConfigDiffResponse>(res)
}

export async function postConfigLint(
  cfg: ClientConfig,
  bundle: Record<string, unknown>,
): Promise<ConfigLintResponse> {
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/config/lint'), {
    method: 'POST',
    headers: authHeaders(cfg, { 'Content-Type': 'application/json' }),
    body: JSON.stringify({ bundle }),
  })
  return parseResponse<ConfigLintResponse>(res)
}

export async function putConfigDraft(
  cfg: ClientConfig,
  bundle: Record<string, unknown>,
): Promise<{ tenant_id: string; base_version: number }> {
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/config/draft'), {
    method: 'PUT',
    headers: authHeaders(cfg, { 'Content-Type': 'application/json' }),
    body: JSON.stringify({ bundle }),
  })
  return parseResponse<{ tenant_id: string; base_version: number }>(res)
}

export async function deleteConfigDraft(cfg: ClientConfig): Promise<{ discarded: boolean }> {
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/config/draft'), {
    method: 'DELETE',
    headers: authHeaders(cfg),
  })
  return parseResponse<{ discarded: boolean }>(res)
}

export async function postPublishConfigDraft(
  cfg: ClientConfig,
): Promise<{ tenant_id: string; version: number; source: string }> {
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/config/publish'), {
    method: 'POST',
    headers: authHeaders(cfg),
  })
  return parseResponse<{ tenant_id: string; version: number; source: string }>(res)
}

export interface ConsentRecord {
  id: string
  tenant_id: string
  subject: string
  purpose: string
  granted: boolean
  note?: string
  recorded_by?: string
  recorded_at: string
}

export async function getConsents(
  cfg: ClientConfig,
): Promise<{ tenant_id: string; consents: ConsentRecord[] }> {
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/audit/consents'), { headers: authHeaders(cfg) })
  return parseResponse<{ tenant_id: string; consents: ConsentRecord[] }>(res)
}

export async function postRecordConsent(
  cfg: ClientConfig,
  req: { subject: string; purpose: string; granted: boolean; note?: string },
): Promise<ConsentRecord> {
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/audit/consents'), {
    method: 'POST',
    headers: authHeaders(cfg, { 'Content-Type': 'application/json' }),
    body: JSON.stringify(req),
  })
  return parseResponse<ConsentRecord>(res)
}

export async function getCommands(
  cfg: ClientConfig,
): Promise<{ tenant_id: string; commands: string[] }> {
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/commands'), { headers: authHeaders(cfg) })
  return parseResponse<{ tenant_id: string; commands: string[] }>(res)
}

export interface CommandRequestPayload {
  command_id: string
  subject_key: string
  metric: string
  day: string
}

export async function postCommand(
  cfg: ClientConfig,
  name: string,
  req: CommandRequestPayload,
): Promise<Record<string, unknown>> {
  const res = await fetch(buildUrl(cfg.baseUrl, `/v1/commands/${encodeURIComponent(name)}`), {
    method: 'POST',
    headers: authHeaders(cfg, { 'Content-Type': 'application/json' }),
    body: JSON.stringify(req),
  })
  return parseResponse<Record<string, unknown>>(res)
}

export interface BlockEvent {
  trace_id: string
  tenant_id: string
  timestamp: string
  question: string
  outcome: string
  route: string
  block_layer: string
  heuristic: 'LIKELY_TRUE_BLOCK' | 'SUSPECTED_FALSE_BLOCK' | 'NEEDS_REVIEW'
  heuristic_reason: string
  pre_llm_summary?: string
  verdict: 'UNREVIEWED' | 'TRUE_BLOCK' | 'FALSE_BLOCK'
  note?: string
  reviewed_by?: string
  reviewed_at?: string
}

export interface BlockMonitorSnapshot {
  tenant_id: string
  total_blocks: number
  true_blocks: number
  false_blocks: number
  unreviewed: number
  suspected_false_blocks: number
  false_block_rate_pct: number
  by_layer: Record<string, number>
  events: BlockEvent[]
}

export async function getBlockMonitor(
  cfg: ClientConfig,
  filter = 'all',
  limit = 100,
): Promise<BlockMonitorSnapshot> {
  const qs = new URLSearchParams({ filter, limit: String(limit) }).toString()
  const res = await fetch(buildUrl(cfg.baseUrl, `/v1/audit/blocks?${qs}`), {
    headers: authHeaders(cfg),
  })
  return parseResponse<BlockMonitorSnapshot>(res)
}

export async function postBlockVerdict(
  cfg: ClientConfig,
  traceId: string,
  req: { verdict: 'TRUE_BLOCK' | 'FALSE_BLOCK' | 'UNREVIEWED'; note?: string },
): Promise<BlockEvent> {
  const res = await fetch(
    buildUrl(cfg.baseUrl, `/v1/audit/blocks/${encodeURIComponent(traceId)}/verdict`),
    {
      method: 'POST',
      headers: authHeaders(cfg, { 'Content-Type': 'application/json' }),
      body: JSON.stringify(req),
    },
  )
  return parseResponse<BlockEvent>(res)
}

export interface WorkflowRunItem {
  run_id: string
  tenant_id: string
  graph_id: string
  status: string
  approval_id?: string
  error_text?: string
  created_at: string
  updated_at: string
}

export interface ModelPricingItem {
  model_id: string
  input_per_1m_usd: number
  output_per_1m_usd: number
  cache_read_per_1m_usd: number
  fx_vnd_usd: number
  updated_at?: string
}

export async function getWorkflowRuns(
  cfg: ClientConfig,
): Promise<{ tenant_id: string; count: number; items: WorkflowRunItem[] }> {
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/workflows/runs'), { headers: authHeaders(cfg) })
  return parseResponse<{ tenant_id: string; count: number; items: WorkflowRunItem[] }>(res)
}

export async function getModelPricing(
  cfg: ClientConfig,
): Promise<{ count: number; items: ModelPricingItem[] }> {
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/governance/pricing'), { headers: authHeaders(cfg) })
  return parseResponse<{ count: number; items: ModelPricingItem[] }>(res)
}

export async function putModelPricing(
  cfg: ClientConfig,
  item: Omit<ModelPricingItem, 'updated_at'>,
): Promise<ModelPricingItem> {
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/governance/pricing'), {
    method: 'PUT',
    headers: authHeaders(cfg, { 'Content-Type': 'application/json' }),
    body: JSON.stringify(item),
  })
  return parseResponse<ModelPricingItem>(res)
}
