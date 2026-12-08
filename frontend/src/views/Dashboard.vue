<template>
  <div class="page">
    <PageHead title="实时概览" :sub="subtitle">
      <span class="badge" :class="live.mqttState === 'online' ? 'ok' : 'muted'">
        <span class="dot" :class="live.mqttState === 'online' ? 'live' : ''"></span>
        {{ live.mqttState === 'online' ? 'MQTT 实时推送' : 'REST 轮询模式' }}
      </span>
      <span class="tiny muted">最后更新 {{ lastUpdated }}</span>
      <mdui-button variant="outlined" :disabled="live.loading" @click="refresh">
        <i slot="icon" class="fa-solid fa-rotate-right"></i>刷新
      </mdui-button>
    </PageHead>

    <div v-if="live.lastError" class="alert-banner mb">
      <i class="fa-solid fa-circle-exclamation"></i>
      <span>数据加载失败：{{ live.lastError }}</span>
      <div class="spacer"></div>
      <button class="text-btn" @click="refresh">重试</button>
    </div>

    <div v-if="activeAlerts.length" class="mb">
      <div v-for="a in activeAlerts" :key="a.key" class="alert-banner">
        <i class="fa-solid fa-triangle-exclamation"></i>
        <span>{{ a.label }} {{ a.value }}{{ a.unit }} {{ a.exceed === 'high' ? '超过上限' : '低于下限' }} {{ a.limit }}</span>
        <span class="badge danger" style="margin-left: auto">越界</span>
      </div>
    </div>

    <div class="grid cols-5">
      <MetricCard
        v-for="m in METRICS"
        :key="m.key"
        :metric="m"
        :value="read(m.key)"
        :points="live.series[m.key]"
        :threshold="live.thresholds[m.key]"
        :updated-at="latest?.ts"
      />
    </div>

    <div class="split section-gap">
      <div class="card flush">
        <div class="card-head" style="padding: 18px 18px 0; margin-bottom: 12px">
          <div>
            <div class="card-title"><i class="fa-solid fa-clock-rotate-left"></i>最近上报</div>
            <div class="card-sub">
              {{ live.current?.name || live.current?.id || '当前设备' }} · 最新 {{ rows.length }} 条，MQTT 推送会立即插入
            </div>
          </div>
          <div class="spacer"></div>
          <button class="text-btn" @click="$router.push('/history')">
            查看全部 <i class="fa-solid fa-arrow-right"></i>
          </button>
        </div>
        <div class="table-wrap flush" style="border-left: 0; border-right: 0; border-bottom: 0; border-radius: 0">
          <table class="data">
            <thead>
              <tr>
                <th>上报时间</th>
                <th>设备</th>
                <th>温度</th>
                <th>湿度</th>
                <th>AQI</th>
                <th>气压</th>
                <th>光照</th>
                <th>人体</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="r in rows" :key="r.device_id + r.ts">
                <td>{{ fmtTime(r.ts) }}</td>
                <td class="mono">{{ r.device_id }}</td>
                <td>{{ fmtNum(r.temperature, 1) }} ℃</td>
                <td>{{ fmtNum(r.humidity, 0) }} %</td>
                <td>{{ fmtNum(r.aqi, 0) }}</td>
                <td>{{ fmtNum(r.pressure, 1) }} hPa</td>
                <td>{{ fmtNum(r.light1, 0) }} %</td>
                <td>
                  <span class="badge" :class="r.presence ? 'info' : 'muted'">{{ r.presence ? '有人' : '无人' }}</span>
                </td>
              </tr>
              <tr v-if="!rows.length">
                <td colspan="8">
                  <div class="empty">
                    <i class="fa-solid fa-satellite-dish"></i>
                    {{ live.loading ? '正在加载…' : '暂无上报，等待 ESP32 连接…' }}
                  </div>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>

      <div class="card">
        <div class="card-head">
          <div>
            <div class="card-title"><i class="fa-solid fa-server"></i>在线状态</div>
            <div class="card-sub">MQTT 实时 + 5 秒轮询兜底</div>
          </div>
          <div class="spacer"></div>
          <span class="badge" :class="live.current ? (live.current.online ? 'ok' : 'danger') : 'muted'">
            {{ live.current ? (live.current.online ? '在线' : '离线') : '暂无设备' }}
          </span>
        </div>

        <DeviceStatus />

        <div style="display: flex; gap: 10px; margin-top: 16px">
          <div class="mini-item" style="flex: 1; flex-direction: column; align-items: flex-start; gap: 2px">
            <span class="tiny muted">今日上报</span>
            <b style="font-size: 19px">{{ live.overview.today_reports || 0 }}</b>
          </div>
          <div class="mini-item" style="flex: 1; flex-direction: column; align-items: flex-start; gap: 2px">
            <span class="tiny muted">未恢复报警</span>
            <b style="font-size: 19px; color: live.overview.active_alarms ? 'var(--danger)' : 'inherit'">
              {{ live.overview.active_alarms || 0 }}
            </b>
          </div>
        </div>

        <div class="mini-item" style="margin-top: 10px; gap: 8px">
          <i class="fa-solid fa-fan" style="color: var(--c-fan)"></i>
          <span class="tiny muted">风扇转速</span>
          <b style="margin-left: auto; font-size: 15px">{{ latest?.fan_rpm ?? '--' }} <span class="tiny muted">rpm</span></b>
          <span class="tiny muted">目标 {{ live.current?.actuator?.fan_percent ?? '--' }}%</span>
        </div>
      </div>
    </div>

    <div class="card section-gap">
      <div class="card-head">
        <div>
          <div class="card-title"><i class="fa-solid fa-chart-line"></i>实时趋势</div>
          <div class="card-sub">最近 30 分钟 · 温度、气压使用独立刻度，湿度 / 光照为百分比</div>
        </div>
        <div class="spacer"></div>
        <div class="segmented">
          <button :class="{ active: trendMode === 'temp' }" @click="trendMode = 'temp'">温湿度</button>
          <button :class="{ active: trendMode === 'aqi' }" @click="trendMode = 'aqi'">空气质量</button>
          <button :class="{ active: trendMode === 'pressure' }" @click="trendMode = 'pressure'">气压</button>
          <button :class="{ active: trendMode === 'light' }" @click="trendMode = 'light'">光照</button>
        </div>
      </div>
      <LineChart :series="trendSeries" :y-axes="trendAxes" :height="300" />
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { api, type Report } from '../api'
import { useLive } from '../stores/live'
import { METRICS, exceedOf, fmtNum, fmtTime, metricMeta, relTime } from '../utils'
import PageHead from '../components/PageHead.vue'
import MetricCard from '../components/MetricCard.vue'
import DeviceStatus from '../components/DeviceStatus.vue'
import LineChart, { type ChartSeries } from '../components/LineChart.vue'

const live = useLive()

const latest = computed(() => live.current?.latest || null)
const rows = ref<Report[]>([])
const trendMode = ref<'temp' | 'aqi' | 'pressure' | 'light'>('temp')
const lastUpdated = computed(() => (live.lastUpdate ? relTime(live.lastUpdate) : '--'))

const subtitle = computed(() => {
  const scope = live.current
    ? `当前设备：${live.current.name || live.current.id}${live.current.location ? ' · ' + live.current.location : ''}`
    : '暂无设备'
  return `${live.siteName} · ${scope} · 每 ${live.refreshMs / 1000} 秒刷新`
})

function read(key: string): number | null {
  if (!latest.value) return null
  const v = (latest.value as any)[key]
  if (v === null || v === undefined) return null
  if (typeof v === 'boolean') return v ? 1 : 0
  return Number(v)
}

const activeAlerts = computed(() => {
  const out: Array<{ key: string; label: string; unit: string; value: string; limit: string; exceed: 'high' | 'low' }> = []
  if (!latest.value) return out
  for (const m of METRICS) {
    const v = read(m.key)
    const t = live.thresholds[m.key]
    const ex = exceedOf(v, t)
    if (!ex) continue
    const limit = ex === 'high' ? t?.max_value : t?.min_value
    out.push({
      key: m.key,
      label: m.label,
      unit: m.unit,
      value: fmtNum(v, m.digits),
      limit: `${limit}`,
      exceed: ex,
    })
  }
  return out
})

function pointsOf(key: string): Array<[number, number | null]> {
  return (live.series[key] || []).map((p) => [p.t, p.v] as [number, number | null])
}

const trendSeries = computed<ChartSeries[]>(() => {
  if (trendMode.value === 'aqi') {
    const m = metricMeta('aqi')
    return [{ name: m.label, color: m.chart, colorDark: m.chartDark, unit: m.unit, digits: 0, data: pointsOf('aqi') }]
  }
  if (trendMode.value === 'pressure') {
    const m = metricMeta('pressure')
    return [{ name: m.label, color: m.chart, colorDark: m.chartDark, unit: m.unit, digits: 1, data: pointsOf('pressure') }]
  }
  if (trendMode.value === 'light') {
    const m = metricMeta('light1')
    return [{ name: m.label, color: m.chart, colorDark: m.chartDark, unit: m.unit, digits: 0, data: pointsOf('light1') }]
  }
  const t = metricMeta('temperature')
  const h = metricMeta('humidity')
  return [
    { name: t.label, color: t.chart, colorDark: t.chartDark, unit: t.unit, digits: 1, data: pointsOf('temperature'), yAxisIndex: 0 },
    { name: h.label, color: h.chart, colorDark: h.chartDark, unit: h.unit, digits: 0, data: pointsOf('humidity'), yAxisIndex: 1 },
  ]
})

const trendAxes = computed(() => {
  if (trendMode.value === 'temp') return [{ name: '℃' }, { name: '%', min: 0, max: 100 }]
  if (trendMode.value === 'light') return [{ name: '%', min: 0, max: 100 }]
  if (trendMode.value === 'pressure') return [{ name: 'hPa' }]
  return [{ name: 'AQI' }]
})

async function loadRecent() {
  try {
    const q: Record<string, unknown> = { size: 12, page: 1 }
    if (live.filter) q.device = live.filter
    const r = await api.get<{ items: Report[] }>('/api/reports', q)
    rows.value = r.items || []
  } catch {
    /* 表格失败不影响指标卡 */
  }
}

async function refresh() {
  await live.refresh()
  await live.loadThresholds()
  await live.seedSeries()
  await loadRecent()
}

onMounted(async () => {
  await live.init()
  await live.seedSeries()
  await loadRecent()
})

// 切换设备：清空表格与序列，重新灌入该设备的历史
watch(
  () => live.current?.id,
  async () => {
    rows.value = []
    await live.seedSeries()
    await loadRecent()
  },
)

// MQTT 新数据直接插入表格，不额外发请求
watch(
  () => live.lastUpdate,
  () => {
    const r = live.recent[0]
    if (!r) return
    if (live.filter && r.device_id !== live.filter) return
    if (rows.value.some((x) => x.device_id === r.device_id && x.ts === r.ts)) return
    rows.value.unshift(r)
    if (rows.value.length > 12) rows.value.length = 12
  },
)
</script>
