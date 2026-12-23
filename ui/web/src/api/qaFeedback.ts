import { authHeaders, buildUrl, parseResponse, type ClientConfig } from './http'

export type QAFeedbackVerdict = 'pass' | 'issue' | 'suggestion'
export type QAFeedbackSeverity = 'P0' | 'P1' | 'P2' | 'P3'
export type QAFeedbackStatus = 'open' | 'in_progress' | 'fixed' | 'wont_fix'
export type QAFeedbackCategory =
  | 'wrong_answer'
  | 'missing_info'
  | 'tone_ux'
  | 'security_pii'
  | 'chunk_issue'
  | 'prompt_issue'
  | 'other'

export interface QAFeedbackItem {
  tenant_id: string
  feedback_id: string
  workspace_id: string
  agent_id: string
  trace_id: string
  conversation_id: string
  question: string
  answer: string
  outcome: string
  verdict: QAFeedbackVerdict
  category: QAFeedbackCategory
  severity: QAFeedbackSeverity
  comment: string
  status: QAFeedbackStatus
  handler_note: string
  created_by: string
  updated_by: string
  created_at: string
  updated_at: string
}

export interface QAFeedbackListResponse {
  tenant_id: string
  workspace_id: string
  agent_id: string
  items: QAFeedbackItem[]
}

export interface CreateQAFeedbackInput {
  trace_id?: string
  conversation_id?: string
  question?: string
  answer?: string
  outcome?: string
  verdict: QAFeedbackVerdict
  category: QAFeedbackCategory
  severity: QAFeedbackSeverity
  comment: string
  status?: QAFeedbackStatus
  handler_note?: string
}

export interface UpdateQAFeedbackInput {
  verdict?: QAFeedbackVerdict
  category?: QAFeedbackCategory
  severity?: QAFeedbackSeverity
  comment?: string
  status?: QAFeedbackStatus
  handler_note?: string
}

function basePath(workspaceId: string, agentId: string): string {
  return `/v1/workspaces/${encodeURIComponent(workspaceId)}/agents/${encodeURIComponent(agentId)}/qa-feedback`
}

export async function listQAFeedback(
  cfg: ClientConfig,
  workspaceId: string,
  agentId: string,
  status?: string,
): Promise<QAFeedbackItem[]> {
  const qs = status ? `?status=${encodeURIComponent(status)}` : ''
  const res = await fetch(buildUrl(cfg.baseUrl, `${basePath(workspaceId, agentId)}${qs}`), {
    headers: authHeaders(cfg),
  })
  const data = await parseResponse<QAFeedbackListResponse>(res)
  return data.items ?? []
}

export async function createQAFeedback(
  cfg: ClientConfig,
  workspaceId: string,
  agentId: string,
  input: CreateQAFeedbackInput,
): Promise<QAFeedbackItem> {
  const res = await fetch(buildUrl(cfg.baseUrl, basePath(workspaceId, agentId)), {
    method: 'POST',
    headers: authHeaders(cfg, { 'Content-Type': 'application/json' }),
    body: JSON.stringify(input),
  })
  return parseResponse<QAFeedbackItem>(res)
}

export async function updateQAFeedback(
  cfg: ClientConfig,
  workspaceId: string,
  agentId: string,
  feedbackId: string,
  input: UpdateQAFeedbackInput,
): Promise<QAFeedbackItem> {
  const res = await fetch(
    buildUrl(cfg.baseUrl, `${basePath(workspaceId, agentId)}/${encodeURIComponent(feedbackId)}`),
    {
      method: 'PATCH',
      headers: authHeaders(cfg, { 'Content-Type': 'application/json' }),
      body: JSON.stringify(input),
    },
  )
  return parseResponse<QAFeedbackItem>(res)
}

export async function deleteQAFeedback(
  cfg: ClientConfig,
  workspaceId: string,
  agentId: string,
  feedbackId: string,
): Promise<{ deleted: boolean; feedback_id: string }> {
  const res = await fetch(
    buildUrl(cfg.baseUrl, `${basePath(workspaceId, agentId)}/${encodeURIComponent(feedbackId)}`),
    {
      method: 'DELETE',
      headers: authHeaders(cfg),
    },
  )
  return parseResponse<{ deleted: boolean; feedback_id: string }>(res)
}

export interface QAFeedbackReplayItem {
  feedback_id: string
  question: string
  previous_outcome: string
  previous_verdict: string
  new_outcome: string
  new_answer: string
  verdict_pass: boolean
  trace_id?: string
  latency_ms: number
  status: 'passed' | 'fixed' | 'regressed' | 'still_failing' | 'error'
  assertion_errors?: string[]
  error?: string
}

export interface QAFeedbackReplayReport {
  tenant_id: string
  workspace_id: string
  agent_id: string
  total: number
  passed: number
  fixed: number
  regressed: number
  still_failing: number
  errors: number
  total_ms: number
  items: QAFeedbackReplayItem[]
}

export async function replayQAFeedback(
  cfg: ClientConfig,
  workspaceId: string,
  agentId: string,
  input?: { status?: string; feedback_ids?: string[]; limit?: number },
): Promise<QAFeedbackReplayReport> {
  const res = await fetch(buildUrl(cfg.baseUrl, `${basePath(workspaceId, agentId)}/replay`), {
    method: 'POST',
    headers: authHeaders(cfg, { 'Content-Type': 'application/json' }),
    body: JSON.stringify(input ?? {}),
  })
  return parseResponse<QAFeedbackReplayReport>(res)
}

export interface AuditSpanItem {
  name: string
  ms: number
  start_ms?: number
  end_ms?: number
}

export interface AuditTurnItem {
  trace_id: string
  room_id: string
  recorded_at: string
  question: string
  answer: string
  outcome: string
  route: string
  total_ms: number
  eais_ms: number
  ext_ms: number
  model: string
  input_tokens: number
  output_tokens: number
  cache_read: number
  spans: AuditSpanItem[]
  flags: string[]
}

export interface AuditRoomGroup {
  room_id: string
  turn_count: number
  avg_ms: number
  anomaly_count: number
  last_at: string
  turns: AuditTurnItem[]
}

export interface AuditRoomsSummary {
  total_rooms: number
  total_turns: number
  avg_total_ms: number
  avg_eais_ms: number
  avg_ext_ms: number
  total_in_tokens: number
  total_out_tokens: number
  total_cache_tokens: number
  cache_hit_pct: number
  anomaly_count: number
}

export interface AuditRoomsReport {
  summary: AuditRoomsSummary
  rooms: AuditRoomGroup[]
}

export async function getAgentAuditRooms(
  cfg: ClientConfig,
  workspaceId: string,
  agentId: string,
  limit = 80,
): Promise<AuditRoomsReport> {
  const path = `/v1/workspaces/${encodeURIComponent(workspaceId)}/agents/${encodeURIComponent(agentId)}/audit-rooms?limit=${limit}`
  const res = await fetch(buildUrl(cfg.baseUrl, path), { headers: authHeaders(cfg) })
  return parseResponse<AuditRoomsReport>(res)
}
