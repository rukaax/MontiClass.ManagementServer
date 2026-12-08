import { defineStore } from 'pinia'
import { computed, ref } from 'vue'
import mqtt, { type MqttClient } from 'mqtt'
import { api, type DeviceStatus, type Point, type Report, type Threshold } from '../api'
import { METRICS, thresholdMap, type ThresholdMap } from '../utils'

const LIVE_METRICS = ['temperature', 'humidity', 'aqi', 'pressure', 'light1', 'fan_rpm'] as const
const MAX_POINTS = 240

export interface DeviceSummary {
  total: number
  online: number
  offline: number
  state: 'all_online' | 'partial' | 'all_offline' | 'none'
}

export const useLive = defineStore('live', () => {
  const devices = ref<DeviceStatus[]>([])
  const recent = ref<Report[]>([])
  const series = ref<Record<string, Point[]>>({})
  const overview = ref({ devices: 0, online: 0, today_reports: 0, active_alarms: 0 })
  const thresholds = ref<ThresholdMap>({})
  const mqttState = ref<'idle' | 'connecting' | 'online' | 'offline'>('idle')
  const siteName = ref('MontiClass')
  const refreshMs = ref(5000)
  const lastUpdate = ref<number>(0)
  const lastError = ref('')
  const filter = ref(localStorage.getItem('mc_device') || '')
  const loading = ref(false)

  let client: MqttClient | null = null
  let timer: number | null = null
  let inited = false
  let prefix = 'mc'
  let seedToken = 0

  /** 当前查看的设备：优先用户筛选，其次在线且有数据的设备 */
  const current = computed<DeviceStatus | null>(() => {
    if (filter.value) return devices.value.find((d) => d.id === filter.value) || null
    const list = devices.value
    return list.find((d) => d.online && d.latest) || list.find((d) => d.latest) || list[0] || null
  })

  // 兼容旧代码里的 primary 命名
  const primary = current

  const onlineCount = computed(() => devices.value.filter((d) => d.online).length)

  const summary = computed<DeviceSummary>(() => {
    const total = devices.value.length
    const online = onlineCount.value
    const offline = total - online
    let state: DeviceSummary['state'] = 'none'
    if (total > 0 && online === total) state = 'all_online'
    else if (online > 0) state = 'partial'
    else if (total > 0) state = 'all_offline'
    return { total, online, offline, state }
  })

  function metricOf(r: Report, metric: string): number | null {
    switch (metric) {
      case 'temperature': return r.temperature
      case 'humidity': return r.humidity
      case 'aqi': return r.aqi
      case 'pressure': return r.pressure
      case 'light1': return r.light1
      case 'fan_rpm': return r.fan_rpm
      default: return null
    }
  }

  function pushSeries(metric: string, r: Report) {
    const v = metricOf(r, metric)
    if (v === null) return
    const arr = series.value[metric] || (series.value[metric] = [])
    const t = new Date(r.ts).getTime()
    if (!Number.isFinite(t)) return
    if (arr.length && t <= arr[arr.length - 1].t) return
    arr.push({ t, v })
    if (arr.length > MAX_POINTS) arr.splice(0, arr.length - MAX_POINTS)
  }

  function pushReport(r: Report) {
    lastUpdate.value = Date.now()
    const d = devices.value.find((x) => x.id === r.device_id)
    if (d) {
      d.latest = r
      d.online = true
      d.last_seen = r.ts
    }
    recent.value.unshift(r)
    if (recent.value.length > 30) recent.value.length = 30
    if (!current.value || current.value.id === r.device_id) {
      for (const m of LIVE_METRICS) pushSeries(m, r)
    }
  }

  function setFilter(id: string) {
    const next = id || ''
    if (filter.value === next) return
    filter.value = next
    localStorage.setItem('mc_device', next)
    series.value = {}
  }

  async function refresh() {
    loading.value = true
    try {
      const list = await api.get<DeviceStatus[]>('/api/devices')
      const rank = (d: DeviceStatus) => (d.online ? 2 : 0) + (d.latest ? 1 : 0)
      devices.value = [...list].sort((a, b) => rank(b) - rank(a) || a.id.localeCompare(b.id))
      // 单设备平台：自动锁定当前唯一设备，避免沿用旧框架的设备 ID
      const preferred = devices.value.find((d) => d.online && d.latest) || devices.value[0]
      if (preferred && (!filter.value || !devices.value.some((d) => d.id === filter.value))) {
        filter.value = preferred.id
        localStorage.setItem('mc_device', preferred.id)
        series.value = {}
      }
      if (!devices.value.length && filter.value) {
        filter.value = ''
        localStorage.removeItem('mc_device')
        series.value = {}
      }
      // 轮询模式下 MQTT 不可用，也要把最新采样补进迷你趋势图
      const cur = current.value
      if (cur?.latest) {
        for (const m of LIVE_METRICS) pushSeries(m, cur.latest)
      }
      const o = await api.get<typeof overview.value>('/api/overview')
      overview.value = o
      if (!recent.value.length) {
        for (const d of list) if (d.latest) recent.value.push(d.latest)
        recent.value.sort((a, b) => +new Date(b.ts) - +new Date(a.ts))
        recent.value = recent.value.slice(0, 30)
      }
      lastUpdate.value = Date.now()
      lastError.value = ''
    } catch (e: any) {
      // 不静默失败：页面顶部会显示真实原因
      lastError.value = e?.message || '接口请求失败'
    } finally {
      loading.value = false
    }
  }

  async function loadThresholds() {
    try {
      thresholds.value = thresholdMap(await api.get<Threshold[]>('/api/thresholds'))
    } catch {
      /* 阈值不是关键路径，失败不阻塞页面 */
    }
  }

  /** 从历史接口灌入当前设备的近 30 分钟序列，用于指标卡迷你趋势图 */
  async function seedSeries(deviceId?: string) {
    const id = deviceId || current.value?.id
    if (!id) return
    const token = ++seedToken
    const to = Date.now()
    const from = to - 30 * 60 * 1000
    const results = await Promise.all(
      METRICS.map(async (m) => {
        try {
          const r = await api.get<{ points: Point[] }>(`/api/devices/${id}/series`, {
            metric: m.key, from, to, points: 180,
          })
          return { key: m.key, points: r.points || [] }
        } catch {
          return { key: m.key, points: [] as Point[] }
        }
      }),
    )
    if (token !== seedToken) return
    if (current.value?.id !== id) return
    const next: Record<string, Point[]> = {}
    for (const r of results) {
      if (r.points.length) next[r.key] = r.points
    }
    series.value = next
  }

  async function init() {
    if (inited) return
    inited = true
    try {
      const cfg = await api.get<any>('/api/public/config')
      if (cfg?.app_public?.site_name) siteName.value = cfg.app_public.site_name
      if (cfg?.app_public?.refresh_ms) refreshMs.value = cfg.app_public.refresh_ms
      if (cfg?.broker?.prefix) prefix = cfg.broker.prefix
      await Promise.all([refresh(), loadThresholds()])
      connectMqtt(cfg?.mqtt_public)
    } catch (e: any) {
      lastError.value = e?.message || '初始化失败'
      await refresh()
    }
    if (timer === null) {
      timer = window.setInterval(refresh, refreshMs.value)
    }
  }

  function connectMqtt(cfg?: { url: string; username?: string; password?: string }) {
    let url = cfg?.url || 'auto'
    if (url === 'auto' || url === '') {
      const proto = location.protocol === 'https:' ? 'wss' : 'ws'
      url = `${proto}://${location.hostname}:8083/`
    }
    mqttState.value = 'connecting'
    client = mqtt.connect(url, {
      clientId: `mc-web-${Math.random().toString(16).slice(2, 10)}`,
      username: cfg?.username || undefined,
      password: cfg?.password || undefined,
      keepalive: 30,
      reconnectPeriod: 3000,
      connectTimeout: 8000,
      clean: true,
    })
    client.on('connect', () => {
      mqttState.value = 'online'
      client?.subscribe(`${prefix}/+/report`, { qos: 1 })
      client?.subscribe(`${prefix}/+/actuator`, { qos: 1 })
    })
    client.on('reconnect', () => (mqttState.value = 'connecting'))
    client.on('close', () => (mqttState.value = 'offline'))
    client.on('error', () => (mqttState.value = 'offline'))
    client.on('message', (topic, payload) => {
      const parts = topic.split('/')
      if (parts.length < 3) return
      const deviceId = parts[1]
      const kind = parts[2]
      let data: any
      try {
        data = JSON.parse(payload.toString())
      } catch {
        return
      }
      if (kind === 'report') {
        if (!data.device_id) data.device_id = deviceId
        if (!data.ts) data.ts = new Date().toISOString()
        pushReport(data as Report)
      } else if (kind === 'actuator') {
        const d = devices.value.find((x) => x.id === deviceId)
        if (d) d.actuator = { ...(d.actuator || {}), ...data }
      }
    })
  }

  function dispose() {
    if (timer !== null) window.clearInterval(timer)
    timer = null
    client?.end(true)
    client = null
    inited = false
  }

  return {
    devices, recent, series, overview, thresholds, mqttState, siteName, refreshMs,
    lastUpdate, lastError, filter, loading,
    primary, current, onlineCount, summary,
    init, refresh, loadThresholds, seedSeries, setFilter, dispose, pushReport,
  }
})
