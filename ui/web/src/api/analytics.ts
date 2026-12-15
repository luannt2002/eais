import { authHeaders, buildUrl, type ClientConfig, parseResponse } from './http'

export interface BotOverviewRow {
  tenant_id: string
  workspace_id: string
  total_requests: number
  resolved_count: number
  blocked_count: number
  system_fail_count: number
  success_rate_pct: number
  avg_latency_ms: number
  p95_latency_ms: number
  input_tokens: number
  output_tokens: number
  cache_read_tokens: number
  estimated_cost_usd: number
  estimated_cost_vnd?: number
  doc_count: number
  vector_count: number
  last_activity_at?: string
}

export interface WorkspaceOverviewRow {
  workspace_id: string
  bot_count: number
  total_requests: number
  resolved_count: number
  blocked_count: number
  total_tokens: number
  estimated_cost_usd: number
}

export interface AnalyticsOverviewResp {
  days: number
  total_workspaces: number
  total_bots: number
  total_requests: number
  total_tokens: number
  estimated_cost_usd: number
  estimated_cost_vnd?: number
  workspaces: WorkspaceOverviewRow[]
  bots: BotOverviewRow[]
}

export interface StageLatencyBreakdown {
  normalize_avg_ms: number
  intent_avg_ms: number
  retrieve_avg_ms: number
  generate_avg_ms: number
  validate_avg_ms: number
  total_avg_ms: number
  total_p95_ms: number
}

export interface BotRequestRow {
  trace_id: string
  asked_at: string
  principal_id: string
  question: string
  intent: string
  route: string
  outcome: string
  verdict: string
  total_ms: number
  retrieve_ms: number
  generate_ms: number
  validate_ms: number
  model: string
  input_tokens: number
  output_tokens: number
  cache_read_tokens: number
  estimated_cost_usd: number
}

export interface BotDetailAnalyticsResp {
  tenant_id: string
  days: number
  summary: BotOverviewRow
  latency_breakdown: StageLatencyBreakdown
  by_outcome: Record<string, number>
  by_route: Record<string, number>
  principals: string[]
  requests: BotRequestRow[]
}

export async function getAnalyticsOverview(
  cfg: ClientConfig,
  days = 30,
): Promise<AnalyticsOverviewResp> {
  const res = await fetch(buildUrl(cfg.baseUrl, `/v1/analytics/overview?days=${days}`), {
    headers: authHeaders(cfg),
  })
  return parseResponse<AnalyticsOverviewResp>(res)
}

export interface HourlyBucket {
  hour: number
  start: string
  end: string
  total: number
  resolved: number
  blocked: number
  system_fail: number
  avg_latency_ms: number
  p95_latency_ms: number
}

export interface BotHourlyTimelineResp {
  tenant_id: string
  date: string
  timezone: string
  total_requests: number
  resolved_count: number
  blocked_count: number
  system_fail_count: number
  buckets: HourlyBucket[]
  by_fault: Record<string, number>
}

export interface KnowledgeGapRow {
  question: string
  outcome: string
  block_layer: string
  hit_count: number
  unreviewed_count: number
  last_seen_at: string
  latest_trace_id: string
}

export interface KnowledgeGapsResp {
  tenant_id: string
  days: number
  gaps: KnowledgeGapRow[]
}

export interface QuotaStatusResp {
  tenant_id: string
  period: string
  used: number
  blocked: number
  monthly_quota: number
  overage_price: number
  wallet_balance: number
  updated_at?: string
}

export async function getBotDetailAnalytics(
  cfg: ClientConfig,
  params: {
    days?: number
    from?: string
    to?: string
    outcome?: string
    route?: string
    principal?: string
    q?: string
    limit?: number
  },
): Promise<BotDetailAnalyticsResp> {
  const qs = new URLSearchParams()
  if (params.days) qs.set('days', String(params.days))
  if (params.from) qs.set('from', params.from)
  if (params.to) qs.set('to', params.to)
  if (params.outcome) qs.set('outcome', params.outcome)
  if (params.route) qs.set('route', params.route)
  if (params.principal) qs.set('principal', params.principal)
  if (params.q) qs.set('q', params.q)
  if (params.limit) qs.set('limit', String(params.limit))
  const res = await fetch(buildUrl(cfg.baseUrl, `/v1/analytics/bot?${qs.toString()}`), {
    headers: authHeaders(cfg),
  })
  return parseResponse<BotDetailAnalyticsResp>(res)
}

export async function getBotHourlyTimeline(
  cfg: ClientConfig,
  date: string,
  tz: string,
): Promise<BotHourlyTimelineResp> {
  const qs = new URLSearchParams()
  if (date) qs.set('date', date)
  if (tz) qs.set('tz', tz)
  const res = await fetch(buildUrl(cfg.baseUrl, `/v1/analytics/bot/timeline?${qs.toString()}`), {
    headers: authHeaders(cfg),
  })
  return parseResponse<BotHourlyTimelineResp>(res)
}

export async function getBotKnowledgeGaps(
  cfg: ClientConfig,
  days = 30,
  limit = 15,
): Promise<KnowledgeGapsResp> {
  const qs = new URLSearchParams({ days: String(days), limit: String(limit) })
  const res = await fetch(buildUrl(cfg.baseUrl, `/v1/analytics/bot/gaps?${qs.toString()}`), {
    headers: authHeaders(cfg),
  })
  return parseResponse<KnowledgeGapsResp>(res)
}

export async function getTenantQuota(
  cfg: ClientConfig,
  period?: string,
): Promise<QuotaStatusResp> {
  const qs = period ? `?period=${encodeURIComponent(period)}` : ''
  const res = await fetch(buildUrl(cfg.baseUrl, `/v1/analytics/quota${qs}`), {
    headers: authHeaders(cfg),
  })
  return parseResponse<QuotaStatusResp>(res)
}
