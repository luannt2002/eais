import { useSessionStore } from '../store/session'
import type { ErrBody } from './types'

export class ApiError extends Error {
  readonly status: number
  readonly body: ErrBody

  constructor(status: number, body: ErrBody) {
    super(body.error || `HTTP ${status}`)
    this.name = 'ApiError'
    this.status = status
    this.body = body
  }
}

export interface ClientConfig {
  baseUrl: string
  token: string
  tenantHint: string
  workspaceHint?: string
  agentHint?: string
}

export function buildUrl(baseUrl: string, path: string): string {
  const cleanBase = baseUrl.trim().replace(/\/+$/, '')
  return cleanBase ? `${cleanBase}${path}` : path
}

export function authHeaders(cfg: ClientConfig, extra?: Record<string, string>): HeadersInit {
  const headers: Record<string, string> = { ...extra }
  const tok = cfg.token.trim()
  if (tok) {
    headers.Authorization = tok.startsWith('Bearer ') ? tok : `Bearer ${tok}`
  }
  const hint = cfg.tenantHint.trim()
  if (hint) {
    headers['X-Tenant-Hint'] = hint
  }
  const ws = (
    cfg.workspaceHint !== undefined
      ? cfg.workspaceHint
      : (useSessionStore.getState().workspaceHint ?? '')
  ).trim()
  if (ws) {
    headers['X-Workspace-Hint'] = ws
  }
  const ag = (cfg.agentHint ?? '').trim()
  if (ag) {
    headers['X-Agent-Hint'] = ag
  }
  return headers
}

export async function parseResponse<T>(res: Response): Promise<T> {
  const text = await res.text()
  let parsed: unknown = {}
  if (text) {
    try {
      parsed = JSON.parse(text)
    } catch {
      parsed = { error: text }
    }
  }
  if (!res.ok) {
    const body = (typeof parsed === 'object' && parsed !== null
      ? parsed
      : { error: res.statusText }) as ErrBody
    throw new ApiError(res.status, body)
  }
  return parsed as T
}
