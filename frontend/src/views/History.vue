<template>
  <div class="page">
    <PageHead title="历史数据" :sub="subtitle">
      <button class="live-toggle" :class="{ on: auto }" @click="toggleAuto">
        <span class="dot" :class="auto ? 'live' : ''"></span>
        {{ auto ? '自动刷新' : '已暂停' }}
      </button>
      <mdui-button variant="outlined" @click="exportCsv">
        <i slot="icon" class="fa-solid fa-download"></i>导出当前页 CSV
      </mdui-button>
    </PageHead>

    <div class="card">
      <div class="card-head">
        <div>
          <div class="card-title"><i class="fa-solid fa-filter"></i>时间范围</div>
          <div class="card-sub">
            当前：{{ live.current?.name || live.current?.id || '暂无设备' }} · PostgreSQL 保留全量原始数据
          </div>
        </div>
        <div class="spacer"></div>
        <span class="badge muted">共 {{ total.toLocaleString() }} 条</span>
      </div>

      <div class="wrap">
        <div class="segmented">
          <button v-for="p in presets" :key="p.key" :class="{ active: preset === p.key && !custom }" @click="applyPreset(p.key)">
            {{ p.label }}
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
        <div class="segmented">
          <button v-for="s in sizes" :key="s" :class="{ active: size === s }" @click="setSize(s)">{{ s }} 条/页</button>
        </div>
      </div>

      <div v-if="rangeLabel" class="card-foot" style="margin-top: 14px">
        <i class="fa-solid fa-clock" style="color: var(--text-2)"></i>
        <span class="tiny muted">{{ rangeLabel }}</span>
      </div>
    </div>

    <div class="card flush section-gap">
      <div class="card-head" style="padding: 18px 18px 0; margin-bottom: 12px">
        <div>
          <div class="card-title"><i class="fa-solid fa-table-list"></i>原始上报记录</div>
          <div class="card-sub">时间按东八区显示，表格支持滚动与分页</div>
        </div>
        <div class="spacer"></div>
        <span class="tiny muted">第 {{ page }} / {{ pages }} 页</span>
      </div>

      <div class="table-wrap flush" style="border-left: 0; border-right: 0; border-radius: 0">
        <table class="data">
          <thead>
            <tr>
              <th>上报时间</th>
              <th>设备</th>
              <th>温度</th>
              <th>湿度</th>
              <th>AQI</th>
              <th>气压</th>
              <th>光照 1</th>
              <th>光照 2</th>
              <th>风扇</th>
              <th>人体</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="r in items" :key="r.device_id + r.ts">
              <td>{{ fmtTime(r.ts) }}</td>
              <td class="mono">{{ r.device_id }}</td>
              <td>{{ fmtNum(r.temperature, 1) }} ℃</td>
              <td>{{ fmtNum(r.humidity, 0) }} %</td>
              <td>{{ fmtNum(r.aqi, 0) }}</td>
              <td>{{ fmtNum(r.pressure, 1) }} hPa</td>
              <td>{{ fmtNum(r.light1, 1) }} %</td>
              <td>{{ fmtNum(r.light2, 1) }} %</td>
              <td>{{ fmtNum(r.fan_rpm, 0) }}</td>
              <td>
                <span class="badge" :class="r.presence ? 'info' : 'muted'">{{ r.presence ? '有人' : '无人' }}</span>
              </td>
            </tr>
            <tr v-if="!items.length">
              <td colspan="10">
                <div class="empty">
                  <i class="fa-solid fa-inbox"></i>
                  {{ loading ? '正在加载…' : '所选范围内没有数据' }}
                </div>
              </td>
            </tr>
          </tbody>
        </table>
      </div>

      <div class="pager" style="padding: 14px 18px">
        <span>每页 {{ size }} 条 · 共 {{ pages }} 页</span>
        <mdui-button variant="text" :disabled="page <= 1" @click="go(page - 1)">
          <i slot="icon" class="fa-solid fa-chevron-left"></i>上一页
        </mdui-button>
        <mdui-button variant="text" :disabled="page >= pages" @click="go(page + 1)">
          下一页<i slot="end-icon" class="fa-solid fa-chevron-right"></i>
        </mdui-button>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { snackbar } from 'mdui'
import { api, type Report } from '../api'
import { useLive } from '../stores/live'
import { downloadCsv, fmtNum, fmtTime, fromInputValue, toInputValue } from '../utils'
import PageHead from '../components/PageHead.vue'

const live = useLive()

const items = ref<Report[]>([])
const total = ref(0)
const page = ref(1)
const size = ref(20)
const preset = ref('24h')
const custom = ref(false)
const fromTs = ref('')
const toTs = ref('')
const loading = ref(false)
const auto = ref(true)
let timer: number | null = null

const presets = [
  { key: '1h', label: '1 小时', ms: 3600e3 },
  { key: '24h', label: '24 小时', ms: 86400e3 },
  { key: '7d', label: '7 天', ms: 7 * 86400e3 },
  { key: 'all', label: '全部', ms: 0 },
]
const sizes = [20, 50, 100]

const pages = computed(() => Math.max(1, Math.ceil(total.value / size.value)))
const rangeLabel = computed(() => {
  if (custom.value) {
    const f = fromTs.value ? fromTs.value.replace('T', ' ') : '最早'
    const t = toTs.value ? toTs.value.replace('T', ' ') : '现在'
    return `${f} ~ ${t}（东八区）`
  }
  const p = presets.find((x) => x.key === preset.value)
  if (!p || preset.value === 'all') return '全部历史，不限制时间'
  return `${p.label}（滚动窗口，相对当前时间）`
})
const subtitle = computed(() => {
  const scope = live.current?.name || live.current?.id || '暂无设备'
  const range = custom.value ? '自定义时间' : (presets.find((x) => x.key === preset.value)?.label || '按时间范围查询')
  return `${scope} · ${range} · 共 ${total.value.toLocaleString()} 条`
})

function presetInputs(key: string) {
  if (key === 'all') {
    fromTs.value = ''
    toTs.value = ''
    return
  }
  const ms = presets.find((p) => p.key === key)?.ms || 86400e3
  const to = Date.now()
  fromTs.value = toInputValue(new Date(to - ms))
  toTs.value = toInputValue(new Date(to))
}

function buildQuery() {
  const q: Record<string, unknown> = { page: page.value, size: size.value }
  if (live.filter) q.device = live.filter
  if (custom.value && (fromTs.value || toTs.value)) {
    const to = toTs.value ? new Date(fromInputValue(toTs.value) || Date.now()) : new Date()
    const from = fromTs.value ? new Date(fromInputValue(fromTs.value) || to.getTime() - 86400e3) : new Date(to.getTime() - 86400e3)
    q.from = from.toISOString()
    q.to = to.toISOString()
  } else if (preset.value !== 'all') {
    const ms = presets.find((p) => p.key === preset.value)?.ms || 86400e3
    q.from = new Date(Date.now() - ms).toISOString()
  }
  return q
}

async function load(silent = false) {
  if (!silent) loading.value = true
  try {
    const r = await api.get<{ total: number; items: Report[] }>('/api/reports', buildQuery())
    items.value = r.items || []
    total.value = r.total || 0
  } catch (e: any) {
    if (!silent) snackbar({ message: e?.message || '加载失败' })
  } finally {
    if (!silent) loading.value = false
  }
}

function go(p: number) {
  if (p < 1 || p > pages.value) return
  page.value = p
  load()
}

function applyPreset(key: string) {
  preset.value = key
  custom.value = false
  presetInputs(key)
  page.value = 1
  load()
}
function onFrom(e: Event) {
  fromTs.value = (e.target as any).value || ''
  custom.value = true
  page.value = 1
  load()
}
function onTo(e: Event) {
  toTs.value = (e.target as any).value || ''
  custom.value = true
  page.value = 1
  load()
}
function clearRange() {
  custom.value = false
  presetInputs(preset.value)
  page.value = 1
  load()
}
function setSize(s: number) {
  size.value = s
  page.value = 1
  load()
}

function toggleAuto() {
  auto.value = !auto.value
  if (auto.value) startTimer()
  else stopTimer()
}
function startTimer() {
  stopTimer()
  timer = window.setInterval(() => {
    const liveWindow = !custom.value && preset.value !== 'all'
    if (auto.value && liveWindow && page.value === 1) load(true)
  }, 5000)
}
function stopTimer() {
  if (timer !== null) window.clearInterval(timer)
  timer = null
}

function exportCsv() {
  if (!items.value.length) {
    snackbar({ message: '当前页没有数据' })
    return
  }
  const head = ['time', 'device', 'temperature', 'humidity', 'aqi', 'pressure', 'light1', 'light2', 'fan_rpm', 'presence']
  const rows = items.value.map((r) => [
    new Date(r.ts).toISOString(), r.device_id, r.temperature ?? '', r.humidity ?? '',
    r.aqi ?? '', r.pressure ?? '', r.light1 ?? '', r.light2 ?? '', r.fan_rpm ?? '', r.presence ? 1 : 0,
  ])
  downloadCsv(`monticlass-reports-${new Date().toISOString().slice(0, 19).replace(/[:T]/g, '-')}.csv`, head, rows)
  snackbar({ message: `已导出当前页 ${items.value.length} 条` })
}

watch(
  () => live.filter,
  () => {
    page.value = 1
    load()
  },
)

onMounted(async () => {
  await live.init()
  presetInputs(preset.value)
  await load()
  if (auto.value) startTimer()
})

onBeforeUnmount(stopTimer)
</script>
