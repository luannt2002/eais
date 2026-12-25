import { authHeaders, buildUrl, type ClientConfig, parseResponse } from './client'

export interface WeightOption {
  value: string
  label: string
}

export interface ReferenceSource {
  name: string
  url: string
  notes?: string
}

export interface TenantWorkbenchConfig {
  title?: string
  subtitle?: string
  ui_layout?: 'task_hub' | 'classic_tabs' | string
  default_sheet_filter?: string
  default_export_title?: string
  system_prompt?: string
  reference_sources?: ReferenceSource[]
  rounding_step?: number
  period1_base?: string
  period1_mult?: string
  period2_base?: string
  period2_mult?: string
  weight_options?: WeightOption[]
  template_doc_codes?: Record<string, string>
}

export interface SheetOpsProfilesResp {
  tenant_id: string
  configured: boolean
  source?: string
  rule_profiles: string[] | null
  rule_labels?: Record<string, string>
  docx_templates: string[] | null
  workbooks?: string[] | null
  config?: TenantWorkbenchConfig
}

export interface SheetOpsFinding {
  sheet: string
  cell: string
  code: string
  severity: 'error' | 'warning'
  expected?: string
  actual?: string
  message: string
}

export interface SheetOpsAuditReport {
  ok: boolean
  error_count: number
  warning_count: number
  total_sheets?: number
  scanned_sheets?: string[]
  matched_rule?: string
  matched_rule_label?: string
  file_sha256: string
  findings: SheetOpsFinding[]
  summary_text: string
}

export interface AllocationMemberInput {
  id: string
  name: string
  weight: string
  period1_base: string
  period1_mult: string
  period2_base: string
  period2_mult: string
  excluded?: boolean
}

export interface BalanceLineInput {
  id: string
  name: string
  current: number
  locked: boolean
  min_value?: number
  cell_ref?: string
}

export interface ParsedWorkbookLinesResp {
  sheets: string[]
  sheet: string
  name_col: string
  value_col: string
  start_row: number
  total_sum: number
  lines: BalanceLineInput[]
}

export interface SheetOpsSolveReq {
  mode: 'reverse_allocation' | 'locked_balance'
  allocation?: {
    budget_cap: number
    round_step?: number
    members: AllocationMemberInput[]
  }
  balance?: {
    target_total: number
    round_step?: number
    lines: BalanceLineInput[]
  }
  submit_approval?: boolean
  approval_title?: string
}

export interface SheetOpsSolveResp {
  ok: boolean
  mode: string
  approval_id?: string
  result: {
    budget_cap?: number
    total_allocated?: number
    remaining_budget?: number
    active_count?: number
    items?: { id: string; name: string; raw_share: string; allocated: number; excluded?: boolean }[]
    target_total?: number
    before_total?: number
    after_total?: number
    discrepancy?: number
    diff_rows?: { id: string; name: string; before: number; after: number; delta: number; locked: boolean }[]
  }
}

export interface SheetOpsExportReq {
  title: string
  sheet_name?: string
  headers?: string[]
  text_col_index?: number[]
  rows?: string[][]
  xlsx_template?: string
  xlsx_patches?: Record<string, number>
  docx_template?: string
  placeholders?: Record<string, string>
  table_rows?: Record<string, string>[]
  include_pdf?: boolean
}

export async function getSheetOpsProfiles(cfg: ClientConfig): Promise<SheetOpsProfilesResp> {
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/plugins/sheetops/profiles'), {
    headers: authHeaders(cfg),
  })
  return parseResponse<SheetOpsProfilesResp>(res)
}

export async function postSheetOpsAudit(cfg: ClientConfig, form: FormData): Promise<SheetOpsAuditReport> {
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/plugins/sheetops/audit'), {
    method: 'POST',
    headers: authHeaders(cfg),
    body: form,
  })
  return parseResponse<SheetOpsAuditReport>(res)
}

export async function postSheetOpsSolve(cfg: ClientConfig, req: SheetOpsSolveReq): Promise<SheetOpsSolveResp> {
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/plugins/sheetops/solve'), {
    method: 'POST',
    headers: authHeaders(cfg, { 'Content-Type': 'application/json' }),
    body: JSON.stringify(req),
  })
  return parseResponse<SheetOpsSolveResp>(res)
}

export async function postSheetOpsExport(cfg: ClientConfig, req: SheetOpsExportReq): Promise<Blob> {
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/plugins/sheetops/export'), {
    method: 'POST',
    headers: authHeaders(cfg, { 'Content-Type': 'application/json' }),
    body: JSON.stringify(req),
  })
  if (!res.ok) {
    const txt = await res.text().catch(() => '')
    throw new Error(txt || `HTTP ${res.status}`)
  }
  return res.blob()
}

export async function postSheetOpsParseLines(cfg: ClientConfig, form: FormData): Promise<ParsedWorkbookLinesResp> {
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/plugins/sheetops/parse-lines'), {
    method: 'POST',
    headers: authHeaders(cfg),
    body: form,
  })
  return parseResponse<ParsedWorkbookLinesResp>(res)
}

export async function postSheetOpsPatchXlsx(cfg: ClientConfig, form: FormData): Promise<Blob> {
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/plugins/sheetops/patch-xlsx'), {
    method: 'POST',
    headers: authHeaders(cfg),
    body: form,
  })
  if (!res.ok) {
    const txt = await res.text().catch(() => '')
    throw new Error(txt || `HTTP ${res.status}`)
  }
  return res.blob()
}

export interface ForeignKeyRuleDTO {
  from_sheet: string
  from_col?: string
  from_header?: string
  to_sheet: string
  to_col?: string
  to_header?: string
  start_row: number
}

export interface ThresholdRuleDTO {
  sheet: string
  col?: string
  col_header?: string
  start_row: number
  max_value: number
  scale_divisor?: number
  paired_col_header?: string
}

export interface AuditRuleSetDTO {
  label?: string
  sheet_filter?: string
  summary_sheets?: string[]
  no_negative_sheets?: string[]
  text_code_headers?: string[]
  total_row_keywords?: string[]
  required_headers?: string[]
  foreign_key_rules?: ForeignKeyRuleDTO[]
  threshold_rules?: ThresholdRuleDTO[]
  cross_file_sum_sheet?: string
  cross_file_sum_cell?: string
}

export interface SheetOpsAssetGetResp<T = unknown> {
  tenant_id: string
  asset_kind: string
  asset_name: string
  content_json?: T
  size_bytes?: number
  updated_by?: string
  updated_at?: string
}

export interface HarnessRole {
  id: string
  name: string
  goal?: string
  triggers?: string[]
  skill_ids?: string[]
  top_risk?: string
}

export interface HarnessSkill {
  id: string
  slug: string
  name: string
  role_id: string
  triggers?: string[]
  rule_profile?: string
  flow_target?: string
  hard_rules?: string[]
  gates?: string[]
  output_format?: string
}

export interface HarnessIntentRoute {
  phrase: string
  role_id: string
  skill_id: string
  flow_target?: string
  rule_profile?: string
  action_summary?: string
  expected_output?: string
  params?: Record<string, unknown>
}

export interface HarnessDeadline {
  schedule: string
  due_date?: string
  title: string
  ref?: string
  handler_id?: string
}

export interface WorkflowHandler {
  id: string
  title: string
  subtitle?: string
  icon?: string
  mode: 'audit' | 'solve' | 'assist'
  solve_mode?: 'locked_balance' | 'reverse_allocation'
  source_mode?: 'file' | 'url'
  signature_sheets?: string[]
  signature_headers?: string[]
  file_exts?: string[]
  default_rule_id?: string
  default_locked_rows?: string[]
  export_templates?: string[]
}

export interface HandlerDetectionResp {
  matched: boolean
  confidence: number
  handler?: WorkflowHandler
  matched_reason?: string
}

export interface HarnessLegalRef {
  category: string
  active_docs: string[]
  superseded?: string[]
  alert_note?: string
}

export interface TenantHarness {
  version?: string
  roles?: HarnessRole[]
  skills?: HarnessSkill[]
  handlers?: WorkflowHandler[]
  intent_routes?: HarnessIntentRoute[]
  deadlines?: HarnessDeadline[]
  legal_refs?: HarnessLegalRef[]
}

export interface RouteDecision {
  matched: boolean
  match_source?: string
  score: number
  role?: HarnessRole
  skill?: HarnessSkill
  intent?: HarnessIntentRoute
  flow_target?: string
  rule_profile?: string
  action_summary?: string
  expected_output?: string
  params?: Record<string, unknown>
  superseded_alerts?: { category: string; matched_ref: string; alert_note: string }[]
}

export async function getSheetOpsAsset<T = AuditRuleSetDTO>(
  cfg: ClientConfig,
  kind: 'config' | 'master_data' | 'rule' | 'template' | 'harness',
  name: string,
): Promise<SheetOpsAssetGetResp<T>> {
  const res = await fetch(buildUrl(cfg.baseUrl, `/v1/plugins/sheetops/assets/${kind}/${encodeURIComponent(name)}`), {
    headers: authHeaders(cfg),
  })
  return parseResponse<SheetOpsAssetGetResp<T>>(res)
}

export async function putSheetOpsAssetJSON(
  cfg: ClientConfig,
  kind: 'config' | 'master_data' | 'rule' | 'harness',
  name: string,
  payload: unknown,
): Promise<void> {
  const res = await fetch(buildUrl(cfg.baseUrl, `/v1/plugins/sheetops/assets/${kind}/${encodeURIComponent(name)}`), {
    method: 'PUT',
    headers: authHeaders(cfg, { 'Content-Type': 'application/json' }),
    body: JSON.stringify(payload),
  })
  await parseResponse<unknown>(res)
}

export interface SheetOpsAssistResp {
  ok: boolean
  answer: string
  model?: string
  dlp_redacted?: boolean
  route: RouteDecision
}

export async function postSheetOpsRoute(
  cfg: ClientConfig,
  payload: { query: string; filename?: string },
): Promise<RouteDecision> {
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/plugins/sheetops/route'), {
    method: 'POST',
    headers: authHeaders(cfg, { 'Content-Type': 'application/json' }),
    body: JSON.stringify(payload),
  })
  return parseResponse<RouteDecision>(res)
}

export async function postSheetOpsDetectHandler(
  cfg: ClientConfig,
  form: FormData,
): Promise<HandlerDetectionResp> {
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/plugins/sheetops/detect-handler'), {
    method: 'POST',
    headers: authHeaders(cfg),
    body: form,
  })
  return parseResponse<HandlerDetectionResp>(res)
}

export async function postSheetOpsAssist(
  cfg: ClientConfig,
  payload: { query: string; filename?: string; context_text?: string; file?: File | null },
): Promise<SheetOpsAssistResp> {
  if (payload.file) {
    const form = new FormData()
    form.append('query', payload.query)
    form.append('file', payload.file)
    form.append('filename', payload.filename || payload.file.name)
    if (payload.context_text) form.append('context_text', payload.context_text)
    const res = await fetch(buildUrl(cfg.baseUrl, '/v1/plugins/sheetops/assist'), {
      method: 'POST',
      headers: authHeaders(cfg),
      body: form,
    })
    return parseResponse<SheetOpsAssistResp>(res)
  }
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/plugins/sheetops/assist'), {
    method: 'POST',
    headers: authHeaders(cfg, { 'Content-Type': 'application/json' }),
    body: JSON.stringify({
      query: payload.query,
      filename: payload.filename,
      context_text: payload.context_text,
    }),
  })
  return parseResponse<SheetOpsAssistResp>(res)
}

export async function putSheetOpsTemplateFile(cfg: ClientConfig, file: File): Promise<void> {
  const res = await fetch(buildUrl(cfg.baseUrl, `/v1/plugins/sheetops/assets/template/${encodeURIComponent(file.name)}`), {
    method: 'PUT',
    headers: authHeaders(cfg, { 'Content-Type': 'application/octet-stream' }),
    body: await file.arrayBuffer(),
  })
  await parseResponse<unknown>(res)
}

export async function putSheetOpsWorkbookFile(cfg: ClientConfig, file: File): Promise<void> {
  const res = await fetch(buildUrl(cfg.baseUrl, `/v1/plugins/sheetops/assets/workbook/${encodeURIComponent(file.name)}`), {
    method: 'PUT',
    headers: authHeaders(cfg, { 'Content-Type': 'application/octet-stream' }),
    body: await file.arrayBuffer(),
  })
  await parseResponse<unknown>(res)
}

export async function postSheetOpsAutoFix(cfg: ClientConfig, form: FormData): Promise<Blob> {
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/plugins/sheetops/autofix'), {
    method: 'POST',
    headers: authHeaders(cfg),
    body: form,
  })
  if (!res.ok) {
    const txt = await res.text().catch(() => '')
    throw new Error(txt || `HTTP ${res.status}`)
  }
  return res.blob()
}

export async function deleteSheetOpsAsset(
  cfg: ClientConfig,
  kind: 'config' | 'master_data' | 'rule' | 'template' | 'workbook',
  name: string,
): Promise<void> {
  const res = await fetch(buildUrl(cfg.baseUrl, `/v1/plugins/sheetops/assets/${kind}/${encodeURIComponent(name)}`), {
    method: 'DELETE',
    headers: authHeaders(cfg),
  })
  await parseResponse<unknown>(res)
}

export interface AutoFixChangeItem {
  sheet: string
  cell: string
  action: string
  before: string
  after: string
}

export interface AutoFixPreviewResp {
  ok: boolean
  change_count: number
  changes: AutoFixChangeItem[]
}

export async function postSheetOpsAutoFixPreview(cfg: ClientConfig, form: FormData): Promise<AutoFixPreviewResp> {
  form.set('format', 'json')
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/plugins/sheetops/autofix'), {
    method: 'POST',
    headers: authHeaders(cfg),
    body: form,
  })
  return parseResponse<AutoFixPreviewResp>(res)
}

export interface DiffRowItem {
  key: string
  label?: string
  status: 'added' | 'removed' | 'changed'
  base_value?: string
  new_value?: string
  has_numeric?: boolean
  delta?: number
}

export interface WorkbookDiffReport {
  base_sheet: string
  target_sheet: string
  key_col: string
  value_col: string
  added_count: number
  removed_count: number
  changed_count: number
  unchanged_count: number
  base_total: number
  target_total: number
  total_delta: number
  items: DiffRowItem[]
  summary_text: string
}

export async function postSheetOpsDiff(cfg: ClientConfig, form: FormData): Promise<WorkbookDiffReport> {
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/plugins/sheetops/diff'), {
    method: 'POST',
    headers: authHeaders(cfg),
    body: form,
  })
  return parseResponse<WorkbookDiffReport>(res)
}

export interface MergeFileStat {
  name: string
  sheet: string
  row_count: number
  header_mismatch?: boolean
}

export interface MergeSummary {
  file_count: number
  total_rows: number
  headers: string[]
  files: MergeFileStat[]
  target_sheet: string
}

export async function postSheetOpsMergePreview(cfg: ClientConfig, form: FormData): Promise<MergeSummary> {
  form.set('format', 'json')
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/plugins/sheetops/merge'), {
    method: 'POST',
    headers: authHeaders(cfg),
    body: form,
  })
  return parseResponse<MergeSummary>(res)
}

export async function postSheetOpsMergeDownload(cfg: ClientConfig, form: FormData): Promise<Blob> {
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/plugins/sheetops/merge'), {
    method: 'POST',
    headers: authHeaders(cfg),
    body: form,
  })
  if (!res.ok) {
    const txt = await res.text().catch(() => '')
    throw new Error(txt || `HTTP ${res.status}`)
  }
  return res.blob()
}

export interface TemplatePlaceholdersResp {
  name: string
  placeholders: string[]
  row_fields: string[]
}

export async function getSheetOpsTemplatePlaceholders(
  cfg: ClientConfig,
  name: string,
): Promise<TemplatePlaceholdersResp> {
  const res = await fetch(
    buildUrl(cfg.baseUrl, `/v1/plugins/sheetops/templates/${encodeURIComponent(name)}/placeholders`),
    { headers: authHeaders(cfg) },
  )
  return parseResponse<TemplatePlaceholdersResp>(res)
}

export interface ScenarioComparePayload {
  title: string
  scenarios: Array<{
    label: string
    target_total: number
    after_total: number
    discrepancy: number
    rows: Array<{ id: string; name: string; before: number; after: number; delta: number; locked?: boolean }>
  }>
}

export async function postSheetOpsCompareScenarios(
  cfg: ClientConfig,
  payload: ScenarioComparePayload,
): Promise<Blob> {
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/plugins/sheetops/compare-scenarios'), {
    method: 'POST',
    headers: authHeaders(cfg, { 'Content-Type': 'application/json' }),
    body: JSON.stringify(payload),
  })
  if (!res.ok) {
    const txt = await res.text().catch(() => '')
    throw new Error(txt || `HTTP ${res.status}`)
  }
  return res.blob()
}
export interface AggregateGroupItem {
  group: string
  row_count: number
  total: number
  share_pct: number
}

export interface AggregateReport {
  sheet: string
  group_col: string
  value_col: string
  group_count: number
  total_rows: number
  grand_total: number
  items: AggregateGroupItem[]
  summary_text: string
}

export async function postSheetOpsAggregatePreview(cfg: ClientConfig, form: FormData): Promise<AggregateReport> {
  form.set('format', 'json')
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/plugins/sheetops/aggregate'), {
    method: 'POST',
    headers: authHeaders(cfg),
    body: form,
  })
  return parseResponse<AggregateReport>(res)
}

export async function postSheetOpsAggregateDownload(cfg: ClientConfig, form: FormData): Promise<Blob> {
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/plugins/sheetops/aggregate'), {
    method: 'POST',
    headers: authHeaders(cfg),
    body: form,
  })
  if (!res.ok) {
    const txt = await res.text().catch(() => '')
    throw new Error(txt || `HTTP ${res.status}`)
  }
  return res.blob()
}

export interface SheetOpsRunRow {
  id: string
  tenant_id?: string
  user_id?: string
  action: string
  source_name?: string
  file_sha256?: string
  ok: boolean
  error_count: number
  warning_count: number
  summary_json?: Record<string, unknown>
  status?: string
  created_at?: string
}

export async function listSheetOpsRuns(cfg: ClientConfig): Promise<{ runs: SheetOpsRunRow[]; source: string }> {
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/plugins/sheetops/runs'), {
    headers: authHeaders(cfg),
  })
  return parseResponse<{ runs: SheetOpsRunRow[]; source: string }>(res)
}

export async function recordSheetOpsRun(cfg: ClientConfig, row: SheetOpsRunRow): Promise<void> {
  await fetch(buildUrl(cfg.baseUrl, '/v1/plugins/sheetops/runs'), {
    method: 'POST',
    headers: authHeaders(cfg, { 'Content-Type': 'application/json' }),
    body: JSON.stringify(row),
  }).catch(() => {})
}

export interface SheetOpsScenarioRow {
  id: string
  label: string
  mode: 'locked_balance' | 'reverse_allocation'
  payload_json: unknown
  result_json: unknown
  status?: string
  updated_by?: string
  updated_at?: string
}

export async function listSheetOpsScenarios(cfg: ClientConfig): Promise<{ scenarios: SheetOpsScenarioRow[]; source: string }> {
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/plugins/sheetops/scenarios'), {
    headers: authHeaders(cfg),
  })
  return parseResponse<{ scenarios: SheetOpsScenarioRow[]; source: string }>(res)
}

export async function upsertSheetOpsScenario(cfg: ClientConfig, id: string, row: SheetOpsScenarioRow): Promise<void> {
  await fetch(buildUrl(cfg.baseUrl, `/v1/plugins/sheetops/scenarios/${encodeURIComponent(id)}`), {
    method: 'PUT',
    headers: authHeaders(cfg, { 'Content-Type': 'application/json' }),
    body: JSON.stringify(row),
  }).catch(() => {})
}
