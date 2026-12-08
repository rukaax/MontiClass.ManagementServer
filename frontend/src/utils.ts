/* ============================================================
   MontiClass · 前端通用工具
   时间统一按东八区展示；指标元信息集中在这里，避免各页面各写一套
   ============================================================ */

import type { Report, Threshold } from './api'

export interface MetricMeta {
  key: string
  label: string
  short: string
  unit: string
  icon: string
  color: string
  chart: string
  chartDark: string
  digits: number
  min?: number
  max?: number
}

export const METRICS: MetricMeta[] = [
  { key: 'temperature', label: '空气温度', short: '温度', unit: '℃', icon: 'fa-temperature-half', color: 'var(--c-temp)', chart: '#d9542f', chartDark: '#ff9c7a', digits: 1 },
  { key: 'humidity', label: '空气湿度', short: '湿度', unit: '%', icon: 'fa-droplet', color: 'var(--c-hum)', chart: '#1f6fb2', chartDark: '#8ec4f0', digits: 0, min: 0, max: 100 },
  { key: 'aqi', label: '空气质量', short: 'AQI', unit: 'AQI', icon: 'fa-wind', color: 'var(--c-aqi)', chart: '#2e8b57', chartDark: '#7fd3ab', digits: 0 },
  { key: 'pressure', label: '大气压', short: '气压', unit: 'hPa', icon: 'fa-gauge-high', color: 'var(--c-pressure)', chart: '#6d5bd0', chartDark: '#b9a7ff', digits: 1 },
  { key: 'light1', label: '光照强度', short: '光照', unit: '%', icon: 'fa-sun', color: 'var(--c-light)', chart: '#b07a00', chartDark: '#f0c464', digits: 0, min: 0, max: 100 },
]

export const EXTRA_METRICS: MetricMeta[] = [
  ...METRICS,
  { key: 'light2', label: '辅助光照', short: '光照 2', unit: '%', icon: 'fa-sun', color: 'var(--c-light)', chart: '#8a6d3b', chartDark: '#e0c489', digits: 0, min: 0, max: 100 },
  { key: 'fan_rpm', label: '风扇转速', short: '风扇', unit: 'rpm', icon: 'fa-fan', color: 'var(--c-fan)', chart: '#5b6b8c', chartDark: '#a9b8d8', digits: 0 },
  { key: 'presence', label: '人体存在', short: '人体', unit: '', icon: 'fa-person-circle-check', color: 'var(--c-presence)', chart: '#6750a4', chartDark: '#c7b8f5', digits: 0 },
]

export function metricMeta(key: string): MetricMeta {
  return EXTRA_METRICS.find((m) => m.key === key) || {
    key, label: key, short: key, unit: '', icon: 'fa-chart-line', color: 'var(--primary)', chart: '#2f6fed', chartDark: '#9db8ff', digits: 1,
  }
}

export function metricValue(r: Report | null | undefined, key: string): number | null {
  if (!r) return null
  const v = (r as any)[key]
  if (v === null || v === undefined) return null
  if (typeof v === 'boolean') return v ? 1 : 0
  return Number(v)
}

/* ---------------- 数字 ---------------- */

export function fmtNum(v: number | null | undefined, digits = 1): string {
  if (v === null || v === undefined || Number.isNaN(Number(v))) return '--'
  return Number(v).toFixed(digits)
}

export function pct(v: number | null | undefined): string {
  return v === null || v === undefined ? '--' : `${Math.round(Number(v))}%`
}

/* ---------------- 时间（固定 Asia/Shanghai） ---------------- */

export const TZ = 'Asia/Shanghai'
const TZ_OFFSET_H = 8
const dtf = new Intl.DateTimeFormat('sv-SE', {
  timeZone: TZ,
  year: 'numeric', month: '2-digit', day: '2-digit',
  hour: '2-digit', minute: '2-digit', second: '2-digit',
  hour12: false,
})

function wallClock(value: string | number | Date | null | undefined): string {
  if (!value) return ''
  const d = value instanceof Date ? value : new Date(value)
  if (Number.isNaN(d.getTime())) return ''
  return dtf.format(d)
}

export function fmtTime(value: string | number | Date | null | undefined, withSeconds = true): string {
  const s = wallClock(value)
  if (!s) return '--'
  return withSeconds ? s : s.slice(0, 16)
}

export function fmtClock(value: string | number | Date | null | undefined): string {
  const s = wallClock(value)
  return s ? s.slice(11) : '--'
}

export function fmtDay(value: string | number | Date | null | undefined): string {
  const s = wallClock(value)
  return s ? s.slice(0, 10) : '--'
}

export function relTime(value: string | number | Date | null | undefined): string {
  if (!value) return '从未'
  const d = new Date(value)
  const diff = (Date.now() - d.getTime()) / 1000
  if (Number.isNaN(diff)) return '--'
  if (diff < 0) return '刚刚'
  if (diff < 10) return '刚刚'
  if (diff < 60) return `${Math.floor(diff)} 秒前`
  if (diff < 3600) return `${Math.floor(diff / 60)} 分钟前`
  if (diff < 86400) return `${Math.floor(diff / 3600)} 小时前`
  if (diff < 86400 * 30) return `${Math.floor(diff / 86400)} 天前`
  return fmtTime(value, false)
}

export function toInputValue(date: Date | string | number): string {
  const s = wallClock(date)
  return s ? s.slice(0, 16).replace(' ', 'T') : ''
}

export function fromInputValue(value: string): string | null {
  if (!value) return null
  const m = /^(\d{4})-(\d{2})-(\d{2})T(\d{2}):(\d{2})/.exec(value)
  if (!m) {
    const d = new Date(value)
    return Number.isNaN(d.getTime()) ? null : d.toISOString()
  }
  const utc = Date.UTC(Number(m[1]), Number(m[2]) - 1, Number(m[3]), Number(m[4]) - TZ_OFFSET_H, Number(m[5]))
  return new Date(utc).toISOString()
}

export function hoursAgo(h: number): Date {
  return new Date(Date.now() - h * 3600 * 1000)
}

export function daysAgo(d: number): Date {
  return new Date(Date.now() - d * 86400 * 1000)
}

/* ---------------- 阈值 ---------------- */

export interface ThresholdMap {
  [key: string]: Threshold
}

export function thresholdMap(rows: Threshold[] | null | undefined): ThresholdMap {
  const out: ThresholdMap = {}
  for (const t of rows || []) out[t.metric] = t
  return out
}

export type Exceed = 'high' | 'low' | ''

export function exceedOf(value: number | null | undefined, t?: Threshold | null): Exceed {
  if (!t || !t.enabled || value === null || value === undefined) return ''
  const v = Number(value)
  if (Number.isNaN(v)) return ''
  if (t.max_value !== null && t.max_value !== undefined && v > t.max_value) return 'high'
  if (t.min_value !== null && t.min_value !== undefined && v < t.min_value) return 'low'
  return ''
}

export function thresholdHint(t?: Threshold | null): string {
  if (!t) return '未配置阈值'
  if (!t.enabled) return '报警未启用'
  const parts: string[] = []
  if (t.max_value !== null && t.max_value !== undefined) parts.push(`上限 ${t.max_value}`)
  if (t.min_value !== null && t.min_value !== undefined) parts.push(`下限 ${t.min_value}`)
  if (!parts.length) return '报警未启用'
  return `${parts.join(' · ')} · 持续 ${t.duration_sec}s`
}

/* ---------------- 状态文案 ---------------- */

export const ROLE_LABEL: Record<string, string> = {
  admin: '管理员', operator: '操作员', viewer: '观察者',
}

export function roleLabel(role?: string): string {
  return ROLE_LABEL[role || ''] || role || '—'
}

export function resultLabel(r?: string): string {
  if (r === 'acked') return '设备已确认'
  if (r === 'failed') return '执行失败'
  if (r === 'timeout') return '回执超时'
  return '已下发'
}

export function metricLabel(key: string): string {
  return metricMeta(key).label
}

export function presenceText(v: boolean | null | undefined): string {
  if (v === null || v === undefined) return '--'
  return v ? '有人' : '无人'
}

/* ---------------- CSV ---------------- */

export function downloadCsv(name: string, head: string[], rows: (string | number)[][]) {
  const escape = (v: string | number) => {
    const s = String(v ?? '')
    return /[",\n]/.test(s) ? `"${s.replace(/"/g, '""')}"` : s
  }
  const csv = [head, ...rows].map((r) => r.map(escape).join(',')).join('\n')
  const blob = new Blob(['\ufeff' + csv], { type: 'text/csv;charset=utf-8' })
  const a = document.createElement('a')
  a.href = URL.createObjectURL(blob)
  a.download = name
  a.click()
  URL.revokeObjectURL(a.href)
}
