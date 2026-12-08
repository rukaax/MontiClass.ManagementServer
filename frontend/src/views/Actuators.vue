<template>
  <div class="page">
    <PageHead title="执行器" :sub="subtitle">
      <mdui-button variant="outlined" @click="$router.push('/control')">
        <i slot="icon" class="fa-solid fa-tower-broadcast"></i>前往下发
      </mdui-button>
    </PageHead>

    <div class="grid cols-3">
      <StatTile icon="fa-lightbulb" label="主灯亮度" :value="pct(act?.led1)" unit="%" hint="LED 1 · 0 – 100%" color="var(--c-light)" :progress="act?.led1 ?? 0" />
      <StatTile icon="fa-lightbulb" label="辅灯亮度" :value="pct(act?.led2)" unit="%" hint="LED 2 · 0 – 100%" color="#c77700" :progress="act?.led2 ?? 0" />
      <StatTile icon="fa-wand-magic-sparkles" label="氛围灯" :value="pct(act?.led3)" unit="%" hint="LED 3 · 0 – 100%" color="#8e6bbf" :progress="act?.led3 ?? 0" />
      <StatTile icon="fa-fan" label="风扇占空比" :value="pct(act?.fan_percent)" unit="%" :hint="`实测 ${act?.fan_rpm ?? '--'} rpm`" color="var(--c-fan)" :progress="act?.fan_percent ?? 0" />
      <StatTile icon="fa-compass" label="舵机角度" :value="act?.servo_angle ?? '--'" unit="°" hint="0 – 180 度" color="#5e7fb8" :progress="act?.servo_angle == null ? 0 : (act.servo_angle / 180) * 100" />
      <StatTile icon="fa-bell" label="蜂鸣器" :value="act?.buzzer ? '启用' : '关闭'" :hint="act?.manual ? '手动模式' : '自动模式'" color="var(--c-temp)" />
    </div>

    <div class="split section-gap">
      <div class="card">
        <div class="card-head">
          <div>
            <div class="card-title"><i class="fa-solid fa-sliders"></i>当前执行器状态</div>
            <div class="card-sub">设备最近一次上报的状态，MQTT 推送会实时刷新</div>
          </div>
          <div class="spacer"></div>
          <span class="badge" :class="act?.manual ? 'warn' : 'muted'">{{ act?.manual ? '手动模式' : '自动模式' }}</span>
        </div>

        <div v-if="act" class="config-grid">
          <div class="config-item"><i class="fa-solid fa-lightbulb"></i>主灯 <b>{{ pct(act.led1) }}</b></div>
          <div class="config-item"><i class="fa-solid fa-lightbulb"></i>辅灯 <b>{{ pct(act.led2) }}</b></div>
          <div class="config-item"><i class="fa-solid fa-wand-magic-sparkles"></i>氛围灯 <b>{{ pct(act.led3) }}</b></div>
          <div class="config-item"><i class="fa-solid fa-fan"></i>风扇目标 <b>{{ pct(act.fan_percent) }}</b></div>
          <div class="config-item"><i class="fa-solid fa-gauge-high"></i>实测转速 <b>{{ act.fan_rpm ?? '--' }} rpm</b></div>
          <div class="config-item"><i class="fa-solid fa-compass"></i>舵机 <b>{{ act.servo_angle ?? '--' }}°</b></div>
          <div class="config-item"><i class="fa-solid fa-bell"></i>蜂鸣器 <b>{{ act.buzzer ? '启用' : '关闭' }}</b></div>
          <div class="config-item"><i class="fa-solid fa-hand"></i>控制模式 <b>{{ act.manual ? '手动' : '自动' }}</b></div>
        </div>
        <div v-else class="empty">
          <i class="fa-solid fa-sliders"></i>
          还没有收到执行器状态，设备连接后会自动上报
        </div>

        <div v-if="act" class="tiny muted" style="margin-top: 14px">
          状态时间：{{ fmtTime(act.updated_at) }}（{{ relTime(act.updated_at) }}）
        </div>
      </div>

      <div class="card">
        <div class="card-head">
          <div>
            <div class="card-title"><i class="fa-solid fa-microchip"></i>设备信息</div>
            <div class="card-sub">用于确认命令下发到正确的教室</div>
          </div>
        </div>

        <div v-if="live.current" class="status-block" style="padding-top: 0">
          <div class="status-icon">
            <i class="fa-solid fa-microchip"></i>
          </div>
          <div style="min-width: 0">
            <div class="status-title">{{ live.current.name || live.current.id }}</div>
            <div class="status-desc">
              <span class="mono">{{ live.current.id }}</span>
            </div>
            <div class="status-desc">最后上报：{{ live.current.last_seen ? relTime(live.current.last_seen) : '从未' }}</div>
          </div>
        </div>

        <table v-if="live.current" class="data" style="margin-top: 8px">
          <tbody>
            <tr><td class="muted">位置</td><td>{{ live.current.location || '未设置' }}</td></tr>
            <tr><td class="muted">型号</td><td>{{ live.current.model || '—' }}</td></tr>
            <tr><td class="muted">固件</td><td class="mono">{{ live.current.firmware || '—' }}</td></tr>
            <tr><td class="muted">最近上报</td><td>{{ live.current.last_seen ? fmtTime(live.current.last_seen) : '—' }}</td></tr>
          </tbody>
        </table>

        <div class="hint" style="margin-top: 14px">
          <i class="fa-solid fa-circle-info"></i>
          <span>这里只读展示。需要调节亮度、风扇或蜂鸣器，请到「下发配置」页面。</span>
        </div>
      </div>
    </div>

    <div class="card flush section-gap">
      <div class="card-head" style="padding: 18px 18px 0; margin-bottom: 12px">
        <div>
          <div class="card-title"><i class="fa-solid fa-list-check"></i>控制记录</div>
          <div class="card-sub">最近 {{ logs.length }} 条 · 指令回执延迟由设备 cmd_ack 计算</div>
        </div>
        <div class="spacer"></div>
        <button class="text-btn" @click="loadLogs"><i class="fa-solid fa-rotate-right"></i>刷新</button>
      </div>

      <div class="table-wrap flush" style="border-left: 0; border-right: 0; border-bottom: 0; border-radius: 0">
        <table class="data">
          <thead>
            <tr><th>时间</th><th>操作人</th><th>来源</th><th>指令</th><th>结果</th><th>回执延迟</th></tr>
          </thead>
          <tbody>
            <tr v-for="l in logs" :key="l.id">
              <td>{{ fmtTime(l.ts) }}</td>
              <td>{{ l.operator || '—' }}</td>
              <td><span class="badge muted">{{ sourceLabel(l.source) }}</span></td>
              <td class="mono">{{ summarize(l.command) }}</td>
              <td>
                <span class="badge" :class="l.result === 'acked' ? 'ok' : l.result === 'failed' ? 'danger' : 'warn'" :title="l.error || ''">
                  {{ resultLabel(l.result) }}
                </span>
              </td>
              <td class="mono">{{ l.latency_ms != null ? l.latency_ms + ' ms' : '—' }}</td>
            </tr>
            <tr v-if="!logs.length">
              <td colspan="6"><div class="empty"><i class="fa-solid fa-list-check"></i>还没有控制记录</div></td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { api, type ActuatorLog } from '../api'
import { useLive } from '../stores/live'
import { fmtTime, relTime, resultLabel } from '../utils'
import PageHead from '../components/PageHead.vue'
import StatTile from '../components/StatTile.vue'

const live = useLive()
const logs = ref<ActuatorLog[]>([])
let timer: number | null = null

const act = computed(() => live.current?.actuator || null)
const subtitle = computed(() => {
  if (!live.current) return '尚未选择设备'
  return `${live.current.name || live.current.id}${live.current.location ? ' · ' + live.current.location : ''}`
})

function pct(v: number | null | undefined) {
  return v === null || v === undefined ? '--' : v
}

function sourceLabel(s: string) {
  return { web: 'Web 端', android: '安卓 App', system: '系统', api: 'API' }[s] || s || '—'
}

function summarize(cmd: Record<string, unknown> | null | undefined) {
  if (cmd && (cmd as any).thresholds) return '自动控制策略'
  const map: Record<string, string> = {
    led1: 'L1', led2: 'L2', led3: 'L3', fan_percent: '风扇', servo_angle: '舵机', buzzer: '蜂鸣',
  }
  const parts = Object.entries(cmd || {})
    .filter(([k]) => map[k])
    .map(([k, v]) => `${map[k]}=${v}`)
  return parts.join('  ') || '—'
}

async function loadLogs() {
  const id = live.current?.id
  if (!id) return
  try {
    logs.value = await api.get<ActuatorLog[]>(`/api/devices/${id}/actuator/logs`, { limit: 30 })
  } catch {
    /* 保留上一次结果 */
  }
}

watch(
  () => live.current?.id,
  () => {
    logs.value = []
    loadLogs()
  },
)

onMounted(async () => {
  await live.init()
  await loadLogs()
  timer = window.setInterval(loadLogs, 10000)
})

onBeforeUnmount(() => {
  if (timer !== null) window.clearInterval(timer)
})
</script>
