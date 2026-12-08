<template>
  <div class="page">
    <PageHead title="AI 助手" sub="读取实时/历史环境，生成执行器与阈值配置；下发前默认需要你确认">
      <span class="badge" :class="aiStatus?.configured ? 'ok' : 'warn'">
        <span class="dot" :class="aiStatus?.configured ? 'live' : ''"></span>
        {{ aiStatus?.configured ? aiStatus.model : '未配置模型' }}
      </span>
      <mdui-button variant="outlined" @click="clearChat">
        <i slot="icon" class="fa-solid fa-broom"></i>清空对话
      </mdui-button>
    </PageHead>

    <div v-if="aiStatus && !aiStatus.configured" class="hint warn mb">
      <i class="fa-solid fa-key"></i>
      <span>
        AI 模型尚未配置。
        <router-link v-if="auth.isAdmin" to="/settings/ai">去「系统设置 → AI 模型」填写 Base URL、模型和 API Key</router-link>
        <span v-else>请联系管理员在「系统设置 → AI 模型」中配置。</span>
      </span>
    </div>

    <div class="ai-layout">
      <div class="card ai-chat">
        <div ref="chatEl" class="ai-messages">
          <div v-for="(m, i) in messages" :key="i" class="ai-msg" :class="m.role">
            <div class="ai-avatar">
              <i :class="['fa-solid', m.role === 'user' ? 'fa-user' : m.role === 'system' ? 'fa-circle-info' : 'fa-robot']"></i>
            </div>
            <div class="ai-bubble">{{ m.content }}</div>
          </div>
          <div v-if="sending" class="ai-msg assistant">
            <div class="ai-avatar"><i class="fa-solid fa-robot"></i></div>
            <div class="ai-bubble ai-thinking">
              <span></span><span></span><span></span>
            </div>
          </div>
        </div>

        <div class="ai-composer">
          <textarea
            v-model="input"
            rows="2"
            placeholder="例如：现在教室环境怎么样？把灯光调到 60%、风扇 40%。"
            :disabled="!aiStatus?.configured || sending"
            @keydown.enter.exact.prevent="send()"
          ></textarea>
          <div class="ai-composer-foot">
            <label class="ai-check">
              <input v-model="requireConfirm" type="checkbox" />
              下发前确认
            </label>
            <span v-if="!requireConfirm" class="tiny" style="color: var(--warn)">已关闭确认，AI 提案将直接下发</span>
            <div class="spacer"></div>
            <span class="tiny muted">Enter 发送 · Shift+Enter 换行</span>
            <mdui-button variant="filled" :disabled="!canSend" :loading="sending" @click="send()">
              <i slot="icon" class="fa-solid fa-paper-plane"></i>发送
            </mdui-button>
          </div>
        </div>
      </div>

      <aside class="ai-side">
        <div class="card">
          <div class="card-head">
            <div>
              <div class="card-title"><i class="fa-solid fa-microchip"></i>当前设备</div>
              <div class="card-sub">{{ live.current?.location || '未设置位置' }}</div>
            </div>
            <div class="spacer"></div>
            <span class="badge" :class="live.current?.online ? 'ok' : 'danger'">
              {{ live.current?.online ? '在线' : '离线' }}
            </span>
          </div>
          <div class="status-block" style="padding: 0">
            <div class="status-icon"><i class="fa-solid fa-school"></i></div>
            <div>
              <div class="status-title">{{ live.current?.name || '暂无设备' }}</div>
              <div class="status-desc mono">{{ live.current?.id || '—' }}</div>
            </div>
          </div>
          <div v-if="live.current?.latest" class="tiny muted" style="margin-top: 10px">
            最近上报 {{ relTime(live.current.latest.ts) }} · {{ fmtNum(live.current.latest.temperature, 1) }} ℃ ·
            {{ fmtNum(live.current.latest.humidity, 0) }}% RH
          </div>
        </div>

        <div class="card section-gap">
          <div class="card-head">
            <div class="card-title"><i class="fa-solid fa-lightbulb"></i>可以这样问</div>
          </div>
          <div class="ai-prompts">
            <button v-for="p in prompts" :key="p" @click="ask(p)">{{ p }}</button>
          </div>
        </div>

        <div class="hint section-gap">
          <i class="fa-solid fa-shield-halved"></i>
          <span>
            AI 只负责读数和生成配置提案，不会直接操作设备。弹窗确认后，浏览器才会调用现有执行器/阈值接口。
            只读账号只能查询。
          </span>
        </div>
      </aside>
    </div>

    <div v-if="current" class="ai-modal-mask" @click.self="cancelCurrent">
      <div class="ai-modal">
        <div class="card-head">
          <div>
            <div class="card-title"><i class="fa-solid fa-triangle-exclamation"></i>确认下发配置</div>
            <div class="card-sub">
              目标设备 {{ live.current?.name || current.device_id }} · {{ current.title }}
              <span v-if="pending.length > 1">（还有 {{ pending.length - 1 }} 个待确认）</span>
            </div>
          </div>
        </div>
        <div class="ai-modal-body">
          <div class="ai-summary">
            <div v-for="(s, i) in current.summary" :key="i" class="ai-summary-row">
              <i class="fa-solid fa-check"></i><span>{{ s }}</span>
            </div>
          </div>
          <details>
            <summary class="tiny muted" style="cursor: pointer">查看完整报文</summary>
            <pre class="code" style="margin-top: 8px">{{ prettyPayload }}</pre>
          </details>
        </div>
        <div class="card-foot">
          <span v-if="!live.current?.online" class="tiny" style="color: var(--warn)">设备当前离线，下发可能丢失</span>
          <div class="spacer"></div>
          <mdui-button variant="text" :disabled="applying" @click="cancelCurrent">取消</mdui-button>
          <mdui-button variant="filled" :disabled="applying || !auth.canWrite || !live.current?.online" :loading="applying" @click="confirmCurrent">
            <i slot="icon" class="fa-solid fa-check"></i>确认下发
          </mdui-button>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onMounted, ref } from 'vue'
import { snackbar } from 'mdui'
import { api } from '../api'
import { useAuth } from '../stores/auth'
import { useLive } from '../stores/live'
import { fmtNum, relTime } from '../utils'
import PageHead from '../components/PageHead.vue'

interface AiMessage {
  role: 'user' | 'assistant' | 'system'
  content: string
}

interface AiProposal {
  id: string
  kind: 'actuator' | 'thresholds'
  device_id: string
  title: string
  summary: string[]
  payload: Record<string, unknown>
}

interface AiStatus {
  configured: boolean
  model: string
  base_url: string
}

const auth = useAuth()
const live = useLive()

const aiStatus = ref<AiStatus | null>(null)
const messages = ref<AiMessage[]>([
  {
    role: 'assistant',
    content:
      '你好，我是 MontiClass 环境助手。可以帮你查看当前环境、分析历史曲线，也会生成灯光/风扇/舵机和自动控制阈值的配置。\n\n配置会先以弹窗给你确认，你点「确认下发」后才会真正执行。',
  },
])
const input = ref('')
const sending = ref(false)
const applying = ref(false)
const requireConfirm = ref(true)
const pending = ref<AiProposal[]>([])
const chatEl = ref<HTMLDivElement>()

const prompts = [
  '现在教室环境怎么样？',
  '看看最近 6 小时的温度变化',
  '把灯光调到 60%，风扇 40%',
  '温度超过 30℃ 或湿度超过 70% 时，自动开风扇',
  '当前阈值是多少？',
]

const current = computed(() => pending.value[0] || null)
const prettyPayload = computed(() => (current.value ? JSON.stringify(current.value.payload, null, 2) : ''))
const canSend = computed(() => !!aiStatus.value?.configured && !sending.value && input.value.trim().length > 0)

function scrollToBottom() {
  nextTick(() => {
    if (chatEl.value) chatEl.value.scrollTop = chatEl.value.scrollHeight
  })
}

function userAskedSkip(text: string) {
  return /(不用|无需|不要|跳过).{0,8}(确认|弹窗)|直接(下发|执行|应用|改)/.test(text)
}

function clearChat() {
  messages.value = [
    {
      role: 'assistant',
      content: '对话已清空。可以继续问我环境数据，或者让我生成配置。',
    },
  ]
  pending.value = []
  scrollToBottom()
}

function ask(text: string) {
  input.value = text
  void send()
}

async function send() {
  const text = input.value.trim()
  if (!text || sending.value || !aiStatus.value?.configured) return
  const skipOnce = userAskedSkip(text)
  messages.value.push({ role: 'user', content: text })
  input.value = ''
  sending.value = true
  scrollToBottom()
  try {
    const history = messages.value
      .filter((m) => m.role === 'user' || m.role === 'assistant')
      .slice(-20)
      .map((m) => ({ role: m.role, content: m.content }))
    const r = await api.post<{ message: string; proposals: AiProposal[] }>('/api/ai/chat', {
      messages: history,
      device_id: live.current?.id || '',
    })
    const content = r.message || '已处理。'
    messages.value.push({ role: 'assistant', content })
    if (r.proposals?.length) {
      pending.value.push(...r.proposals)
      if (!requireConfirm.value || skipOnce) {
        messages.value.push({
          role: 'system',
          content: skipOnce ? '你要求跳过确认，正在直接下发 AI 生成的配置…' : '已关闭「下发前确认」，正在直接下发…',
        })
        await applyAll()
      }
    }
  } catch (e: any) {
    messages.value.push({ role: 'system', content: e?.message || 'AI 对话失败' })
  } finally {
    sending.value = false
    scrollToBottom()
  }
}

async function applyProposal(p: AiProposal) {
  const deviceId = p.device_id || live.current?.id
  if (!deviceId) throw new Error('没有目标设备')
  if (!live.current?.online) throw new Error('设备离线，暂时不能下发')
  const path = p.kind === 'thresholds'
    ? `/api/devices/${deviceId}/thresholds`
    : `/api/devices/${deviceId}/actuator`
  const r = await api.put<{ id: string }>(path, p.payload)
  return r
}

async function applyAll() {
  applying.value = true
  try {
    while (pending.value.length) {
      const p = pending.value[0]
      try {
        const r = await applyProposal(p)
        messages.value.push({ role: 'system', content: `已下发「${p.title}」（指令 #${r.id}）` })
        snackbar({ message: `${p.title} 已下发` })
      } catch (e: any) {
        messages.value.push({ role: 'system', content: `下发「${p.title}」失败：${e?.message || '未知错误'}` })
      } finally {
        pending.value.shift()
      }
    }
  } finally {
    applying.value = false
  }
}

async function confirmCurrent() {
  if (!current.value || applying.value) return
  const p = current.value
  applying.value = true
  try {
    const r = await applyProposal(p)
    messages.value.push({ role: 'system', content: `已下发「${p.title}」（指令 #${r.id}）` })
    snackbar({ message: `${p.title} 已下发` })
    pending.value.shift()
  } catch (e: any) {
    messages.value.push({ role: 'system', content: `下发失败：${e?.message || '未知错误'}` })
  } finally {
    applying.value = false
  }
}

function cancelCurrent() {
  if (!current.value) return
  const p = pending.value.shift()
  if (p) messages.value.push({ role: 'system', content: `已取消「${p.title}」` })
}

onMounted(async () => {
  await live.init()
  try {
    aiStatus.value = await api.get<AiStatus>('/api/ai/status')
  } catch {
    aiStatus.value = { configured: false, model: '', base_url: '' }
  }
  scrollToBottom()
})
</script>
