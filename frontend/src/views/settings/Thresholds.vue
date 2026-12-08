<template>
  <div class="page">
    <PageHead title="报警阈值" sub="越界并持续设定秒数后才会落一条报警，避免瞬时抖动误报">
      <span class="badge muted">{{ rows.length }} 条规则</span>
      <mdui-button variant="outlined" @click="load">
        <i slot="icon" class="fa-solid fa-rotate-right"></i>刷新
      </mdui-button>
    </PageHead>

    <div class="card">
      <div class="card-head">
        <div>
          <div class="card-title"><i class="fa-solid fa-bell"></i>阈值规则</div>
          <div class="card-sub">上限 / 下限留空表示不限制；修改后点右侧保存</div>
        </div>
        <div class="spacer"></div>
        <span class="badge" :class="auth.canWrite ? 'ok' : 'warn'">{{ auth.canWrite ? '可编辑' : '只读' }}</span>
      </div>

      <div class="threshold-row head">
        <div>指标</div>
        <div>下限</div>
        <div>上限</div>
        <div>持续（秒）</div>
        <div>启用</div>
        <div style="text-align: right">操作</div>
      </div>

      <div v-for="(t, i) in rows" :key="t.metric" class="threshold-row">
        <div class="threshold-name">
          <span class="ti"><i :class="['fa-solid', metricMeta(t.metric).icon]" :style="{ color: metricMeta(t.metric).color }"></i></span>
          <div>
            <div>{{ metricMeta(t.metric).label }}</div>
            <div class="tm mono">{{ t.metric }}</div>
          </div>
        </div>
        <input
          class="num-input"
          type="number"
          placeholder="不限"
          :value="t.min_value ?? ''"
          :disabled="!auth.canWrite"
          @input="rows[i].min_value = toNum($event)"
        />
        <input
          class="num-input"
          type="number"
          placeholder="不限"
          :value="t.max_value ?? ''"
          :disabled="!auth.canWrite"
          @input="rows[i].max_value = toNum($event)"
        />
        <input
          class="num-input"
          type="number"
          min="0"
          :value="t.duration_sec"
          :disabled="!auth.canWrite"
          @input="rows[i].duration_sec = toNum($event) ?? 0"
        />
        <mdui-switch
          :checked="t.enabled"
          :disabled="!auth.canWrite"
          @change="rows[i].enabled = !!($event.target as any).checked"
        ></mdui-switch>
        <div style="display: flex; justify-content: flex-end; gap: 4px">
          <mdui-button variant="text" :disabled="!auth.canWrite" @click="save(t)">
            <i slot="icon" class="fa-solid fa-floppy-disk"></i>保存
          </mdui-button>
          <mdui-button-icon v-if="auth.isAdmin" title="删除" @click="remove(t)">
            <i class="fa-solid fa-trash"></i>
          </mdui-button-icon>
        </div>
      </div>

      <div v-if="!rows.length" class="empty">
        <i class="fa-solid fa-bell-slash"></i>还没有阈值规则，先在下方添加一个指标
      </div>
    </div>

    <div class="card section-gap">
      <div class="card-head">
        <div>
          <div class="card-title"><i class="fa-solid fa-sliders"></i>ESP32 自动控制策略</div>
          <div class="card-sub">
            这些参数会通过 MQTT 写入 ESP32 的 NVS，设备自动照明、自动通风、无人延时按此执行。
            AQI、温度、湿度上限直接跟随上方阈值规则，修改规则后点「下发到 ESP32」即可同步到设备。
          </div>
        </div>
        <div class="spacer"></div>
        <span class="badge" :class="live.current?.online ? 'ok' : 'danger'">
          {{ live.current?.name || live.current?.id || '暂无设备' }} · {{ live.current?.online ? '在线' : '离线' }}
        </span>
      </div>

      <div class="form-grid">
        <label class="field-block">
          <span class="field-label">室外开灯阈值（光照 2，%）</span>
          <input v-model.number="policy.outdoor" class="num-input" type="number" min="0" max="100" :disabled="!canWrite" />
        </label>
        <label class="field-block">
          <span class="field-label">室内目标光照（光照 1，%）</span>
          <input v-model.number="policy.hold" class="num-input" type="number" min="0" max="100" :disabled="!canWrite" />
        </label>
        <label class="field-block">
          <span class="field-label">AQI 上限（跟随阈值规则）</span>
          <input class="num-input" type="number" :value="rowMax('aqi', policy.aqi)" disabled />
        </label>
        <label class="field-block">
          <span class="field-label">温度上限（跟随阈值规则）</span>
          <input class="num-input" type="number" :value="rowMax('temperature', policy.temperature)" disabled />
        </label>
        <label class="field-block">
          <span class="field-label">湿度上限（跟随阈值规则）</span>
          <input class="num-input" type="number" :value="rowMax('humidity', policy.humidity)" disabled />
        </label>
        <label class="field-block">
          <span class="field-label">无人关风扇延时（秒）</span>
          <input v-model.number="policy.fan_timeout" class="num-input" type="number" min="1" max="86400" :disabled="!canWrite" />
        </label>
        <label class="field-block">
          <span class="field-label">无人关灯延时（秒）</span>
          <input v-model.number="policy.light_timeout" class="num-input" type="number" min="1" max="86400" :disabled="!canWrite" />
        </label>
        <label class="field-block">
          <span class="field-label">自动调光开始（HH:MM）</span>
          <input v-model="policy.start" class="num-input" type="time" :disabled="!canWrite" />
        </label>
        <label class="field-block">
          <span class="field-label">自动调光结束（HH:MM）</span>
          <input v-model="policy.end" class="num-input" type="time" :disabled="!canWrite" />
        </label>
      </div>

      <div class="card-foot">
        <span class="tiny muted">开始与结束相同表示全天允许自动调光，支持跨午夜。</span>
        <div class="spacer"></div>
        <mdui-button variant="text" :disabled="!canWrite" @click="resetPolicy">
          <i slot="icon" class="fa-solid fa-rotate-left"></i>恢复默认
        </mdui-button>
        <mdui-button variant="filled" :disabled="!canWrite || !live.current?.online" :loading="sending" @click="pushPolicy">
          <i slot="icon" class="fa-solid fa-paper-plane"></i>下发到 ESP32
        </mdui-button>
      </div>
      <div v-if="live.current && !live.current.online" class="hint warn" style="margin-top: 12px">
        <i class="fa-solid fa-triangle-exclamation"></i>
        <span>设备离线，暂时不能下发；设备上线后再保存。</span>
      </div>
    </div>

    <div class="card section-gap">
      <div class="card-head">
        <div>
          <div class="card-title"><i class="fa-solid fa-plus"></i>新增指标阈值</div>
          <div class="card-sub">默认先创建为「未启用」，填好上下限后再打开开关</div>
        </div>
      </div>
      <div class="wrap">
        <mdui-text-field
          label="指标名"
          :value="newMetric"
          style="max-width: 240px"
          @input="newMetric = ($event.target as any).value"
        ></mdui-text-field>
        <mdui-button variant="filled" :disabled="!newMetric.trim()" @click="addNew">
          <i slot="icon" class="fa-solid fa-plus"></i>添加
        </mdui-button>
        <div class="spacer"></div>
        <div class="wrap">
          <span class="tiny muted">快捷：</span>
          <button v-for="m in suggestions" :key="m" class="text-btn" @click="newMetric = m">{{ m }}</button>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { snackbar } from 'mdui'
import { api, type Threshold } from '../../api'
import { useAuth } from '../../stores/auth'
import { metricMeta } from '../../utils'
import { useLive } from '../../stores/live'
import PageHead from '../../components/PageHead.vue'

const auth = useAuth()
const live = useLive()
const rows = ref<Threshold[]>([])
const sending = ref(false)
const policy = reactive({
  outdoor: 50,
  hold: 50,
  aqi: 100,
  temperature: 30,
  humidity: 60,
  fan_timeout: 60,
  light_timeout: 60,
  start: '18:00',
  end: '06:00',
})
const canWrite = computed(() => auth.canWrite)
const newMetric = ref('')
const suggestions = ['temperature', 'humidity', 'aqi', 'pressure', 'light1', 'light2', 'fan_rpm']

function toNum(e: Event): number | null {
  const v = (e.target as any).value
  if (v === '' || v === null || v === undefined) return null
  const n = Number(v)
  return Number.isNaN(n) ? null : n
}

async function load() {
  try {
    rows.value = await api.get<Threshold[]>('/api/thresholds')
  } catch (e: any) {
    snackbar({ message: e?.message || '加载失败' })
  }
}

async function save(t: Threshold) {
  try {
    await api.put('/api/thresholds', t)
    snackbar({ message: `${metricMeta(t.metric).label} 阈值已保存` })
    await load()
  } catch (e: any) {
    snackbar({ message: e?.message || '保存失败' })
  }
}

async function remove(t: Threshold) {
  if (!auth.isAdmin) return
  try {
    await api.del(`/api/thresholds/${t.id}`)
    snackbar({ message: '已删除' })
    await load()
  } catch (e: any) {
    snackbar({ message: e?.message || '删除失败' })
  }
}

async function addNew() {
  const metric = newMetric.value.trim()
  if (!metric) return
  try {
    await api.put('/api/thresholds', { metric, duration_sec: 10, enabled: false })
    newMetric.value = ''
    await load()
    snackbar({ message: '已添加，请填写阈值后保存' })
  } catch (e: any) {
    snackbar({ message: e?.message || '添加失败' })
  }
}

function rowMax(metric: string, fallback: number): number {
  const row = rows.value.find((r) => r.metric === metric)
  return row?.max_value != null ? Number(row.max_value) : fallback
}

function defaultPolicy() {
  const find = (metric: string) => rows.value.find((r) => r.metric === metric)
  return {
    outdoor: 50,
    hold: 50,
    aqi: Number(find('aqi')?.max_value ?? 100),
    temperature: Number(find('temperature')?.max_value ?? 30),
    humidity: Number(find('humidity')?.max_value ?? 60),
    fan_timeout: 60,
    light_timeout: 60,
    start: '18:00',
    end: '06:00',
  }
}

function resetPolicy() {
  Object.assign(policy, defaultPolicy())
  localStorage.removeItem('mc_esp32_policy')
}

async function pushPolicy() {
  if (!live.current) {
    snackbar({ message: '还没有可用设备' })
    return
  }
  sending.value = true
  try {
    const payload = {
      ...policy,
      aqi: rowMax('aqi', policy.aqi),
      temperature: rowMax('temperature', policy.temperature),
      humidity: rowMax('humidity', policy.humidity),
    }
    const r = await api.put<{ id: string }>(`/api/devices/${live.current.id}/thresholds`, payload)
    localStorage.setItem('mc_esp32_policy', JSON.stringify(payload))
    await load()
    snackbar({ message: `自动控制策略已下发，指令 #${r.id}` })
  } catch (e: any) {
    snackbar({ message: e?.message || '下发失败' })
  } finally {
    sending.value = false
  }
}

onMounted(async () => {
  await live.init()
  await load()
  const saved = localStorage.getItem('mc_esp32_policy')
  if (saved) {
    try {
      Object.assign(policy, JSON.parse(saved))
    } catch {
      Object.assign(policy, defaultPolicy())
    }
  } else {
    Object.assign(policy, defaultPolicy())
  }
})
</script>
