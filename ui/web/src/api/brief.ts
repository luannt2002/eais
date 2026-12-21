import { authHeaders, buildUrl, type ClientConfig, parseResponse } from './http'

export type BriefStatus = 'missing' | 'inferred' | 'confirmed' | 'stale'

export interface BriefSlot {
  key: string
  value: string
  status: BriefStatus
  source: string
  updated_at: string
  ttl: number
}

export interface BriefConflict {
  key: string
  old_value: string
  new_value: string
}

export interface BriefView {
  slots: BriefSlot[]
  conflicts: BriefConflict[]
  last_result_refs: string[]
}

export interface BriefPatchInput {
  key: string
  value: string
  ttl_seconds?: number
}

export interface BriefPatchResult {
  outcome: string
  conflict: BriefConflict | null
}

export interface ConfirmIssueResult {
  token: string
  expires_at: string
}

export interface ConfirmRedeemResult {
  confirmed: boolean
}

export async function getBrief(cfg: ClientConfig): Promise<BriefView> {
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/brief'), {
    headers: authHeaders(cfg),
  })
  return parseResponse<BriefView>(res)
}

export async function patchBrief(cfg: ClientConfig, input: BriefPatchInput): Promise<BriefPatchResult> {
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/brief'), {
    method: 'PATCH',
    headers: authHeaders(cfg, { 'Content-Type': 'application/json' }),
    body: JSON.stringify(input),
  })
  return parseResponse<BriefPatchResult>(res)
}

export async function deleteBriefKey(cfg: ClientConfig, key: string): Promise<void> {
  const res = await fetch(buildUrl(cfg.baseUrl, `/v1/brief/${encodeURIComponent(key)}`), {
    method: 'DELETE',
    headers: authHeaders(cfg),
  })
  if (!res.ok) {
    await parseResponse<unknown>(res)
  }
}

export async function resetBrief(cfg: ClientConfig): Promise<void> {
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/brief'), {
    method: 'DELETE',
    headers: authHeaders(cfg),
  })
  if (!res.ok) {
    await parseResponse<unknown>(res)
  }
}

export async function newBriefSession(cfg: ClientConfig): Promise<void> {
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/brief/session'), {
    method: 'POST',
    headers: authHeaders(cfg),
  })
  if (!res.ok) {
    await parseResponse<unknown>(res)
  }
}

export async function resolveBriefConflict(cfg: ClientConfig, key: string, useNew: boolean): Promise<void> {
  const res = await fetch(buildUrl(cfg.baseUrl, `/v1/brief/conflicts/${encodeURIComponent(key)}/resolve`), {
    method: 'POST',
    headers: authHeaders(cfg, { 'Content-Type': 'application/json' }),
    body: JSON.stringify({ use_new: useNew }),
  })
  if (!res.ok) {
    await parseResponse<unknown>(res)
  }
}

export async function issueConfirmToken(
  cfg: ClientConfig,
  action: string,
  params: Record<string, string>,
): Promise<ConfirmIssueResult> {
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/confirm/issue'), {
    method: 'POST',
    headers: authHeaders(cfg, { 'Content-Type': 'application/json' }),
    body: JSON.stringify({ action, params }),
  })
  return parseResponse<ConfirmIssueResult>(res)
}

export async function redeemConfirmToken(
  cfg: ClientConfig,
  token: string,
  action: string,
  params: Record<string, string>,
): Promise<ConfirmRedeemResult> {
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/confirm/redeem'), {
    method: 'POST',
    headers: authHeaders(cfg, { 'Content-Type': 'application/json' }),
    body: JSON.stringify({ token, action, params }),
  })
  return parseResponse<ConfirmRedeemResult>(res)
}
