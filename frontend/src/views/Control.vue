<template>
  <div class="page">
    <PageHead title="下发配置" :sub="subtitle">
      <span class="badge" :class="auth.canWrite ? 'info' : 'warn'">
        <i class="fa-solid" :class="auth.canWrite ? 'fa-pen-to-square' : 'fa-eye'"></i>
        {{ auth.canWrite ? '可下发' : '只读账号' }}
      </span>
    </PageHead>

    <div v-if="!live.current" class="card">
      <div class="empty"><i class="fa-solid fa-microchip"></i>还没有设备，接入 ESP32 后再下发指令</div>
    </div>

    <template v-else>
      <div v-if="!live.current.online" class="hint warn mb">
        <i class="fa-solid fa-triangle-exclamation"></i>
        <span>设备当前未连接，指令会滞留在 Broker，等到设备上线后才可能执行。建议检查 ESP32 电源、Wi-Fi 与设备密钥。</span>
      </div>

      <div class="split">
        <div class="card">
          <div class="card-head">
            <div>
              <div class="card-title"><i class="fa-solid fa-sliders"></i>执行器调节</div>
              <div class="card-sub">修改后需要点「下发指令」，设备回执会在右侧显示</div>
            </div>
            <div class="spacer"></div>
            <span v-if="dirty" class="badge warn">有未下发的修改</span>
            <span v-else class="badge ok">与设备一致</span>
          </div>

          <div class="mode-row" style="padding: 4px 0 12px; border-bottom: 1px solid var(--outline); margin-bottom: 6px">
            <div class="a-head" style="align-items: center; gap: 12px">
              <div>
                <div class="a-name">控制模式</div>
                <div class="a-desc">自动 / 手动 / AI 决策；下发执行器数值会自动切到手动</div>
              </div>
              <div class="spacer"></div>
              <div class="segmented">
                <button type="button" :class="{ active: mode === 'auto' }" :disabled="!auth.canWrite" @click="mode = 'auto'">自动控制</button>
                <button type="button" :class="{ active: mode === 'manual' }" :disabled="!auth.canWrite" @click="mode = 'manual'">手动控制</button>
                <button type="button" :class="{ active: mode === 'ai' }" :disabled="!auth.canWrite" @click="mode = 'ai'">AI 决策</button>
              </div>
            </div>
          </div>
          <div v-if="mode !== 'manual'" class="hint" style="margin: 8px 0 14px">
            <i class="fa-solid" :class="mode === 'auto' ? 'fa-robot' : 'fa-brain'"></i>
            <span v-if="mode === 'auto'">当前将下发「自动控制」模式，设备按本地阈值策略运行，执行器滑块不会下发。</span>
            <span v-else>当前将下发「AI 决策」模式，设备按已配置的 AI 决策间隔运行；执行器滑块不会下发。</span>
          </div>

          <div class="actuator">
            <div class="a-icon" :class="{ on: led1 > 0 }"><i class="fa-solid fa-lightbulb"></i></div>
            <div class="a-body">
              <div class="a-head">
                <span class="a-name">主灯 LED 1</span>
                <span class="badge" :class="led1 > 0 ? 'ok' : 'muted'">{{ led1 > 0 ? led1 + '%' : '关闭' }}</span>
                <span class="a-extra">
                  <mdui-switch :checked="led1 > 0" :disabled="!auth.canWrite || !manualMode" @change="toggleLed(1, $event)"></mdui-switch>
                </span>
              </div>
              <div class="a-desc">教室主照明，支持 0–100% 无级调光</div>
              <SliderRow v-model="led1" label="亮度" unit="%" :disabled="!auth.canWrite || !manualMode" />
            </div>
          </div>

          <div class="actuator">
            <div class="a-icon" :class="{ on: led2 > 0 }"><i class="fa-solid fa-lightbulb"></i></div>
            <div class="a-body">
              <div class="a-head">
                <span class="a-name">辅灯 LED 2</span>
                <span class="badge" :class="led2 > 0 ? 'ok' : 'muted'">{{ led2 > 0 ? led2 + '%' : '关闭' }}</span>
                <span class="a-extra">
                  <mdui-switch :checked="led2 > 0" :disabled="!auth.canWrite || !manualMode" @change="toggleLed(2, $event)"></mdui-switch>
                </span>
              </div>
              <div class="a-desc">黑板 / 讲台补光，可单独调节</div>
              <SliderRow v-model="led2" label="亮度" unit="%" :disabled="!auth.canWrite || !manualMode" />
            </div>
          </div>

          <div class="actuator">
            <div class="a-icon" :class="{ on: led3 > 0 }"><i class="fa-solid fa-wand-magic-sparkles"></i></div>
            <div class="a-body">
              <div class="a-head">
                <span class="a-name">氛围灯 LED 3</span>
                <span class="badge" :class="led3 > 0 ? 'ok' : 'muted'">{{ led3 > 0 ? led3 + '%' : '关闭' }}</span>
                <span class="a-extra">
                  <mdui-switch :checked="led3 > 0" :disabled="!auth.canWrite || !manualMode" @change="toggleLed(3, $event)"></mdui-switch>
                </span>
              </div>
              <div class="a-desc">演示 / 活动场景的氛围照明</div>
              <SliderRow v-model="led3" label="亮度" unit="%" :disabled="!auth.canWrite || !manualMode" />
            </div>
          </div>

          <div class="actuator">
            <div class="a-icon" :class="{ on: fan > 0 }"><i class="fa-solid fa-fan"></i></div>
            <div class="a-body">
              <div class="a-head">
                <span class="a-name">通风风扇</span>
                <span class="badge" :class="fan > 0 ? 'ok' : 'muted'">{{ fan > 0 ? fan + '%' : '关闭' }}</span>
                <span class="a-extra">
                  <mdui-switch :checked="fan > 0" :disabled="!auth.canWrite || !manualMode" @change="toggleFan($event)"></mdui-switch>
                </span>
              </div>
              <div class="a-desc">降温换气，实测转速 {{ act?.fan_rpm ?? '--' }} rpm</div>
              <SliderRow v-model="fan" label="转速" unit="%" :disabled="!auth.canWrite || !manualMode" />
            </div>
          </div>

          <div class="actuator">
            <div class="a-icon" :class="{ on: true }"><i class="fa-solid fa-compass"></i></div>
            <div class="a-body">
              <div class="a-head">
                <span class="a-name">舵机角度</span>
                <span class="badge info">{{ servo }}°</span>
              </div>
              <div class="a-desc">0–180 度，可用于窗帘或导流片</div>
              <SliderRow v-model="servo" label="角度" unit="°" :max="180" :disabled="!auth.canWrite || !manualMode" />
            </div>
          </div>

          <div class="actuator">
            <div class="a-icon" :class="{ on: buzzer }"><i class="fa-solid fa-bell"></i></div>
            <div class="a-body">
              <div class="a-head">
                <span class="a-name">蜂鸣器</span>
                <span class="badge" :class="buzzer ? 'danger' : 'muted'">{{ buzzer ? '启用' : '关闭' }}</span>
                <span class="a-extra">
                  <mdui-switch :checked="buzzer" :disabled="!auth.canWrite || !manualMode" @change="buzzer = !!($event.target as any).checked"></mdui-switch>
                </span>
              </div>
              <div class="a-desc">启用后本地报警提示音生效，考试期间请保持关闭</div>
            </div>
          </div>

          <div class="mdui-btn-row" style="margin-top: 18px">
            <div class="segmented">
              <button :disabled="!auth.canWrite || !manualMode" @click="setLights(100)">全亮</button>
              <button :disabled="!auth.canWrite || !manualMode" @click="setLights(50)">半亮</button>
              <button :disabled="!auth.canWrite || !manualMode" @click="setLights(0)">全关</button>
            </div>
            <button class="text-btn" :disabled="!auth.canWrite || !manualMode" @click="fan = 100"><i class="fa-solid fa-gauge-high"></i>最大风量</button>
            <button class="text-btn" :disabled="!auth.canWrite || !manualMode" @click="fan = 0"><i class="fa-solid fa-power-off"></i>停止</button>
          </div>

          <div class="card-foot">
            <span class="tiny muted">指令回执超时 6 秒</span>
            <div class="spacer"></div>
            <mdui-button variant="text" :disabled="!dirty" @click="syncFromDevice">
              <i slot="icon" class="fa-solid fa-rotate-left"></i>撤销修改
            </mdui-button>
            <mdui-button variant="filled" :disabled="!auth.canWrite || !live.current.online" @click="confirmOpen = true">
              <i slot="icon" class="fa-solid fa-paper-plane"></i>下发指令
            </mdui-button>
          </div>
        </div>

        <div>
          <div class="card">
            <div class="card-head">
              <div>
                <div class="card-title"><i class="fa-solid fa-microchip"></i>设备当前状态</div>
                <div class="card-sub">ESP32 最近一次上报的执行器状态</div>
              </div>
              <div class="spacer"></div>
              <button class="text-btn" :disabled="refreshing" @click="refreshState">
                <i class="fa-solid fa-rotate-right"></i>{{ refreshing ? '读取中…' : '重新读取' }}
              </button>
            </div>

            <div v-if="act" class="config-grid">
              <div class="config-item"><i class="fa-solid fa-lightbulb"></i>主灯 <b>{{ act.led1 ?? '--' }}%</b></div>
              <div class="config-item"><i class="fa-solid fa-lightbulb"></i>辅灯 <b>{{ act.led2 ?? '--' }}%</b></div>
              <div class="config-item"><i class="fa-solid fa-wand-magic-sparkles"></i>氛围灯 <b>{{ act.led3 ?? '--' }}%</b></div>
              <div class="config-item"><i class="fa-solid fa-fan"></i>风扇 <b>{{ act.fan_percent ?? 0 }}%</b></div>
              <div class="config-item"><i class="fa-solid fa-compass"></i>舵机 <b>{{ act.servo_angle ?? '--' }}°</b></div>
              <div class="config-item"><i class="fa-solid fa-bell"></i>蜂鸣器 <b>{{ act.buzzer ? '开' : '关' }}</b></div>
            </div>
            <div v-else class="empty" style="padding: 20px 0">
              <i class="fa-solid fa-satellite-dish"></i>尚未收到设备状态
            </div>

            <div v-if="act" class="tiny muted" style="margin-top: 12px">
              更新时间：{{ fmtTime(act.updated_at) }}（{{ relTime(act.updated_at) }}）
            </div>
          </div>

          <div class="card section-gap">
            <div class="card-head">
              <div>
                <div class="card-title"><i class="fa-solid fa-receipt"></i>指令回执</div>
                <div class="card-sub">设备订阅 mc/{{ live.current.id }}/cmd 后执行并回执</div>
              </div>
            </div>

            <div v-if="lastAck" class="status-block" style="padding-top: 0">
              <div class="status-icon" :class="lastAck.result === 'acked' ? 'on' : lastAck.result === 'failed' || lastAck.result === 'timeout' ? 'off' : ''">
                <i class="fa-solid" :class="lastAckIcon"></i>
              </div>
              <div style="min-width: 0">
                <div class="status-title">{{ ackText }}</div>
                <div class="status-desc mono">#{{ lastAck.id }}</div>
                <div v-if="lastAck.latency" class="status-desc">端到端延迟 {{ lastAck.latency }} ms</div>
              </div>
              <div style="margin-left: auto">
                <span class="badge" :class="ackTone">{{ resultLabel(lastAck.result) }}</span>
              </div>
            </div>
            <div v-else class="empty" style="padding: 20px 0">
              <i class="fa-solid fa-paper-plane"></i>
              下发一条指令后，这里会显示设备回执
            </div>
          </div>

          <div class="hint section-gap">
            <i class="fa-solid fa-shield-halved"></i>
            <span>
              指令通过 MQTT 主题 <code class="inline">mc/{id}/cmd</code> 下发，设备执行后回执到
              <code class="inline">cmd_ack</code>。只读账号无法下发；设备不可用时按钮会被禁用。
            </span>
          </div>
        </div>
      </div>
    </template>

    <mdui-dialog :open="confirmOpen" @closed="confirmOpen = false">
      <span slot="headline">确认下发</span>
      <div slot="description">
        将向 <b>{{ live.current?.id }}</b> 下发「{{ modeLabel }}」配置，设备会立即执行。学生正在上课时请谨慎调节亮度与蜂鸣器。
      </div>
      <mdui-button slot="action" variant="text" @click="confirmOpen = false">取消</mdui-button>
      <mdui-button slot="action" variant="filled" :loading="sending" @click="send">确认下发</mdui-button>
    </mdui-dialog>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { snackbar } from 'mdui'
import { api, type ActuatorLog, type ActuatorState } from '../api'
import { useAuth } from '../stores/auth'
import { useLive } from '../stores/live'
import { fmtTime, relTime, resultLabel } from '../utils'
import PageHead from '../components/PageHead.vue'
import SliderRow from '../components/SliderRow.vue'

const live = useLive()
const auth = useAuth()

const led1 = ref(60)
const led2 = ref(40)
const led3 = ref(30)
const fan = ref(0)
const servo = ref(90)
const buzzer = ref(false)
const mode = ref<'auto' | 'manual' | 'ai'>('manual')
const sentMode = ref<'auto' | 'manual' | 'ai'>('manual')
const confirmOpen = ref(false)
const sending = ref(false)
const refreshing = ref(false)

interface AckState {
  id: string
  result: 'sent' | 'acked' | 'failed' | 'timeout'
  latency?: number | null
  error?: string
}
const lastAck = ref<AckState | null>(null)

const act = computed(() => live.current?.actuator || null)
const manualMode = computed(() => mode.value === 'manual')
const modeLabel = computed(() => (mode.value === 'auto' ? '自动控制' : mode.value === 'ai' ? 'AI 决策' : '手动控制'))

const subtitle = computed(() => {
  if (!live.current) return '请选择设备'
  return `${live.current.name || live.current.id} · 主题 mc/${live.current.id}/cmd`
})

const payload = computed(() => {
  if (mode.value === 'auto' || mode.value === 'ai') return { mode: mode.value }
  return {
    mode: 'manual',
    led1: led1.value, led2: led2.value, led3: led3.value,
    fan_percent: fan.value, servo_angle: servo.value, buzzer: buzzer.value,
  }
})

const dirty = computed(() => {
  const a = act.value
  if (!a) return true
  return (
    mode.value !== sentMode.value ||
    (a.led1 ?? -1) !== led1.value ||
    (a.led2 ?? -1) !== led2.value ||
    (a.led3 ?? -1) !== led3.value ||
    (a.fan_percent ?? -1) !== fan.value ||
    (a.servo_angle ?? -1) !== servo.value ||
    !!a.buzzer !== buzzer.value
  )
})

const ackText = computed(() => {
  const a = lastAck.value
  if (!a) return ''
  if (a.result === 'acked') return `设备已确认${a.latency ? ' · ' + a.latency + ' ms' : ''}`
  if (a.result === 'failed') return `设备执行失败${a.error ? '：' + a.error : ''}`
  if (a.result === 'timeout') return '已下发，但设备未在 6 秒内回执'
  return '已下发，等待设备回执…'
})

const ackTone = computed(() => {
  const r = lastAck.value?.result
  return r === 'acked' ? 'ok' : r === 'failed' || r === 'timeout' ? 'danger' : 'warn'
})

const lastAckIcon = computed(() => {
  const r = lastAck.value?.result
  if (r === 'acked') return 'fa-circle-check'
  if (r === 'failed') return 'fa-circle-xmark'
  if (r === 'timeout') return 'fa-clock'
  return 'fa-paper-plane'
})

function applyState(a: ActuatorState | null | undefined) {
  if (!a) return
  if (a.led1 != null) led1.value = a.led1
  if (a.led2 != null) led2.value = a.led2
  if (a.led3 != null) led3.value = a.led3
  if (a.fan_percent != null) fan.value = a.fan_percent
  if (a.servo_angle != null) servo.value = a.servo_angle
  if (a.buzzer != null) buzzer.value = a.buzzer
}

function applyModeFromState(a: ActuatorState | null | undefined) {
  if (!a) return
  // AI 模式目前不在 ActuatorState 中回传；手动/自动可由 manual 判定。
  mode.value = a.manual ? 'manual' : 'auto'
  sentMode.value = mode.value
}

function toggleLed(which: 1 | 2 | 3, e: Event) {
  const on = !!(e.target as any).checked
  const cur = which === 1 ? led1 : which === 2 ? led2 : led3
  const next = on ? (cur.value > 0 ? cur.value : 60) : 0
  if (which === 1) led1.value = next
  else if (which === 2) led2.value = next
  else led3.value = next
}

function toggleFan(e: Event) {
  const on = !!(e.target as any).checked
  fan.value = on ? (fan.value > 0 ? fan.value : 50) : 0
}

function setLights(v: number) {
  led1.value = v
  led2.value = v
  led3.value = v
}

async function syncFromDevice() {
  const id = live.current?.id
  if (!id) return
  try {
    const s = await api.get<ActuatorState>(`/api/devices/${id}/actuator`)
    applyState(s)
    applyModeFromState(s)
    snackbar({ message: '已恢复为设备当前状态' })
  } catch {
    snackbar({ message: '读取失败' })
  }
}

async function refreshState() {
  const id = live.current?.id
  if (!id) return
  refreshing.value = true
  try {
    const s = await api.get<ActuatorState>(`/api/devices/${id}/actuator`)
    if (live.current) live.current.actuator = s
    applyState(s)
    applyModeFromState(s)
    snackbar({ message: '已同步设备状态' })
  } catch {
    snackbar({ message: '设备暂未上报状态' })
  } finally {
    refreshing.value = false
  }
}

async function send() {
  const id = live.current?.id
  if (!id) return
  sending.value = true
  try {
    const r = await api.put<{ id: string }>(`/api/devices/${id}/actuator`, payload.value)
    sentMode.value = mode.value
    confirmOpen.value = false
    snackbar({ message: '指令已下发，等待设备回执' })
    lastAck.value = { id: r.id, result: 'sent' }
    void pollAck(r.id)
  } catch (e: any) {
    snackbar({ message: e?.message || '下发失败' })
  } finally {
    sending.value = false
  }
}

async function pollAck(id: string) {
  const deviceId = live.current?.id
  for (let i = 0; i < 6; i++) {
    await new Promise((r) => setTimeout(r, 1000))
    try {
      const logs = await api.get<ActuatorLog[]>(`/api/devices/${deviceId}/actuator/logs`, { limit: 5 })
      const hit = logs.find((l) => l.command_id === id)
      if (hit && hit.result !== 'sent') {
        lastAck.value = { id, result: hit.result, latency: hit.latency_ms, error: hit.error }
        return
      }
    } catch {
      /* 忽略单次失败 */
    }
  }
  lastAck.value = { id, result: 'timeout' }
}

// 第一次拿到某台设备的状态时无条件灌入；之后只在用户没有改动时跟随推送
const hydratedFor = ref('')
watch(
  () => act.value,
  (a) => {
    if (!a) return
    const id = live.current?.id || ''
    if (hydratedFor.value !== id) {
      applyState(a)
      applyModeFromState(a)
      hydratedFor.value = id
      return
    }
    if (!dirty.value) applyState(a)
  },
  { immediate: true },
)

watch(
  () => live.current?.id,
  (id) => {
    lastAck.value = null
    hydratedFor.value = ''
    if (act.value && id) {
      applyState(act.value)
      applyModeFromState(act.value)
      hydratedFor.value = id
    }
  },
)

onMounted(async () => {
  await live.init()
  if (act.value) {
    applyState(act.value)
    applyModeFromState(act.value)
    hydratedFor.value = live.current?.id || ''
  }
})
</script>
