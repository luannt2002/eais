import { create } from 'zustand'
import type { AskResponse, IngestJob } from '../api/types'

export interface DecodedJwtClaims {
  sub?: string
  iss?: string
  aud?: string | string[]
  exp?: number
  tenant_id?: string
  roles?: string[]
  [key: string]: unknown
}

export interface AskTurn {
  id: string
  question: string
  askedAt: string
  latencyMs: number
  response?: AskResponse
  error?: string
  fault?: string
}

interface SessionState {
  baseUrl: string
  ssoPortalUrl: string
  token: string
  tenantHint: string
  workspaceHint: string
  rememberMe: boolean
  recentJobs: IngestJob[]
  askHistory: AskTurn[]
  setBaseUrl: (url: string) => void
  setSsoPortalUrl: (url: string) => void
  setToken: (token: string) => void
  setTenantHint: (hint: string) => void
  setWorkspaceHint: (hint: string) => void
  setRememberMe: (remember: boolean) => void
  logout: () => void
  addJob: (job: IngestJob) => void
  addAskTurn: (turn: AskTurn) => void
  clearHistory: () => void
}

const STORAGE_KEY = 'eais_console_session_v1'
const SSO_PKCE_KEY = 'eais_sso_pkce_v1'
const DEFAULT_SSO_PORTAL = (import.meta.env.VITE_SSO_PORTAL_URL || '').trim()
const DEFAULT_SSO_AUTHORIZE_URL = (import.meta.env.VITE_SSO_AUTHORIZE_URL || '').trim()
const DEFAULT_SSO_TOKEN_URL = (import.meta.env.VITE_SSO_TOKEN_URL || '').trim()
const DEFAULT_SSO_CLIENT_ID = (import.meta.env.VITE_SSO_CLIENT_ID || '').trim()
const DEFAULT_SSO_SCOPE = (import.meta.env.VITE_SSO_SCOPE || 'openid profile email').trim()

interface StoredPkce {
  state: string
  codeVerifier: string
  portalUrl: string
}

function toBase64Url(bytes: Uint8Array): string {
  let binary = ''
  for (let i = 0; i < bytes.length; i++) {
    binary += String.fromCharCode(bytes[i] ?? 0)
  }
  return btoa(binary).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '')
}

function randomBase64Url(byteLength: number): string {
  const bytes = new Uint8Array(byteLength)
  crypto.getRandomValues(bytes)
  return toBase64Url(bytes)
}

async function pkceChallengeS256(verifier: string): Promise<string> {
  const data = new TextEncoder().encode(verifier)
  const digest = await crypto.subtle.digest('SHA-256', data)
  return toBase64Url(new Uint8Array(digest))
}

function resolveAuthorizeUrl(portalUrl: string): string {
  if (DEFAULT_SSO_AUTHORIZE_URL) return DEFAULT_SSO_AUTHORIZE_URL
  const clean = portalUrl.trim().replace(/\/+$/, '') || DEFAULT_SSO_PORTAL.replace(/\/+$/, '')
  return clean ? `${clean}/authorize` : ''
}

function resolveTokenUrl(portalUrl: string): string {
  if (DEFAULT_SSO_TOKEN_URL) return DEFAULT_SSO_TOKEN_URL
  const clean = portalUrl.trim().replace(/\/+$/, '') || DEFAULT_SSO_PORTAL.replace(/\/+$/, '')
  return clean ? `${clean}/token` : ''
}

type PersistedSession = Pick<SessionState, 'baseUrl' | 'ssoPortalUrl' | 'token' | 'tenantHint' | 'workspaceHint' | 'rememberMe'>

function loadPersisted(): PersistedSession {
  try {
    const fromLocal = localStorage.getItem(STORAGE_KEY)
    const raw = fromLocal || sessionStorage.getItem(STORAGE_KEY)
    if (!raw) {
      return {
        baseUrl: import.meta.env.VITE_API_BASE_URL || '',
        ssoPortalUrl: DEFAULT_SSO_PORTAL,
        token: '',
        tenantHint: '',
        workspaceHint: '',
        rememberMe: false,
      }
    }
    const parsed = JSON.parse(raw) as Partial<PersistedSession>
    return {
      baseUrl: typeof parsed.baseUrl === 'string' ? parsed.baseUrl : '',
      ssoPortalUrl: typeof parsed.ssoPortalUrl === 'string' && parsed.ssoPortalUrl ? parsed.ssoPortalUrl : DEFAULT_SSO_PORTAL,
      token: typeof parsed.token === 'string' ? parsed.token : '',
      tenantHint: typeof parsed.tenantHint === 'string' ? parsed.tenantHint : '',
      workspaceHint: typeof parsed.workspaceHint === 'string' ? parsed.workspaceHint : '',
      rememberMe: typeof parsed.rememberMe === 'boolean' ? parsed.rememberMe : Boolean(fromLocal),
    }
  } catch {
    return { baseUrl: '', ssoPortalUrl: DEFAULT_SSO_PORTAL, token: '', tenantHint: '', workspaceHint: '', rememberMe: false }
  }
}

function persist(data: PersistedSession) {
  try {
    const raw = JSON.stringify(data)
    if (data.rememberMe) {
      localStorage.setItem(STORAGE_KEY, raw)
      sessionStorage.removeItem(STORAGE_KEY)
    } else {
      sessionStorage.setItem(STORAGE_KEY, raw)
      localStorage.removeItem(STORAGE_KEY)
    }
  } catch {
    // Ignore storage quota errors in restricted browsers.
  }
}

export async function startSsoLogin(ssoPortalUrl: string): Promise<void> {
  const authorizeUrl = resolveAuthorizeUrl(ssoPortalUrl)
  if (!authorizeUrl) {
    throw new Error('Chưa cấu hình VITE_SSO_PORTAL_URL (URL cổng SSO thật).')
  }
  const state = randomBase64Url(16)
  const codeVerifier = randomBase64Url(32)
  const codeChallenge = await pkceChallengeS256(codeVerifier)
  const pkce: StoredPkce = {
    state,
    codeVerifier,
    portalUrl: ssoPortalUrl.trim().replace(/\/+$/, '') || DEFAULT_SSO_PORTAL.replace(/\/+$/, ''),
  }
  sessionStorage.setItem(SSO_PKCE_KEY, JSON.stringify(pkce))
  const redirectUri = `${window.location.origin}/auth/callback`
  const params = new URLSearchParams({
    response_type: 'code',
    redirect_uri: redirectUri,
    state,
    code_challenge: codeChallenge,
    code_challenge_method: 'S256',
  })
  if (DEFAULT_SSO_CLIENT_ID) {
    params.set('client_id', DEFAULT_SSO_CLIENT_ID)
  }
  if (DEFAULT_SSO_SCOPE) {
    params.set('scope', DEFAULT_SSO_SCOPE)
  }
  const parsedAuth = new URL(authorizeUrl)
  if (parsedAuth.protocol !== 'https:' && parsedAuth.protocol !== 'http:') {
    throw new Error('URL đăng nhập SSO phải dùng giao thức http hoặc https')
  }
  window.location.assign(`${authorizeUrl}?${params.toString()}`)
}

export interface SsoExchangeResult {
  accessToken: string
  rememberMe?: boolean
}

export async function exchangeSsoCode(code: string, receivedState: string): Promise<SsoExchangeResult> {
  const raw = sessionStorage.getItem(SSO_PKCE_KEY)
  sessionStorage.removeItem(SSO_PKCE_KEY)
  if (!raw) {
    throw new Error('Phiên xác thực PKCE không tồn tại hoặc đã hết hạn. Vui lòng đăng nhập lại.')
  }
  let stored: StoredPkce
  try {
    stored = JSON.parse(raw) as StoredPkce
  } catch {
    throw new Error('Dữ liệu phiên PKCE không hợp lệ. Vui lòng đăng nhập lại.')
  }
  if (!stored.state || !receivedState || stored.state !== receivedState) {
    throw new Error('Tham số state chống CSRF không khớp. Vui lòng đăng nhập lại.')
  }
  const tokenUrl = resolveTokenUrl(stored.portalUrl)
  if (!tokenUrl) {
    throw new Error('Chưa cấu hình URL đổi mã xác thực (VITE_SSO_TOKEN_URL hoặc VITE_SSO_PORTAL_URL).')
  }
  const body = new URLSearchParams({
    grant_type: 'authorization_code',
    code,
    redirect_uri: `${window.location.origin}/auth/callback`,
    code_verifier: stored.codeVerifier,
  })
  if (DEFAULT_SSO_CLIENT_ID) {
    body.set('client_id', DEFAULT_SSO_CLIENT_ID)
  }
  const res = await fetch(tokenUrl, {
    method: 'POST',
    headers: { 'Content-Type': 'application/x-www-form-urlencoded' },
    body: body.toString(),
    signal: AbortSignal.timeout(10000),
  })
  const payload = (await res.json().catch(() => ({}))) as {
    access_token?: string
    remember_me?: boolean
    error?: string
    error_description?: string
  }
  if (!res.ok || !payload.access_token) {
    throw new Error(
      payload.error_description ||
        payload.error ||
        `Không thể đổi mã xác thực tại cổng SSO (HTTP ${res.status}).`,
    )
  }
  return {
    accessToken: payload.access_token.trim(),
    rememberMe: typeof payload.remember_me === 'boolean' ? payload.remember_me : undefined,
  }
}

export function isTokenExpired(rawToken: string): boolean {
  const claims = decodeJwtPayload(rawToken)
  if (!claims) return true
  if (typeof claims.exp !== 'number') return false
  return claims.exp * 1000 <= Date.now()
}

export function decodeJwtPayload(rawToken: string): DecodedJwtClaims | null {
  const token = rawToken.trim().replace(/^Bearer\s+/i, '')
  const parts = token.split('.')
  if (parts.length !== 3 || !parts[1]) return null
  try {
    const base64 = parts[1].replace(/-/g, '+').replace(/_/g, '/')
    const padded = base64.padEnd(base64.length + ((4 - (base64.length % 4)) % 4), '=')
    const json = atob(padded)
    return JSON.parse(json) as DecodedJwtClaims
  } catch {
    return null
  }
}

const rawInitial = loadPersisted()
const devAutoToken = import.meta.env.DEV ? String(import.meta.env.VITE_DEV_AUTO_TOKEN || '').trim() : ''
const devAutoTenant = import.meta.env.DEV ? String(import.meta.env.VITE_DEV_AUTO_TENANT || '').trim() : ''
const initial =
  !rawInitial.token && devAutoToken
    ? { ...rawInitial, token: devAutoToken, tenantHint: rawInitial.tenantHint || devAutoTenant }
    : rawInitial

export const useSessionStore = create<SessionState>((set, get) => ({
  baseUrl: initial.baseUrl,
  ssoPortalUrl: initial.ssoPortalUrl,
  token: initial.token,
  tenantHint: initial.tenantHint,
  workspaceHint: initial.workspaceHint,
  rememberMe: initial.rememberMe,
  recentJobs: [],
  askHistory: [],
  setBaseUrl: (baseUrl) => {
    set({ baseUrl })
    persist({ baseUrl, ssoPortalUrl: get().ssoPortalUrl, token: get().token, tenantHint: get().tenantHint, workspaceHint: get().workspaceHint, rememberMe: get().rememberMe })
  },
  setSsoPortalUrl: (ssoPortalUrl) => {
    set({ ssoPortalUrl })
    persist({ baseUrl: get().baseUrl, ssoPortalUrl, token: get().token, tenantHint: get().tenantHint, workspaceHint: get().workspaceHint, rememberMe: get().rememberMe })
  },
  setToken: (token) => {
    const prevClaims = decodeJwtPayload(get().token)
    const nextClaims = decodeJwtPayload(token)
    const sameUser = Boolean(prevClaims?.sub && nextClaims?.sub && prevClaims.sub === nextClaims.sub)
    const nextTenant = sameUser ? get().tenantHint : String(nextClaims?.tenant_id || '')
    const nextWorkspace = sameUser ? get().workspaceHint : ''
    set({
      token,
      tenantHint: nextTenant,
      workspaceHint: nextWorkspace,
      ...(sameUser ? {} : { askHistory: [], recentJobs: [] }),
    })
    persist({
      baseUrl: get().baseUrl,
      ssoPortalUrl: get().ssoPortalUrl,
      token,
      tenantHint: nextTenant,
      workspaceHint: nextWorkspace,
      rememberMe: get().rememberMe,
    })
  },
  setTenantHint: (tenantHint) => {
    const prev = get().tenantHint
    const nextWorkspace = prev !== tenantHint ? '' : get().workspaceHint
    set(prev !== tenantHint ? { tenantHint, workspaceHint: nextWorkspace, askHistory: [], recentJobs: [] } : { tenantHint })
    persist({ baseUrl: get().baseUrl, ssoPortalUrl: get().ssoPortalUrl, token: get().token, tenantHint, workspaceHint: nextWorkspace, rememberMe: get().rememberMe })
  },
  setWorkspaceHint: (workspaceHint) => {
    const clean = workspaceHint.trim()
    const prev = get().workspaceHint
    set(prev !== clean ? { workspaceHint: clean, askHistory: [], recentJobs: [] } : { workspaceHint: clean })
    persist({ baseUrl: get().baseUrl, ssoPortalUrl: get().ssoPortalUrl, token: get().token, tenantHint: get().tenantHint, workspaceHint: clean, rememberMe: get().rememberMe })
  },
  setRememberMe: (rememberMe) => {
    set({ rememberMe })
    persist({ baseUrl: get().baseUrl, ssoPortalUrl: get().ssoPortalUrl, token: get().token, tenantHint: get().tenantHint, workspaceHint: get().workspaceHint, rememberMe })
  },
  logout: () => {
    const apiBase = get().baseUrl.trim().replace(/\/+$/, '')
    set({ token: '', tenantHint: '', workspaceHint: '', askHistory: [], recentJobs: [] })
    try {
      localStorage.removeItem(STORAGE_KEY)
      sessionStorage.removeItem(STORAGE_KEY)
      void fetch(`${apiBase}/v1/auth/logout`, { method: 'POST', credentials: 'include' }).catch(() => {})
    } catch {
      // ignore
    }
  },
  addJob: (job) =>
    set((state) => ({
      recentJobs: [job, ...state.recentJobs.filter((j) => j.job_id !== job.job_id)].slice(0, 25),
    })),
  addAskTurn: (turn) =>
    set((state) => ({
      askHistory: [turn, ...state.askHistory].slice(0, 30),
    })),
  clearHistory: () => set({ askHistory: [], recentJobs: [] }),
}))
