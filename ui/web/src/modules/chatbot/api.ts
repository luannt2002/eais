import { authHeaders, buildUrl, type ClientConfig, parseResponse } from '../../api/http'

export interface PriceEntry {
  DocumentID: string
  Version: number
  SKU: string
  ProductName: string
  PriceRaw: string
  EffectiveFrom?: string
  EffectiveTo?: string
  RowRef?: string
  RolledBack?: boolean
}

export interface PriceDiffItem {
  SKU: string
  Kind: 'ADDED' | 'REMOVED' | 'CHANGED' | 'CONFLICT'
  OldPrice?: string
  NewPrice?: string
  Detail?: string
}

export interface PriceConflict {
  SKU: string
  LeftDoc: string
  LeftPrice: string
  RightDoc: string
  RightPrice: string
  Detail: string
}

export interface DryRunResponse {
  as_of: string
  diffs: PriceDiffItem[]
  warnings?: string[]
  skipped: number
}

export interface ImportPricingResponse {
  imported: number
  skipped: number
  warnings?: string[]
  conflicts?: PriceConflict[]
}

export interface ResolvePriceResponse {
  status: string
  answer?: string
  citation?: string
  source_file?: string
  version?: number
  row_ref?: string
  price?: string
  conflicts?: PriceConflict[]
}

export interface HandoffItem {
  id: string
  customer: string
  question: string
  status: 'open' | 'claimed' | 'replied' | 'closed'
  assigned_to?: string
  reply?: string
  created_at: string
  updated_at: string
}

export interface GapItem {
  id: string
  question: string
  answer?: string
  status: 'pending' | 'published'
  updated_at: string
}

export async function listPriceEntries(cfg: ClientConfig): Promise<{ entries: PriceEntry[]; total: number }> {
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/chatbot/pricing/entries'), {
    headers: authHeaders(cfg),
  })
  return parseResponse(res)
}

export async function dryRunPriceSheet(
  cfg: ClientConfig,
  payload: { document_id: string; version: number; effective_from: string; as_of?: string; xlsx_base64: string },
): Promise<DryRunResponse> {
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/chatbot/pricing/dry-run'), {
    method: 'POST',
    headers: authHeaders(cfg, { 'Content-Type': 'application/json' }),
    body: JSON.stringify(payload),
  })
  return parseResponse(res)
}

export async function importPriceSheet(
  cfg: ClientConfig,
  payload: { document_id: string; version: number; effective_from: string; xlsx_base64: string },
): Promise<ImportPricingResponse> {
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/chatbot/pricing/import'), {
    method: 'POST',
    headers: authHeaders(cfg, { 'Content-Type': 'application/json' }),
    body: JSON.stringify(payload),
  })
  return parseResponse(res)
}

export async function resolvePriceQuery(cfg: ClientConfig, q: string, asOf?: string): Promise<ResolvePriceResponse> {
  const qs = new URLSearchParams({ q })
  if (asOf) qs.set('as_of', asOf)
  const res = await fetch(buildUrl(cfg.baseUrl, `/v1/chatbot/pricing/resolve?${qs.toString()}`), {
    headers: authHeaders(cfg),
  })
  return parseResponse(res)
}

export async function rollbackPriceVersion(
  cfg: ClientConfig,
  document_id: string,
  version: number,
): Promise<{ rolled_back: boolean }> {
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/chatbot/pricing/rollback'), {
    method: 'POST',
    headers: authHeaders(cfg, { 'Content-Type': 'application/json' }),
    body: JSON.stringify({ document_id, version }),
  })
  return parseResponse(res)
}

export async function listHandoffs(cfg: ClientConfig): Promise<{ items: HandoffItem[]; total: number }> {
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/chatbot/handoffs'), { headers: authHeaders(cfg) })
  return parseResponse(res)
}

export async function claimHandoff(cfg: ClientConfig, id: string): Promise<HandoffItem> {
  const res = await fetch(buildUrl(cfg.baseUrl, `/v1/chatbot/handoffs/${encodeURIComponent(id)}/claim`), {
    method: 'POST',
    headers: authHeaders(cfg),
  })
  return parseResponse(res)
}

export async function replyHandoff(cfg: ClientConfig, id: string, reply: string): Promise<HandoffItem> {
  const res = await fetch(buildUrl(cfg.baseUrl, `/v1/chatbot/handoffs/${encodeURIComponent(id)}/reply`), {
    method: 'POST',
    headers: authHeaders(cfg, { 'Content-Type': 'application/json' }),
    body: JSON.stringify({ reply }),
  })
  return parseResponse(res)
}

export async function closeHandoff(cfg: ClientConfig, id: string): Promise<HandoffItem> {
  const res = await fetch(buildUrl(cfg.baseUrl, `/v1/chatbot/handoffs/${encodeURIComponent(id)}/close`), {
    method: 'POST',
    headers: authHeaders(cfg),
  })
  return parseResponse(res)
}

export async function listGaps(cfg: ClientConfig): Promise<{ items: GapItem[]; total: number }> {
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/chatbot/gaps'), { headers: authHeaders(cfg) })
  return parseResponse(res)
}

export async function promoteGap(cfg: ClientConfig, id: string, answer: string): Promise<GapItem> {
  const res = await fetch(buildUrl(cfg.baseUrl, `/v1/chatbot/gaps/${encodeURIComponent(id)}/promote`), {
    method: 'POST',
    headers: authHeaders(cfg, { 'Content-Type': 'application/json' }),
    body: JSON.stringify({ answer }),
  })
  return parseResponse(res)
}
