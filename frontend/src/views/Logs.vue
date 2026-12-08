<template>
  <div class="page">
    <PageHead title="日志中心" sub="操作、上报、报警三类记录，均落库可追溯">
      <button class="live-toggle" :class="{ on: auto }" @click="toggleAuto">
        <span class="dot" :class="auto ? 'live' : ''"></span>
        {{ auto ? '自动刷新' : '已暂停' }}
      </button>
      <mdui-button variant="outlined" :disabled="loading" @click="load">
        <i slot="icon" class="fa-solid fa-rotate-right"></i>刷新
      </mdui-button>
    </PageHead>

    <div class="card">
      <div class="card-head">
        <div>
          <div class="card-title"><i class="fa-solid fa-filter"></i>筛选</div>
          <div class="card-sub">当前设备：{{ live.current?.name || live.current?.id || '暂无设备' }}</div>
        </div>
        <div class="spacer"></div>
        <div class="segmented">
          <button v-for="t in tabs" :key="t.key" :class="{ active: tab === t.key }" @click="switchTab(t.key)">
            {{ t.label }}
          </button>
        </div>
      </div>

      <div v-if="tab === 'report'" class="wrap">
        <label class="date-pick">
          <i class="fa-regular fa-calendar" style="opacity: 0.6"></i>
          <input type="datetime-local" :value="fromTs" @change="onFrom" />
        </label>
        <span class="tiny muted">至</span>
        <label class="date-pick">
          <i class="fa-regular fa-calendar" style="opacity: 0.6"></i>
          <input type="datetime-local" :value="toTs" @change="onTo" />
        </label>
        <button class="text-btn" @click="setRange(24)">最近 24 小时</button>
        <button class="text-btn" @click="setRange(24 * 7)">最近 7 天</button>
        <div class="spacer"></div>
        <span class="badge muted">共 {{ total.toLocaleString() }} 条</span>
      </div>

      <div v-else-if="tab === 'alarm'" class="wrap">
        <div class="switch-row" style="border: 0; padding: 0; gap: 10px">
          <div>
            <div class="label" style="font-size: 13px">只看未恢复</div>
            <div class="desc">报警恢复后仍保留记录，勾选后只显示未处理项</div>
          </div>
          <mdui-switch :checked="onlyUnresolved" @change="onlyUnresolved = !!($event.target as any).checked"></mdui-switch>
        </div>
        <div class="spacer"></div>
        <span class="badge muted">{{ filteredAlarms.length }} 条</span>
      </div>

      <div v-else class="wrap">
        <span class="tiny muted">操作记录包含登录、下发、修改阈值与用户管理等动作，最多显示最近 200 条。</span>
        <div class="spacer"></div>
        <div class="segmented">
          <button v-for="n in [50, 100, 200]" :key="n" :class="{ active: opLimit === n }" @click="opLimit = n; load()">
            {{ n }} 条
          </button>
        </div>
      </div>
    </div>

    <div class="card flush section-gap">
      <div class="card-head" style="padding: 18px 18px 0; margin-bottom: 12px">
        <div>
          <div class="card-title"><i class="fa-solid fa-list-check"></i>{{ tabTitle }}</div>
          <div class="card-sub">{{ tabSub }}</div>
        </div>
        <div class="spacer"></div>
        <span class="tiny muted">每 5 秒自动刷新</span>
      </div>

      <div v-if="tab === 'operation'" class="table-wrap flush" style="border-left: 0; border-right: 0; border-bottom: 0; border-radius: 0">
        <table class="data">
          <thead><tr><th>时间</th><th>用户</th><th>动作</th><th>对象</th><th>IP</th></tr></thead>
          <tbody>
            <tr v-for="l in ops" :key="l.id">
              <td>{{ fmtTime(l.ts) }}</td>
              <td>{{ l.username || '—' }}</td>
              <td><span class="badge info">{{ l.action }}</span></td>
              <td>{{ l.target || '—' }}</td>
              <td class="mono">{{ l.ip }}</td>
            </tr>
            <tr v-if="!ops.length">
              <td colspan="5"><div class="empty"><i class="fa-solid fa-inbox"></i>{{ loading ? '加载中…' : '暂无记录' }}</div></td>
            </tr>
          </tbody>
        </table>
      </div>

      <div v-else-if="tab === 'report'" class="table-wrap flush" style="border-left: 0; border-right: 0; border-radius: 0; border-bottom: 0">
        <table class="data">
          <thead>
            <tr><th>时间</th><th>设备</th><th>温度</th><th>湿度</th><th>AQI</th><th>气压</th><th>光照 1</th><th>光照 2</th><th>风扇</th><th>人体</th></tr>
          </thead>
          <tbody>
            <tr v-for="r in reports" :key="r.device_id + r.ts">
              <td>{{ fmtTime(r.ts) }}</td>
              <td class="mono">{{ r.device_id }}</td>
              <td>{{ fmtNum(r.temperature, 1) }}</td>
              <td>{{ fmtNum(r.humidity, 0) }}</td>
              <td>{{ fmtNum(r.aqi, 0) }}</td>
              <td>{{ fmtNum(r.pressure, 1) }}</td>
              <td>{{ fmtNum(r.light1, 0) }}</td>
              <td>{{ fmtNum(r.light2, 0) }}</td>
              <td>{{ fmtNum(r.fan_rpm, 0) }}</td>
              <td><span class="badge" :class="r.presence ? 'info' : 'muted'">{{ r.presence ? '有人' : '无人' }}</span></td>
            </tr>
            <tr v-if="!reports.length">
              <td colspan="10"><div class="empty"><i class="fa-solid fa-inbox"></i>{{ loading ? '加载中…' : '暂无上报' }}</div></td>
            </tr>
          </tbody>
        </table>
      </div>

      <div v-else class="table-wrap flush" style="border-left: 0; border-right: 0; border-bottom: 0; border-radius: 0">
        <table class="data">
          <thead>
            <tr><th>时间</th><th>设备</th><th>指标</th><th>级别</th><th>当前值</th><th>阈值区间</th><th>状态</th></tr>
          </thead>
          <tbody>
            <tr v-for="a in filteredAlarms" :key="a.id">
              <td>{{ fmtTime(a.ts) }}</td>
              <td class="mono">{{ a.device_id }}</td>
              <td>{{ metricLabel(a.metric) }}</td>
              <td><span class="badge" :class="a.level === 'critical' ? 'danger' : 'warn'">{{ a.level }}</span></td>
              <td>{{ fmtNum(a.value, 1) }}</td>
              <td class="mono">{{ a.threshold_min ?? '−∞' }} ~ {{ a.threshold_max ?? '+∞' }}</td>
              <td><span class="badge" :class="a.resolved ? 'ok' : 'danger'">{{ a.resolved ? '已恢复' : '未处理' }}</span></td>
            </tr>
            <tr v-if="!filteredAlarms.length">
              <td colspan="7"><div class="empty"><i class="fa-solid fa-shield-halved"></i>暂无报警</div></td>
            </tr>
          </tbody>
        </table>
      </div>

      <div v-if="tab === 'report'" class="pager" style="padding: 14px 18px">
        <span>第 {{ page }} / {{ pages }} 页</span>
        <mdui-button variant="text" :disabled="page <= 1" @click="go(page - 1)">上一页</mdui-button>
        <mdui-button variant="text" :disabled="page >= pages" @click="go(page + 1)">下一页</mdui-button>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { api, type AlarmLog, type OperationLog, type Report } from '../api'
import { useLive } from '../stores/live'
import {
  daysAgo, fmtNum, fmtTime, fromInputValue, metricLabel, toInputValue,
} from '../utils'
import PageHead from '../components/PageHead.vue'

type TabKey = 'operation' | 'report' | 'alarm'

const live = useLive()

const tabs = [
  { key: 'operation' as const, label: '操作日志' },
  { key: 'report' as const, label: '上报日志' },
  { key: 'alarm' as const, label: '报警日志' },
]

const tab = ref<TabKey>('operation')
const ops = ref<OperationLog[]>([])
const reports = ref<Report[]>([])
const alarms = ref<AlarmLog[]>([])
const total = ref(0)
const page = ref(1)
const pages = computed(() => Math.max(1, Math.ceil(total.value / 50)))
const loading = ref(false)
const auto = ref(true)
const opLimit = ref(100)
const onlyUnresolved = ref(true)
const fromTs = ref(toInputValue(daysAgo(1)))
const toTs = ref(toInputValue(new Date()))
let timer: number | null = null

const tabTitle = computed(() => tabs.find((t) => t.key === tab.value)?.label || '日志')
const tabSub = computed(() => {
  if (tab.value === 'operation') return '记录操作人、对象、IP 与时间'
  if (tab.value === 'report') return '原始上报记录，按时间倒序分页'
  return '阈值越界触发与恢复记录'
})
const filteredAlarms = computed(() => (onlyUnresolved.value ? alarms.value.filter((a) => !a.resolved) : alarms.value))

function switchTab(k: TabKey) {
  tab.value = k
  page.value = 1
  load()
}

function onFrom(e: Event) {
  fromTs.value = (e.target as any).value || ''
  page.value = 1
  load()
}
function onTo(e: Event) {
  toTs.value = (e.target as any).value || ''
  page.value = 1
  load()
}
function setRange(h: number) {
  fromTs.value = toInputValue(new Date(Date.now() - h * 3600e3))
  toTs.value = toInputValue(new Date())
  page.value = 1
  load()
}

function go(p: number) {
  if (p < 1 || p > pages.value) return
  page.value = p
  load()
}

async function load() {
  loading.value = true
  try {
    if (tab.value === 'operation') {
      ops.value = await api.get<OperationLog[]>('/api/logs/operation', { limit: opLimit.value })
    } else if (tab.value === 'report') {
      const q: Record<string, unknown> = { page: page.value, size: 50 }
      if (live.filter) q.device = live.filter
      if (fromTs.value) q.from = new Date(fromInputValue(fromTs.value) || Date.now()).toISOString()
      if (toTs.value) q.to = new Date(fromInputValue(toTs.value) || Date.now()).toISOString()
      const r = await api.get<{ total: number; items: Report[] }>('/api/reports', q)
      reports.value = r.items || []
      total.value = r.total || 0
    } else {
      const q: Record<string, unknown> = { limit: 100 }
      if (live.filter) q.device = live.filter
      alarms.value = await api.get<AlarmLog[]>('/api/alarms', q)
    }
  } catch {
    /* 保留上次结果 */
  } finally {
    loading.value = false
  }
}

function toggleAuto() {
  auto.value = !auto.value
  if (auto.value) startTimer()
  else stopTimer()
}
function startTimer() {
  stopTimer()
  timer = window.setInterval(() => {
    if (auto.value && !loading.value) load()
  }, 5000)
}
function stopTimer() {
  if (timer !== null) window.clearInterval(timer)
  timer = null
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
  await load()
  startTimer()
})

onBeforeUnmount(stopTimer)
</script>
