import type {
  AuthMeResponse,
  DelegateRequest,
  DelegateResponse,
  HealthResponse,
} from './types'
import { authHeaders, buildUrl, type ClientConfig, parseResponse } from './http'

export async function getHealth(baseUrl: string): Promise<HealthResponse> {
  const res = await fetch(buildUrl(baseUrl, '/healthz'))
  return parseResponse<HealthResponse>(res)
}

export async function getAuthMe(cfg: ClientConfig): Promise<AuthMeResponse> {
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/auth/me'), {
    headers: authHeaders({ ...cfg, workspaceHint: '' }),
  })
  return parseResponse<AuthMeResponse>(res)
}

export interface ModuleNavItem {
  id: string
  label: string
  path: string
  icon?: string
  required_caps?: string[]
}

export interface ModuleManifest {
  name: string
  label: string
  routes: string[]
  nav_items: ModuleNavItem[]
  required_caps: string[]
}

export interface CapabilitiesResponse {
  tenant_id: string
  enabled_modules: string[]
  modules: ModuleManifest[]
  principal_capabilities: string[]
  generated_at?: string
}

export async function getCapabilities(cfg: ClientConfig): Promise<CapabilitiesResponse> {
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/capabilities'), {
    headers: authHeaders({ ...cfg, workspaceHint: '' }),
  })
  return parseResponse<CapabilitiesResponse>(res)
}

export async function postDelegate(
  cfg: ClientConfig,
  req: DelegateRequest,
): Promise<DelegateResponse> {
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/auth/delegate'), {
    method: 'POST',
    headers: authHeaders(cfg, { 'Content-Type': 'application/json' }),
    body: JSON.stringify(req),
  })
  return parseResponse<DelegateResponse>(res)
}

export async function postRevokeDelegation(
  cfg: ClientConfig,
  delegationId: string,
): Promise<Record<string, unknown>> {
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/auth/delegate/revoke'), {
    method: 'POST',
    headers: authHeaders(cfg, { 'Content-Type': 'application/json' }),
    body: JSON.stringify({ delegation_id: delegationId }),
  })
  return parseResponse<Record<string, unknown>>(res)
}

export interface TenantMemberRow {
  tenant_id: string
  sso_sub: string
  workspace_id: string
  roles: string[]
  entity_scope: string
  org_unit_path?: string
  status: 'active' | 'suspended'
  updated_by?: string
  updated_at: string
}

export async function getTenantMembers(
  cfg: ClientConfig,
): Promise<{ tenant_id: string; members: TenantMemberRow[]; available_roles?: string[] }> {
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/members'), { headers: authHeaders(cfg) })
  return parseResponse<{ tenant_id: string; members: TenantMemberRow[]; available_roles?: string[] }>(res)
}

export async function putTenantMember(
  cfg: ClientConfig,
  member: Pick<TenantMemberRow, 'sso_sub' | 'roles' | 'entity_scope' | 'status'> & { org_unit_path?: string },
): Promise<TenantMemberRow> {
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/members'), {
    method: 'PUT',
    headers: authHeaders(cfg, { 'Content-Type': 'application/json' }),
    body: JSON.stringify(member),
  })
  return parseResponse<TenantMemberRow>(res)
}

export async function deleteTenantMember(
  cfg: ClientConfig,
  sub: string,
): Promise<{ deleted: boolean; sso_sub: string }> {
  const res = await fetch(buildUrl(cfg.baseUrl, `/v1/members/${encodeURIComponent(sub)}`), {
    method: 'DELETE',
    headers: authHeaders(cfg),
  })
  return parseResponse<{ deleted: boolean; sso_sub: string }>(res)
}

export async function postRevokeSubjectSessions(
  cfg: ClientConfig,
  subject: string,
): Promise<{ subject: string; revoked_at: string; enforced: boolean }> {
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/auth/sessions/revoke'), {
    method: 'POST',
    headers: authHeaders(cfg, { 'Content-Type': 'application/json' }),
    body: JSON.stringify({ subject }),
  })
  return parseResponse<{ subject: string; revoked_at: string; enforced: boolean }>(res)
}

export interface BYOKKeyMeta {
  provider: string
  label: string
  last4: string
  fingerprint: string
  updated_by?: string
  updated_at: string
}

export async function getByokKeys(
  cfg: ClientConfig,
): Promise<{ tenant_id: string; kek_enabled: boolean; keys: BYOKKeyMeta[] }> {
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/byok/keys'), { headers: authHeaders(cfg) })
  return parseResponse<{ tenant_id: string; kek_enabled: boolean; keys: BYOKKeyMeta[] }>(res)
}

export async function postByokKey(
  cfg: ClientConfig,
  req: { provider: string; label: string; api_key: string },
): Promise<BYOKKeyMeta> {
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/byok/keys'), {
    method: 'POST',
    headers: authHeaders(cfg, { 'Content-Type': 'application/json' }),
    body: JSON.stringify(req),
  })
  return parseResponse<BYOKKeyMeta>(res)
}

export async function deleteByokKey(
  cfg: ClientConfig,
  provider: string,
): Promise<{ deleted: boolean; provider: string }> {
  const res = await fetch(buildUrl(cfg.baseUrl, `/v1/byok/keys/${encodeURIComponent(provider)}`), {
    method: 'DELETE',
    headers: authHeaders(cfg),
  })
  return parseResponse<{ deleted: boolean; provider: string }>(res)
}

export interface AgentKeyMeta {
  id: string
  tenant_id: string
  owner_sub: string
  name: string
  key_prefix: string
  scopes: string[]
  created_at: string
  revoked_at?: string
}

export interface CreatedAgentKey extends AgentKeyMeta {
  api_key: string
}

export async function getAgentKeys(
  cfg: ClientConfig,
): Promise<{ tenant_id: string; keys: AgentKeyMeta[] }> {
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/agent-keys'), { headers: authHeaders(cfg) })
  return parseResponse<{ tenant_id: string; keys: AgentKeyMeta[] }>(res)
}

export async function postCreateAgentKey(
  cfg: ClientConfig,
  req: { name: string; scopes: string[] },
): Promise<CreatedAgentKey> {
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/agent-keys'), {
    method: 'POST',
    headers: authHeaders(cfg, { 'Content-Type': 'application/json' }),
    body: JSON.stringify(req),
  })
  return parseResponse<CreatedAgentKey>(res)
}

export async function deleteAgentKey(
  cfg: ClientConfig,
  id: string,
): Promise<{ revoked: boolean; id: string }> {
  const res = await fetch(buildUrl(cfg.baseUrl, `/v1/agent-keys/${encodeURIComponent(id)}`), {
    method: 'DELETE',
    headers: authHeaders(cfg),
  })
  return parseResponse<{ revoked: boolean; id: string }>(res)
}
