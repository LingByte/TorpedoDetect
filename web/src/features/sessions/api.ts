import { apiRequest } from '@/lib/api'

export type SessionStatus =
  | 'unknown'
  | 'ready'
  | 'busy'
  | 'need_login'
  | 'need_verify'
  | 'cooldown'
  | 'disabled'
  | 'error'

export type Session = {
  id: string
  name: string
  profileDir: string
  enabled: boolean
  status: SessionStatus
  priority: number
  platformUserId?: string
  nick?: string
  needVerify: boolean
  verifyUrl?: string
  cooldownUntil?: string
  loggedIn: boolean
  browserOk: boolean
  lastHealthAt?: string
  lastError?: string
  lastUsedAt?: string
  useCount: number
  headlessOverride?: boolean | null
  remark?: string
  createdAt?: string
  updatedAt?: string
}

export type CreateSessionInput = {
  /** 可选别名；不传则扫码成功后用闲鱼昵称 */
  name?: string
  remark?: string
}

export type UpdateSessionInput = {
  name?: string
  enabled?: boolean
  status?: SessionStatus
  remark?: string
}

export type LoginQRResult = {
  sessionId: string
  /** waiting_scan | scanned | confirming | confirmed | expired | failed | cancelled | idle */
  status: string
  phase?: string
  qrPngBase64?: string
  qrPath?: string
  timeoutSec: number
  elapsedSec?: number
  remainSec?: number
  message?: string
}

export function sessionDisplayName(s: Session) {
  if (s.name && s.name !== '待登录') return s.name
  if (s.nick) return s.nick
  if (s.platformUserId) return s.platformUserId
  return '待登录'
}

export function listSessions(params?: {
  status?: string
  enabled?: string
  page?: number
  size?: number
}) {
  const qs = new URLSearchParams()
  if (params?.status) qs.set('status', params.status)
  if (params?.enabled) qs.set('enabled', params.enabled)
  if (params?.page) qs.set('page', String(params.page))
  if (params?.size) qs.set('size', String(params.size))
  const q = qs.toString()
  return apiRequest<{ list: Session[]; total: number }>(
    `/api/v1/sessions${q ? `?${q}` : ''}`
  )
}

export function createSession(input: CreateSessionInput = {}) {
  return apiRequest<Session>('/api/v1/sessions', {
    method: 'POST',
    body: input,
  })
}

export function getSession(id: string) {
  return apiRequest<Session>(`/api/v1/sessions/${id}`)
}

export function updateSession(id: string, input: UpdateSessionInput) {
  return apiRequest<Session>(`/api/v1/sessions/${id}`, {
    method: 'PATCH',
    body: input,
  })
}

export function deleteSession(id: string) {
  return apiRequest<void>(`/api/v1/sessions/${id}`, { method: 'DELETE' })
}

export function startSessionQRLogin(id: string, timeoutSec = 180) {
  return apiRequest<LoginQRResult>(`/api/v1/sessions/${id}/login/qr`, {
    method: 'POST',
    body: { timeoutSec },
  })
}

export function getSessionQRLogin(id: string) {
  return apiRequest<LoginQRResult>(`/api/v1/sessions/${id}/login/qr`)
}

export function cancelSessionQRLogin(id: string) {
  return apiRequest<LoginQRResult>(`/api/v1/sessions/${id}/login/qr/cancel`, {
    method: 'POST',
  })
}

export type HealthCheckResult = {
  sessionId: string
  status: 'checking' | 'done' | 'failed' | 'idle'
  message?: string
}

/** 异步探活：立即返回，后台跑浏览器探活 */
export function startSessionHealth(id: string) {
  return apiRequest<HealthCheckResult>(`/api/v1/sessions/${id}/health`, {
    method: 'POST',
  })
}

export function getSessionHealth(id: string) {
  return apiRequest<HealthCheckResult>(`/api/v1/sessions/${id}/health`)
}

export async function waitSessionHealth(
  id: string,
  opts?: { intervalMs?: number; timeoutMs?: number }
) {
  const intervalMs = opts?.intervalMs ?? 1500
  const timeoutMs = opts?.timeoutMs ?? 120_000
  const started = Date.now()
  while (Date.now() - started < timeoutMs) {
    const st = await getSessionHealth(id)
    if (st.status === 'done' || st.status === 'failed') {
      return st
    }
    await new Promise((r) => setTimeout(r, intervalMs))
  }
  return {
    sessionId: id,
    status: 'failed' as const,
    message: '探活超时',
  }
}
