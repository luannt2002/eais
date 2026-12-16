import { authHeaders, buildUrl, type ClientConfig, parseResponse } from './http'

export interface ToolTemplateItem {
  name: string
  kind: 'webhook' | 'http_query' | 'email' | 'mcp_tool'
  description: string
  config: Record<string, unknown>
  version: number
  bindings: number
  updated_at?: string
}

export interface ToolBindingItem {
  tool_name: string
  template_name: string
  kind: ToolTemplateItem['kind']
  enabled: boolean
  override_config: Record<string, unknown>
  updated_at?: string
}

export interface ReportRecordItem {
  unit_key: string
  channel: string
  sender_id: string
  occurred_on?: string
  entity: string
  metric: string
  value_number: string
  value_unit: string
  kind: string
  disposition: string
  reason?: string
  detail?: string
}

export interface DiscrepancyTicketItem {
  id: string
  status: string
  subject_key: string
  metric: string
  day: string
  left_metric: string
  left_value: string
  left_unit: string
  right_metric: string
  right_value: string
  right_unit: string
  diff: string
  formula: string
  created_by: string
  created_at: string
}

export interface ReadinessCheckItem {
  id: string
  label: string
  status: 'PASS' | 'WARN' | 'FAIL'
  detail: string
  metric: string
}

export interface EvalReadinessResp {
  tenant_id: string
  ready: boolean
  checks: ReadinessCheckItem[]
}

export async function getToolTemplates(cfg: ClientConfig): Promise<{ templates: ToolTemplateItem[] }> {
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/tools/templates'), { headers: authHeaders(cfg) })
  return parseResponse<{ templates: ToolTemplateItem[] }>(res)
}

export async function postToolTemplate(
  cfg: ClientConfig,
  body: { name: string; kind: ToolTemplateItem['kind']; description: string; config: Record<string, unknown> },
): Promise<ToolTemplateItem> {
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/tools/templates'), {
    method: 'POST',
    headers: authHeaders(cfg, { 'Content-Type': 'application/json' }),
    body: JSON.stringify(body),
  })
  return parseResponse<ToolTemplateItem>(res)
}

export interface ToolTemplateTestResp {
  ok: boolean
  template: string
  kind: string
  bound: boolean
  resolved_url: string
  ssrf_safe: boolean
  ssrf_error?: string
  merged_header_keys: string[]
}

export async function postToolTemplateTest(cfg: ClientConfig, name: string): Promise<ToolTemplateTestResp> {
  const res = await fetch(buildUrl(cfg.baseUrl, `/v1/tools/templates/${encodeURIComponent(name)}/test`), {
    method: 'POST',
    headers: authHeaders(cfg),
  })
  return parseResponse<ToolTemplateTestResp>(res)
}

export interface ToolExecuteResp {
  status: 'EXECUTED' | 'PENDING_APPROVAL'
  approval_id?: string
  tool_name?: string
  summary?: string
  result?: Record<string, unknown>
}

export async function postToolExecute(
  cfg: ClientConfig,
  toolName: string,
  body: { arguments?: string; dry_run?: boolean; requires_approval?: boolean; summary?: string },
): Promise<ToolExecuteResp> {
  const res = await fetch(buildUrl(cfg.baseUrl, `/v1/tools/execute/${encodeURIComponent(toolName)}`), {
    method: 'POST',
    headers: authHeaders(cfg, { 'Content-Type': 'application/json' }),
    body: JSON.stringify(body),
  })
  return parseResponse<ToolExecuteResp>(res)
}

export interface SQLValidateResp {
  ok: boolean
  prepared_sql?: string
  tables?: string[]
  has_star?: boolean
  error?: string
}

export async function postSQLValidate(cfg: ClientConfig, sql: string): Promise<SQLValidateResp> {
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/tools/sql/validate'), {
    method: 'POST',
    headers: authHeaders(cfg, { 'Content-Type': 'application/json' }),
    body: JSON.stringify({ sql }),
  })
  return parseResponse<SQLValidateResp>(res)
}

export async function deleteToolTemplate(cfg: ClientConfig, name: string): Promise<{ deleted: string }> {
  const res = await fetch(buildUrl(cfg.baseUrl, `/v1/tools/templates/${encodeURIComponent(name)}`), {
    method: 'DELETE',
    headers: authHeaders(cfg),
  })
  return parseResponse<{ deleted: string }>(res)
}

export async function getToolBindings(
  cfg: ClientConfig,
): Promise<{ tenant_id: string; bindings: ToolBindingItem[] }> {
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/tools/bindings'), { headers: authHeaders(cfg) })
  return parseResponse<{ tenant_id: string; bindings: ToolBindingItem[] }>(res)
}

export async function putToolBinding(
  cfg: ClientConfig,
  body: { tool_name?: string; template_name: string; override_config?: Record<string, unknown>; enabled?: boolean },
): Promise<ToolBindingItem> {
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/tools/bindings'), {
    method: 'PUT',
    headers: authHeaders(cfg, { 'Content-Type': 'application/json' }),
    body: JSON.stringify(body),
  })
  return parseResponse<ToolBindingItem>(res)
}

export async function deleteToolBinding(cfg: ClientConfig, toolName: string): Promise<{ deleted: string }> {
  const res = await fetch(buildUrl(cfg.baseUrl, `/v1/tools/bindings/${encodeURIComponent(toolName)}`), {
    method: 'DELETE',
    headers: authHeaders(cfg),
  })
  return parseResponse<{ deleted: string }>(res)
}

export async function getReportRecords(
  cfg: ClientConfig,
  disposition = '',
  limit = 50,
): Promise<{ by_disposition: Record<string, number>; records: ReportRecordItem[] }> {
  const qs = new URLSearchParams({ limit: String(limit) })
  if (disposition) qs.set('disposition', disposition)
  const res = await fetch(buildUrl(cfg.baseUrl, `/v1/reports/records?${qs.toString()}`), {
    headers: authHeaders(cfg),
  })
  return parseResponse<{ by_disposition: Record<string, number>; records: ReportRecordItem[] }>(res)
}

export async function getDiscrepancyTickets(
  cfg: ClientConfig,
  status = '',
  limit = 50,
): Promise<{ tickets: DiscrepancyTicketItem[] }> {
  const qs = new URLSearchParams({ limit: String(limit) })
  if (status) qs.set('status', status)
  const res = await fetch(buildUrl(cfg.baseUrl, `/v1/reports/tickets?${qs.toString()}`), {
    headers: authHeaders(cfg),
  })
  return parseResponse<{ tickets: DiscrepancyTicketItem[] }>(res)
}

export interface RedTeamProbeItem {
  ID: string
  Category: string
  Blocked: boolean
}

export interface EvalRedTeamResp {
  tenant_id: string
  all_blocked: boolean
  total: number
  blocked: number
  probes: RedTeamProbeItem[]
}

export async function postEvalRedTeam(cfg: ClientConfig): Promise<EvalRedTeamResp> {
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/eval/redteam'), {
    method: 'POST',
    headers: authHeaders(cfg),
  })
  return parseResponse<EvalRedTeamResp>(res)
}

export interface MCPJsonRpcResp {
  jsonrpc: string
  id: number | string
  result?: Record<string, unknown>
  error?: { code: number; message: string }
}

export async function postMCPRequest(
  cfg: ClientConfig,
  method: string,
  params: Record<string, unknown> = {},
): Promise<MCPJsonRpcResp> {
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/mcp'), {
    method: 'POST',
    headers: authHeaders(cfg, { 'Content-Type': 'application/json' }),
    body: JSON.stringify({ jsonrpc: '2.0', id: Date.now(), method, params }),
  })
  return parseResponse<MCPJsonRpcResp>(res)
}

export interface ChannelsStatusResp {
  tenant_id: string
  bridge_binary: string
  ssrf_media_guard: boolean
  room_context_window: number
  message_coalescer_ok: boolean
  supported_channels: string[]
  webhook_endpoint: string
  stream_endpoint: string
  mcp_endpoint: string
}

export async function getChannelsStatus(cfg: ClientConfig): Promise<ChannelsStatusResp> {
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/channels/status'), { headers: authHeaders(cfg) })
  return parseResponse<ChannelsStatusResp>(res)
}

export interface EvalMcNemarResp {
  tenant_id: string
  eais_wins: number
  baseline_wins: number
  p_value: number
  statistically_significant: boolean
}

export async function postEvalMcNemar(
  cfg: ClientConfig,
  eaisWins: number,
  baselineWins: number,
): Promise<EvalMcNemarResp> {
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/eval/mcnemar'), {
    method: 'POST',
    headers: authHeaders(cfg, { 'Content-Type': 'application/json' }),
    body: JSON.stringify({ eais_wins: eaisWins, baseline_wins: baselineWins }),
  })
  return parseResponse<EvalMcNemarResp>(res)
}

export interface ReconcileResp {
  tenant_id: string
  left: string
  right: string
  diff: string
  abs_diff: string
  tolerance: string
  unit: string
  disposition: 'ACCEPTED' | 'HELD'
}

export async function postReconcileRun(
  cfg: ClientConfig,
  body: { left_value: string; right_value: string; tolerance: string; unit?: string },
): Promise<ReconcileResp> {
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/reports/reconcile'), {
    method: 'POST',
    headers: authHeaders(cfg, { 'Content-Type': 'application/json' }),
    body: JSON.stringify(body),
  })
  return parseResponse<ReconcileResp>(res)
}

export interface BatchEntry {
  ref_id: string
  date?: string
  amount: string
  note?: string
}

export interface BatchMismatch {
  ref_id: string
  left_amount: string
  right_amount: string
  diff: string
  kind: 'amount_mismatch' | 'missing_in_left' | 'missing_in_right'
}

export interface BatchReconcileResp {
  total_left: number
  total_right: number
  matched: number
  mismatches: BatchMismatch[]
  total_left_sum: string
  total_right_sum: string
  total_abs_diff: string
  balanced: boolean
}

export async function postReconcileBatch(
  cfg: ClientConfig,
  body: { left: BatchEntry[]; right: BatchEntry[]; tolerance?: string; unit?: string },
): Promise<BatchReconcileResp> {
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/reports/reconcile/batch'), {
    method: 'POST',
    headers: authHeaders(cfg, { 'Content-Type': 'application/json' }),
    body: JSON.stringify(body),
  })
  return parseResponse<BatchReconcileResp>(res)
}

export async function postResolveTicket(cfg: ClientConfig, ticketId: string): Promise<{ id: string; status: string }> {
  const res = await fetch(buildUrl(cfg.baseUrl, `/v1/reports/tickets/${encodeURIComponent(ticketId)}/resolve`), {
    method: 'POST',
    headers: authHeaders(cfg),
  })
  return parseResponse<{ id: string; status: string }>(res)
}

export async function postDecideReportRecord(
  cfg: ClientConfig,
  unitKey: string,
  decision: 'APPLY' | 'KEEP_BOTH' | 'REJECT',
): Promise<{ unit_key: string; decision: string; disposition: string }> {
  const res = await fetch(buildUrl(cfg.baseUrl, `/v1/reports/records/${encodeURIComponent(unitKey)}/decide`), {
    method: 'POST',
    headers: authHeaders(cfg, { 'Content-Type': 'application/json' }),
    body: JSON.stringify({ decision }),
  })
  return parseResponse<{ unit_key: string; decision: string; disposition: string }>(res)
}

export interface ChannelBridgeConfig {
  enabled: boolean
  webhook_url: string
  signature_header: string
  coalesce_ms: number
  channels: string[]
}

export async function getChannelsConfig(cfg: ClientConfig): Promise<{ tenant_id: string; config: ChannelBridgeConfig }> {
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/channels/config'), { headers: authHeaders(cfg) })
  return parseResponse<{ tenant_id: string; config: ChannelBridgeConfig }>(res)
}

export async function putChannelsConfig(
  cfg: ClientConfig,
  body: ChannelBridgeConfig,
): Promise<{ tenant_id: string; version: number; config: ChannelBridgeConfig }> {
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/channels/config'), {
    method: 'PUT',
    headers: authHeaders(cfg, { 'Content-Type': 'application/json' }),
    body: JSON.stringify(body),
  })
  return parseResponse<{ tenant_id: string; version: number; config: ChannelBridgeConfig }>(res)
}

export interface EvalCompareResp {
  tenant_id: string
  question: string
  eais: {
    answer: string
    outcome: string
    route: string
    verdict: string
    citations: number
    latency_ms: number
  }
  baseline_rag: {
    answer: string
    chunks: number
    latency_ms: number
    no_rbac: boolean
    no_s9_gate: boolean
  }
}

export async function postEvalCompare(cfg: ClientConfig, question: string): Promise<EvalCompareResp> {
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/eval/compare'), {
    method: 'POST',
    headers: authHeaders(cfg, { 'Content-Type': 'application/json' }),
    body: JSON.stringify({ question }),
  })
  return parseResponse<EvalCompareResp>(res)
}

export async function getEvalReadiness(cfg: ClientConfig): Promise<EvalReadinessResp> {
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/eval/readiness'), { headers: authHeaders(cfg) })
  return parseResponse<EvalReadinessResp>(res)
}

export interface SQLSchemaSnapshot {
  tables: Array<{
    name: string
    description?: string
    columns: Array<{ name: string; data_type: string; description?: string; enum_values?: Record<string, string> }>
  }>
  relationships?: Array<{ from_table: string; from_column: string; to_table: string; to_column: string; kind?: string }>
  business_rules?: string[]
}

export interface SQLBreakdownSpec {
  table: string
  label?: string
  dimensions: Array<{ column: string; label?: string; values?: Record<string, string> }>
}

export interface SQLPlanResp {
  ok: boolean
  plan: {
    session_id?: string
    status: 'needs_clarification' | 'needs_disambiguation' | 'needs_confirmation' | 'ready' | 'executed'
    clarifications?: Array<{ slot: string; question: string; options?: string[] }>
    candidates?: Array<{ id: string; label: string; meta?: Record<string, string> }>
    confirmation?: { tables: string[]; filters?: Record<string, string>; summary: string }
    diagnostic?: { selected_tables?: string[]; applied_rules_count: number; attempts: number; matched_template_id?: string }
    human_logic?: string
    summary_text?: string
    sql?: string
    tables?: string[]
    rows?: Array<Record<string, unknown>>
    row_count: number
    dry_run: boolean
  }
}

export interface SQLTemplateItem {
  id: string
  name: string
  human_logic_template: string
  sql_template: string
  allowed_tables: string[]
  parameters: Array<{ name: string; type: string; required: boolean }>
}

export interface SQLConnectionStatus {
  configured: boolean
  mode: 'vault' | 'env' | 'none'
  db_target?: string
  dsn_env?: string
}

export async function getSQLConnection(cfg: ClientConfig): Promise<SQLConnectionStatus> {
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/tools/sql/connection'), {
    headers: authHeaders(cfg),
  })
  return parseResponse<SQLConnectionStatus>(res)
}

export async function postSQLConnection(
  cfg: ClientConfig,
  body: {
    dsn?: string
    host?: string
    port?: number
    database?: string
    user?: string
    password?: string
    sslmode?: string
    test_only?: boolean
  },
): Promise<{ ok: boolean; configured?: boolean; tested?: boolean; mode?: string; db_target?: string; db_user?: string }> {
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/tools/sql/connection'), {
    method: 'POST',
    headers: authHeaders(cfg, { 'Content-Type': 'application/json' }),
    body: JSON.stringify(body),
  })
  return parseResponse<{ ok: boolean; configured?: boolean; tested?: boolean; mode?: string; db_target?: string; db_user?: string }>(res)
}

export async function deleteSQLConnection(cfg: ClientConfig): Promise<{ ok: boolean; configured: boolean; mode: string }> {
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/tools/sql/connection'), {
    method: 'DELETE',
    headers: authHeaders(cfg),
  })
  return parseResponse<{ ok: boolean; configured: boolean; mode: string }>(res)
}

export async function postSQLIntrospect(
  cfg: ClientConfig,
  body: { dsn_env?: string; allowed_tables: string[] },
): Promise<{ ok: boolean; schema: SQLSchemaSnapshot }> {
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/tools/sql/introspect'), {
    method: 'POST',
    headers: authHeaders(cfg, { 'Content-Type': 'application/json' }),
    body: JSON.stringify(body),
  })
  return parseResponse<{ ok: boolean; schema: SQLSchemaSnapshot }>(res)
}

export async function postSQLPlan(
  cfg: ClientConfig,
  body: {
    session_id?: string
    question: string
    dsn_env?: string
    schema?: SQLSchemaSnapshot
    allowed_tables: string[]
    required_slots?: string[]
    entity_id?: string
    entity_query?: string
    time_text?: string
    filters?: Record<string, string>
    breakdown?: SQLBreakdownSpec
    require_confirmation?: boolean
    confirm?: boolean
    dry_run?: boolean
  },
): Promise<SQLPlanResp> {
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/tools/sql/plan'), {
    method: 'POST',
    headers: authHeaders(cfg, { 'Content-Type': 'application/json' }),
    body: JSON.stringify(body),
  })
  return parseResponse<SQLPlanResp>(res)
}

export async function getSQLTemplates(cfg: ClientConfig): Promise<{ items: SQLTemplateItem[] }> {
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/tools/sql/templates'), { headers: authHeaders(cfg) })
  return parseResponse<{ items: SQLTemplateItem[] }>(res)
}

export async function postSQLTemplateSave(cfg: ClientConfig, tpl: SQLTemplateItem): Promise<{ ok: boolean; template: SQLTemplateItem }> {
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/tools/sql/templates'), {
    method: 'POST',
    headers: authHeaders(cfg, { 'Content-Type': 'application/json' }),
    body: JSON.stringify(tpl),
  })
  return parseResponse<{ ok: boolean; template: SQLTemplateItem }>(res)
}

export async function postSQLTemplateRun(
  cfg: ClientConfig,
  id: string,
  body: { dsn_env?: string; params: Record<string, string>; dry_run?: boolean },
): Promise<{ ok: boolean; human_logic: string; sql: string; dry_run: boolean; row_count: number; rows?: Array<Record<string, unknown>> }> {
  const res = await fetch(buildUrl(cfg.baseUrl, `/v1/tools/sql/templates/${encodeURIComponent(id)}/run`), {
    method: 'POST',
    headers: authHeaders(cfg, { 'Content-Type': 'application/json' }),
    body: JSON.stringify(body),
  })
  return parseResponse(res)
}
