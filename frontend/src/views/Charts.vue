<template>
  <div class="page">
    <PageHead title="数据图表" :sub="subtitle">
      <button class="live-toggle" :class="{ on: follow }" @click="toggleFollow">
        <span class="dot" :class="follow ? 'live' : ''"></span>
        {{ follow ? '实时跟随' : '已暂停' }}
      </button>
      <mdui-button variant="outlined" @click="exportAll">
        <i slot="icon" class="fa-solid fa-download"></i>导出全部 PNG
      </mdui-button>
    </PageHead>

    <div class="card">
      <div class="card-head">
        <div>
          <div class="card-title"><i class="fa-solid fa-filter"></i>查询条件</div>
          <div class="card-sub">按起止时间与指标查询，数据来自 Redis 热存 + PostgreSQL 全量</div>
        </div>
        <div class="spacer"></div>
        <span class="badge muted">{{ live.current?.name || live.current?.id || '设备' }}</span>
      </div>

      <div class="wrap">
        <div class="segmented">
          <button v-for="r in ranges" :key="r.key" :class="{ active: range === r.key && !custom }" @click="applyRange(r.key)">
            {{ r.label }}
          </button>
        </div>
        <label class="date-pick">
          <i class="fa-regular fa-calendar" style="opacity: 0.6"></i>
          <input type="datetime-local" :value="fromTs" @change="onFrom" />
        </label>
        <span class="tiny muted">至</span>
        <label class="date-pick">
          <i class="fa-regular fa-calendar" style="opacity: 0.6"></i>
          <input type="datetime-local" :value="toTs" @change="onTo" />
        </label>
        <button v-if="custom" class="text-btn" @click="clearRange">
          <i class="fa-solid fa-xmark"></i>清除
        </button>
        <div class="spacer"></div>
        <mdui-button variant="filled" :disabled="loading || !deviceId" @click="load()">
          <i slot="icon" class="fa-solid fa-magnifying-glass"></i>{{ loading ? '查询中…' : '查询' }}
        </mdui-button>
      </div>

      <div class="wrap mt">
        <span class="tiny muted" style="margin-right: 2px">指标</span>
        <div class="segmented">
          <button
            v-for="m in allMetrics"
            :key="m.key"
            :class="{ active: selected.includes(m.key) }"
            @click="toggleMetric(m.key)"
          >
            <i :class="['fa-solid', m.icon]" style="margin-right: 4px"></i>{{ m.short }}
          </button>
        </div>
        <div class="spacer"></div>
        <div class="segmented">
          <button v-for="t in chartTypes" :key="t.key" :class="{ active: chartType === t.key }" @click="chartType = t.key">
            {{ t.label }}
          </button>
        </div>
      </div>

      <div class="card-foot">
        <span class="badge muted">{{ sourceLabel || '尚未查询' }}</span>
        <span class="tiny muted">{{ pointCount }} 个数据点</span>
        <span v-if="updatedAt" class="tiny muted">更新于 {{ fmtTime(updatedAt, false) }}</span>
        <template v-if="summary">
          <span class="tiny muted">· 温度 {{ fmtNum(summary.minTemp, 1) }} ~ {{ fmtNum(summary.maxTemp, 1) }} ℃</span>
          <span class="tiny muted">· 均值湿度 {{ fmtNum(summary.avgHum, 0) }} %</span>
        </template>
      </div>
    </div>

    <div v-if="!activeMetrics.length" class="card section-gap">
      <div class="empty"><i class="fa-solid fa-chart-line"></i>请至少选择一个指标</div>
    </div>

    <div v-else class="grid cols-2 section-gap">
      <div v-for="m in activeMetrics" :key="m.key" class="card">
        <div class="card-head">
          <div>
            <div class="card-title"><i :class="['fa-solid', m.icon]" style="color: var(--primary)"></i>{{ m.label }}</div>
            <div class="card-sub">单位 {{ m.unit || '—' }} · {{ lastValue(m.key) }}</div>
          </div>
          <div class="spacer"></div>
          <mdui-button-icon title="导出 PNG" @click="exportOne(m.key)">
            <i class="fa-solid fa-image"></i>
          </mdui-button-icon>
        </div>
        <LineChart
          :ref="(el: any) => setChartRef(m.key, el)"
          :series="seriesOf(m.key)"
          :y-axes="axesOf(m.key)"
          :type="chartType"
          :height="250"
        />
      </div>
    </div>

    <div v-if="!deviceId" class="card section-gap">
      <div class="empty">
        <i class="fa-solid fa-microchip"></i>
        还没有设备。接入 ESP32 后即可在这里查看曲线。
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { snackbar } from 'mdui'
import { api, type Point } from '../api'
import { useLive } from '../stores/live'
import {
  EXTRA_METRICS, fmtNum, fmtTime, fromInputValue, metricMeta, toInputValue,
  type MetricMeta,
} from '../utils'
import PageHead from '../components/PageHead.vue'
import LineChart, { type ChartSeries } from '../components/LineChart.vue'

const live = useLive()

const allMetrics: MetricMeta[] = EXTRA_METRICS.filter((m) => m.key !== 'presence')
const selected = ref<string[]>(['temperature', 'humidity'])
const chartType = ref<'line' | 'area' | 'bar' | 'scatter'>('line')
const range = ref('1h')
const custom = ref(false)
const fromTs = ref('')
const toTs = ref('')
const loading = ref(false)
const follow = ref(true)
const sourceLabel = ref('')
const updatedAt = ref<number | null>(null)

const data = reactive<Record<string, Point[]>>({})
const charts: Record<string, any> = {}

const ranges = [
  { key: '1h', label: '1 小时', ms: 3600e3 },
  { key: '6h', label: '6 小时', ms: 6 * 3600e3 },
  { key: '24h', label: '24 小时', ms: 24 * 3600e3 },
  { key: '7d', label: '7 天', ms: 7 * 86400e3 },
  { key: '30d', label: '30 天', ms: 30 * 86400e3 },
]

const chartTypes = [
  { key: 'line', label: '折线' },
  { key: 'area', label: '面积' },
  { key: 'bar', label: '柱状' },
  { key: 'scatter', label: '散点' },
] as const

const deviceId = computed(() => live.current?.id || '')
const activeMetrics = computed(() => allMetrics.filter((m) => selected.value.includes(m.key)))
const subtitle = computed(() => {
  if (!live.current) return '选择设备与指标后开始分析'
  const d = live.current
  return `${d.name || d.id}${d.location ? ' · ' + d.location : ''}`
})

const pointCount = computed(() => activeMetrics.value.reduce((n, m) => n + (data[m.key]?.length || 0), 0))

function lastValue(key: string) {
  const arr = data[key] || []
  const last = [...arr].reverse().find((p) => p.v !== null)
  const m = metricMeta(key)
  return last ? `最新 ${fmtNum(last.v, m.digits)} ${m.unit}` : '暂无数据'
}

const summary = computed(() => {
  const t = data['temperature'] || []
  const h = data['humidity'] || []
  const tv = t.map((p) => p.v).filter((v): v is number => v !== null)
  const hv = h.map((p) => p.v).filter((v): v is number => v !== null)
  if (!tv.length && !hv.length) return null
  return {
    minTemp: tv.length ? Math.min(...tv) : null,
    maxTemp: tv.length ? Math.max(...tv) : null,
    avgHum: hv.length ? hv.reduce((a, b) => a + b, 0) / hv.length : null,
  }
})

function seriesOf(key: string): ChartSeries[] {
  const m = metricMeta(key)
  return [{
    name: m.label,
    color: m.chart,
    colorDark: m.chartDark,
    unit: m.unit,
    digits: m.digits,
    data: (data[key] || []).map((p) => [p.t, p.v] as [number, number | null]),
    yAxisIndex: 0,
  }]
}

function axesOf(key: string) {
  const m = metricMeta(key)
  return [{ name: m.unit, ...(m.unit === '%' ? { min: 0, max: 100 } : {}) }]
}

function setChartRef(key: string, el: any) {
  if (el) charts[key] = el
  else delete charts[key]
}

function presetInputs(key: string) {
  const ms = ranges.find((r) => r.key === key)?.ms || 3600e3
  const to = Date.now()
  fromTs.value = toInputValue(new Date(to - ms))
  toTs.value = toInputValue(new Date(to))
}

function applyRange(key: string) {
  range.value = key
  custom.value = false
  presetInputs(key)
  load()
}

function onFrom(e: Event) {
  fromTs.value = (e.target as any).value || ''
  custom.value = true
  load()
}
function onTo(e: Event) {
  toTs.value = (e.target as any).value || ''
  custom.value = true
  load()
}
function clearRange() {
  custom.value = false
  presetInputs(range.value)
  load()
}

function toggleMetric(key: string) {
  const i = selected.value.indexOf(key)
  if (i >= 0) {
    if (selected.value.length === 1) return
    selected.value.splice(i, 1)
  } else {
    selected.value.push(key)
  }
  nextTick(load)
}

function toggleFollow() {
  follow.value = !follow.value
  if (follow.value) load(true)
}

function isLiveWindow() {
  if (!custom.value) return true
  const t = toTs.value ? new Date(fromInputValue(toTs.value) || Date.now()).getTime() : Date.now()
  return t > Date.now() - 20 * 60 * 1000
}

function resolveRange() {
  if (custom.value) {
    let to = toTs.value ? new Date(fromInputValue(toTs.value) || Date.now()).getTime() : Date.now()
    let from = fromTs.value ? new Date(fromInputValue(fromTs.value) || to).getTime() : to - 86400e3
    return { from, to }
  }
  const to = Date.now()
  const from = to - (ranges.find((r) => r.key === range.value)?.ms || 3600e3)
  return { from, to }
}

async function load(silent = false) {
  if (!deviceId.value) return
  if (!silent) loading.value = true
  const { from, to } = resolveRange()
  const results = await Promise.all(
    selected.value.map(async (m) => {
      try {
        const r = await api.get<{ points: Point[]; source: string }>(
          `/api/devices/${deviceId.value}/series`,
          { metric: m, from, to, points: 800 },
        )
        return { m, points: r.points || [], source: r.source || '' }
      } catch {
        return { m, points: [] as Point[], source: '' }
      }
    }),
  )
  for (const r of results) data[r.m] = r.points
  const src = results.find((r) => r.source)?.source || ''
  sourceLabel.value =
    src === 'redis' ? '数据源：Redis 热存储（30 天内）'
      : src === 'redis+pg' ? '数据源：Redis + PostgreSQL 拼接'
        : src === 'pg' ? '数据源：PostgreSQL 全量' : '数据源：无数据'
  updatedAt.value = Date.now()
  if (!silent) loading.value = false
}

let timer: number | null = null
let debounce: number | null = null

function scheduleFollow() {
  if (timer !== null) window.clearInterval(timer)
  timer = window.setInterval(() => {
    if (!follow.value || loading.value || !isLiveWindow()) return
    load(true)
  }, 15000)
}

function onPush() {
  if (!follow.value || loading.value || !isLiveWindow()) return
  if (debounce !== null) window.clearTimeout(debounce)
  debounce = window.setTimeout(() => load(true), 8000)
}

function exportOne(key: string) {
  const chart = charts[key]
  const url = chart?.getDataURL?.()
  if (!url) {
    snackbar({ message: '图表尚未渲染完成' })
    return
  }
  const m = metricMeta(key)
  const a = document.createElement('a')
  a.href = url
  a.download = `${deviceId.value || 'device'}-${m.short}-${new Date().toISOString().slice(0, 19)}.png`
  a.click()
  snackbar({ message: `${m.label} 已导出` })
}

function exportAll() {
  activeMetrics.value.forEach((m, i) => setTimeout(() => exportOne(m.key), i * 280))
}

function onResize() {
  Object.values(charts).forEach((c: any) => c?.resize?.())
}

watch(
  () => live.current?.id,
  async () => {
    Object.keys(data).forEach((k) => delete data[k])
    await load()
  },
)

watch(
  () => live.lastUpdate,
  () => onPush(),
)

onMounted(async () => {
  await live.init()
  presetInputs(range.value)
  await load()
  scheduleFollow()
  window.addEventListener('resize', onResize)
})

onBeforeUnmount(() => {
  if (timer !== null) window.clearInterval(timer)
  if (debounce !== null) window.clearTimeout(debounce)
  window.removeEventListener('resize', onResize)
})
</script>
