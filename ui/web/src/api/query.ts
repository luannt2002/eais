import type {
  AskRequest,
  AskResponse,
  ErrBody,
  EvidenceRequest,
  EvidenceResponse,
  TraceResponse,
} from './types'
import { ApiError, authHeaders, buildUrl, type ClientConfig, parseResponse } from './http'

export interface EvalGradeCaseReq {
  id?: string
  question: string
  expected_outcome?: string
  expected_substrings?: string[]
  forbidden_substrings?: string[]
}

export interface EvalGradeDimension {
  name: string
  label: string
  score: number
  weight: number
  status: string
  detail: string
}

export interface EvalGradeReport {
  overall_score: number
  letter_grade: string
  status: string
  blame: string
  blame_reason: string
  pre_llm_summary?: string
  dimensions: EvalGradeDimension[]
  findings?: string[]
  missing_substrings?: string[]
  forbidden_hits?: string[]
  cross_row_mismatches: number
  degenerated: boolean
}

export interface EvalGradeCaseResp {
  case_id: string
  question: string
  outcome: string
  answer: string
  trace_id: string
  citations: string[]
  latency_ms: number
  grade: EvalGradeReport
}

export interface EvalGradeResp {
  tenant_id: string
  summary: {
    total: number
    passed: number
    warned: number
    failed: number
    avg_score: number
    blame_breakdown: Record<string, number>
    total_latency_ms: number
    use_draft: boolean
  }
  results: EvalGradeCaseResp[]
}

export interface RoomContextMessage {
  role: string
  text: string
  trace_id?: string
  at?: string
}

export interface RoomContextSnapshot {
  tenant_id: string
  room_id: string
  messages: RoomContextMessage[]
  max_window?: number
  reset_count: number
  summary?: string
  summarized_messages?: number
  summary_updated_at?: string
}

export async function postRoomSummarize(cfg: ClientConfig, roomId: string): Promise<RoomContextSnapshot> {
  const res = await fetch(buildUrl(cfg.baseUrl, `/v1/rooms/${encodeURIComponent(roomId)}/summarize`), {
    method: 'POST',
    headers: authHeaders(cfg),
  })
  return parseResponse<RoomContextSnapshot>(res)
}

export async function getRoomContext(
  cfg: ClientConfig,
  roomId: string,
): Promise<RoomContextSnapshot> {
  const res = await fetch(buildUrl(cfg.baseUrl, `/v1/rooms/${encodeURIComponent(roomId)}/context`), {
    method: 'GET',
    headers: authHeaders(cfg),
  })
  return parseResponse<RoomContextSnapshot>(res)
}

export async function deleteRoomContext(
  cfg: ClientConfig,
  roomId: string,
): Promise<RoomContextSnapshot> {
  const res = await fetch(buildUrl(cfg.baseUrl, `/v1/rooms/${encodeURIComponent(roomId)}/context`), {
    method: 'DELETE',
    headers: authHeaders(cfg),
  })
  return parseResponse<RoomContextSnapshot>(res)
}

export async function postEvalGrade(
  cfg: ClientConfig,
  req: { use_draft?: boolean; cases: EvalGradeCaseReq[] },
): Promise<EvalGradeResp> {
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/eval/grade'), {
    method: 'POST',
    headers: authHeaders(cfg, { 'Content-Type': 'application/json' }),
    body: JSON.stringify(req),
  })
  return parseResponse<EvalGradeResp>(res)
}

export async function postAsk(
  cfg: ClientConfig,
  req: AskRequest,
  opts?: { useDraft?: boolean },
): Promise<AskResponse> {
  const extra: Record<string, string> = { 'Content-Type': 'application/json' }
  if (opts?.useDraft) {
    extra['X-EAIS-Use-Draft'] = 'true'
  }
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/ask'), {
    method: 'POST',
    headers: authHeaders(cfg, extra),
    body: JSON.stringify(req),
  })
  if (res.status === 202) {
    const body = (await res.json().catch(() => ({}))) as { message?: string }
    return {
      answer: body.message || 'Tin nhắn liên tiếp đã được gộp vào lượt xử lý chính.',
      outcome: 'RESOLVED',
      route: 'COALESCED',
      intent: 'coalesced',
      verdict: { pass: true, action: 'accept' },
      pack_version: '',
      trace_id: '',
    }
  }
  return parseResponse<AskResponse>(res)
}

export async function postEvidence(
  cfg: ClientConfig,
  req: EvidenceRequest,
): Promise<EvidenceResponse> {
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/evidence'), {
    method: 'POST',
    headers: authHeaders(cfg, { 'Content-Type': 'application/json' }),
    body: JSON.stringify(req),
  })
  return parseResponse<EvidenceResponse>(res)
}

export async function getTrace(cfg: ClientConfig, traceId: string): Promise<TraceResponse> {
  const res = await fetch(buildUrl(cfg.baseUrl, `/v1/trace/${encodeURIComponent(traceId)}`), {
    headers: authHeaders(cfg),
  })
  return parseResponse<TraceResponse>(res)
}

export async function postAskStream(
  cfg: ClientConfig,
  req: AskRequest,
  handlers: { onStatus?: (stage: string) => void; onDelta?: (text: string) => void },
): Promise<AskResponse> {
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/ask/stream'), {
    method: 'POST',
    headers: authHeaders(cfg, { 'Content-Type': 'application/json', Accept: 'text/event-stream' }),
    body: JSON.stringify(req),
  })
  if (!res.ok) {
    return parseResponse<AskResponse>(res)
  }
  const reader = res.body?.getReader()
  if (!reader) {
    throw new Error('Trình duyệt không hỗ trợ đọc luồng SSE.')
  }
  const decoder = new TextDecoder()
  let buf = ''
  let finalResult: AskResponse | null = null
  let streamErr: ErrBody | null = null

  const processBlock = (block: string) => {
    let eventName = 'message'
    const dataLines: string[] = []
    for (const line of block.split('\n')) {
      if (line.startsWith('event:')) eventName = line.slice(6).trim()
      else if (line.startsWith('data:')) dataLines.push(line.slice(5).trim())
    }
    const raw = dataLines.join('\n')
    if (!raw) return
    try {
      const parsed = JSON.parse(raw) as Record<string, unknown>
      if (eventName === 'status' && typeof parsed.stage === 'string') {
        handlers.onStatus?.(parsed.stage)
      } else if (eventName === 'delta' && typeof parsed.text === 'string') {
        handlers.onDelta?.(parsed.text)
      } else if (eventName === 'result') {
        finalResult = parsed as unknown as AskResponse
      } else if (eventName === 'error') {
        streamErr = parsed as unknown as ErrBody
      }
    } catch {
      // ignore non-JSON keepalive frames
    }
  }

  for (;;) {
    const { value, done } = await reader.read()
    if (value) buf += decoder.decode(value, { stream: !done })
    let idx = buf.indexOf('\n\n')
    while (idx >= 0) {
      processBlock(buf.slice(0, idx))
      buf = buf.slice(idx + 2)
      idx = buf.indexOf('\n\n')
    }
    if (done) {
      if (buf.trim()) processBlock(buf.trim())
      break
    }
  }
  if (streamErr) {
    throw new ApiError(500, streamErr)
  }
  if (!finalResult) {
    throw new Error('Luồng SSE đóng trước khi trả kết quả.')
  }
  return finalResult
}

export async function postInspectIngest(
  cfg: ClientConfig,
  file: File,
  acl?: string,
): Promise<Record<string, unknown>> {
  const form = new FormData()
  form.append('file', file)
  if (acl && acl.trim()) form.append('acl', acl.trim())
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/inspect/ingest'), {
    method: 'POST',
    headers: authHeaders(cfg),
    body: form,
  })
  return parseResponse<Record<string, unknown>>(res)
}

export async function postInspectEvidence(
  cfg: ClientConfig,
  req: { text: string; k: number },
): Promise<Record<string, unknown>> {
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/inspect/evidence'), {
    method: 'POST',
    headers: authHeaders(cfg, { 'Content-Type': 'application/json' }),
    body: JSON.stringify(req),
  })
  return parseResponse<Record<string, unknown>>(res)
}

export async function postInspectVerify(
  cfg: ClientConfig,
  file: File,
  opts?: { acl?: string; query?: string; expectOod?: boolean },
): Promise<Record<string, unknown>> {
  const form = new FormData()
  form.append('file', file)
  if (opts?.acl?.trim()) form.append('acl', opts.acl.trim())
  if (opts?.query?.trim()) form.append('query', opts.query.trim())
  if (opts?.expectOod) form.append('expect_ood', 'true')
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/inspect/verify'), {
    method: 'POST',
    headers: authHeaders(cfg),
    body: form,
  })
  return parseResponse<Record<string, unknown>>(res)
}
