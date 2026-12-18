import { authHeaders, buildUrl, type ClientConfig, parseResponse } from './http'
import type { WorkspaceMemberRow, WorkspaceRow } from './types'

export async function getWorkspaces(
  cfg: ClientConfig,
): Promise<{ tenant_id: string; workspaces: WorkspaceRow[] }> {
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/workspaces'), { headers: authHeaders(cfg) })
  return parseResponse<{ tenant_id: string; workspaces: WorkspaceRow[] }>(res)
}

export async function saveWorkspace(cfg: ClientConfig, ws: WorkspaceRow): Promise<WorkspaceRow> {
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/workspaces'), {
    method: 'POST',
    headers: authHeaders(cfg, { 'Content-Type': 'application/json' }),
    body: JSON.stringify(ws),
  })
  return parseResponse<WorkspaceRow>(res)
}

export async function deleteWorkspace(cfg: ClientConfig, workspaceId: string): Promise<{ deleted: boolean }> {
  const res = await fetch(buildUrl(cfg.baseUrl, `/v1/workspaces/${encodeURIComponent(workspaceId)}`), {
    method: 'DELETE',
    headers: authHeaders(cfg),
  })
  return parseResponse<{ deleted: boolean }>(res)
}

export async function getWorkspaceMembers(
  cfg: ClientConfig,
  workspaceId: string,
): Promise<{ workspace_id: string; members: WorkspaceMemberRow[]; available_roles?: string[] }> {
  const res = await fetch(buildUrl(cfg.baseUrl, `/v1/workspaces/${encodeURIComponent(workspaceId)}/members`), {
    headers: authHeaders(cfg),
  })
  return parseResponse<{ workspace_id: string; members: WorkspaceMemberRow[]; available_roles?: string[] }>(res)
}

export async function saveWorkspaceMember(
  cfg: ClientConfig,
  workspaceId: string,
  member: WorkspaceMemberRow,
): Promise<WorkspaceMemberRow> {
  const res = await fetch(buildUrl(cfg.baseUrl, `/v1/workspaces/${encodeURIComponent(workspaceId)}/members`), {
    method: 'PUT',
    headers: authHeaders(cfg, { 'Content-Type': 'application/json' }),
    body: JSON.stringify(member),
  })
  return parseResponse<WorkspaceMemberRow>(res)
}

export async function deleteWorkspaceMember(
  cfg: ClientConfig,
  workspaceId: string,
  sub: string,
): Promise<{ deleted: boolean }> {
  const res = await fetch(
    buildUrl(cfg.baseUrl, `/v1/workspaces/${encodeURIComponent(workspaceId)}/members/${encodeURIComponent(sub)}`),
    { method: 'DELETE', headers: authHeaders(cfg) },
  )
  return parseResponse<{ deleted: boolean }>(res)
}
