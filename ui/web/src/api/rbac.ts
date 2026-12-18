import { authHeaders, buildUrl, type ClientConfig, parseResponse } from './http'
import type { OrgUnitRow, RecordAccessDecision, ResourceShareRow } from './types'

export async function getOrgUnits(
  cfg: ClientConfig,
): Promise<{ tenant_id: string; units: OrgUnitRow[] }> {
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/rbac/org-units'), {
    headers: authHeaders(cfg),
  })
  return parseResponse<{ tenant_id: string; units: OrgUnitRow[] }>(res)
}

export async function upsertOrgUnit(cfg: ClientConfig, unit: OrgUnitRow): Promise<OrgUnitRow> {
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/rbac/org-units'), {
    method: 'PUT',
    headers: authHeaders(cfg, { 'Content-Type': 'application/json' }),
    body: JSON.stringify(unit),
  })
  return parseResponse<OrgUnitRow>(res)
}

export async function deleteOrgUnit(cfg: ClientConfig, unitId: string): Promise<{ deleted: boolean }> {
  const res = await fetch(buildUrl(cfg.baseUrl, `/v1/rbac/org-units/${encodeURIComponent(unitId)}`), {
    method: 'DELETE',
    headers: authHeaders(cfg),
  })
  return parseResponse<{ deleted: boolean }>(res)
}

export async function getResourceShares(
  cfg: ClientConfig,
): Promise<{ tenant_id: string; shares: ResourceShareRow[] }> {
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/rbac/shares'), {
    headers: authHeaders(cfg),
  })
  return parseResponse<{ tenant_id: string; shares: ResourceShareRow[] }>(res)
}

export async function upsertResourceShare(
  cfg: ClientConfig,
  share: Omit<ResourceShareRow, 'share_id' | 'tenant_id' | 'granted_by' | 'created_at'> & { share_id?: string },
): Promise<ResourceShareRow> {
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/rbac/shares'), {
    method: 'POST',
    headers: authHeaders(cfg, { 'Content-Type': 'application/json' }),
    body: JSON.stringify(share),
  })
  return parseResponse<ResourceShareRow>(res)
}

export async function deleteResourceShare(cfg: ClientConfig, shareId: string): Promise<{ deleted: boolean }> {
  const res = await fetch(buildUrl(cfg.baseUrl, `/v1/rbac/shares/${encodeURIComponent(shareId)}`), {
    method: 'DELETE',
    headers: authHeaders(cfg),
  })
  return parseResponse<{ deleted: boolean }>(res)
}

export async function explainRecordAccess(
  cfg: ClientConfig,
  payload: {
    resource_type: string
    resource_id: string
    required_cap?: string
    required_level?: string
    owner_id?: string
    actor_org_path?: string
    owner_org_path?: string
    subordinate_access?: string
  },
): Promise<RecordAccessDecision> {
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/rbac/explain'), {
    method: 'POST',
    headers: authHeaders(cfg, { 'Content-Type': 'application/json' }),
    body: JSON.stringify(payload),
  })
  return parseResponse<RecordAccessDecision>(res)
}
