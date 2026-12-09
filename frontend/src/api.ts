const TOKEN_KEY = 'mc_token'

export function getToken(): string {
  return localStorage.getItem(TOKEN_KEY) || ''
}

export function setToken(token: string | null) {
  if (token) localStorage.setItem(TOKEN_KEY, token)
  else localStorage.removeItem(TOKEN_KEY)
}

export class ApiError extends Error {
  status: number
  constructor(status: number, message: string) {
    super(message)
    this.status = status
  }
}

function qs(query?: Record<string, unknown>): string {
  if (!query) return ''
  const p = new URLSearchParams()
  for (const [k, v] of Object.entries(query)) {
    if (v === undefined || v === null || v === '') continue
    p.set(k, String(v))
  }
  const s = p.toString()
  return s ? `?${s}` : ''
}

async function request<T>(method: string, path: string, body?: unknown, query?: Record<string, unknown>): Promise<T> {
  const headers: Record<string, string> = {}
  const token = getToken()
  if (token) headers.Authorization = `Bearer ${token}`
  if (body !== undefined) headers['Content-Type'] = 'application/json'

  const res = await fetch(path + qs(query), {
    method,
    headers,
    body: body === undefined ? undefined : JSON.stringify(body),
  })

  if (res.status === 401) {
    setToken(null)
    if (!location.hash.startsWith('#/login')) location.hash = '#/login'
    throw new ApiError(401, '登录已过期')
  }

  const text = await res.text()
  let payload: any = null
  try {
    payload = text ? JSON.parse(text) : null
  } catch {
    throw new ApiError(res.status, text || '响应格式错误')
  }

  if (!res.ok) throw new ApiError(res.status, payload?.message || `请求失败 (${res.status})`)
  return (payload?.data ?? payload) as T
}

export const api = {
  get: <T>(path: string, query?: Record<string, unknown>) => request<T>('GET', path, undefined, query),
  post: <T>(path: string, body?: unknown) => request<T>('POST', path, body),
  put: <T>(path: string, body?: unknown) => request<T>('PUT', path, body),
  del: <T>(path: string) => request<T>('DELETE', path),
}

// ---------------- 类型 ----------------
export interface Report {
  device_id: string
  ts: string
  light1: number | null
  light2: number | null
  light1_adc: number | null
  light2_adc: number | null
  aqi: number | null
  temperature: number | null
  humidity: number | null
  pressure: number | null
  presence: boolean | null
  fan_rpm: number | null
}

export interface Device {
  id: string
  name: string
  location: string
  model: string
  firmware: string
  online: boolean
  last_seen: string | null
  created_at: string
}

export interface ActuatorState {
  device_id: string
  ts: string
  led1: number | null
  led2: number | null
  led3: number | null
  fan_percent: number | null
  fan_rpm: number | null
  servo_angle: number | null
  buzzer: boolean | null
  manual: boolean
  ai_decision?: boolean
  updated_at: string
}

export interface DeviceStatus extends Device {
  latest: Report | null
  actuator: ActuatorState | null
}

export interface Point { t: number; v: number | null }

export interface Threshold {
  id: number
  metric: string
  min_value: number | null
  max_value: number | null
  duration_sec: number
  enabled: boolean
}

export interface User {
  id: number
  username: string
  display_name: string
  email: string
  role: 'admin' | 'operator' | 'viewer'
  permissions: string[]
  disabled: boolean
  created_at: string
}

export interface OIDCConfig {
  enabled: boolean
  issuer: string
  client_id: string
  client_secret?: string
  redirect_url: string
  scopes: string
}

export interface OperationLog {
  id: number
  user_id: number | null
  username: string
  action: string
  target: string
  detail: Record<string, unknown> | null
  ip: string
  ts: string
}

export interface AlarmLog {
  id: number
  device_id: string
  metric: string
  level: string
  value: number | null
  threshold_min: number | null
  threshold_max: number | null
  message: string
  resolved: boolean
  ts: string
}

export interface ActuatorLog {
  id: number
  device_id: string
  ts: string
  source: string
  operator: string
  command: Record<string, unknown>
  result: 'sent' | 'acked' | 'failed'
  command_id?: string
  ack_at?: string | null
  latency_ms?: number | null
  error?: string
}
