<template>
  <div class="page">
    <PageHead title="AI 助手" sub="读取实时/历史环境，生成执行器与阈值配置；下发前默认需要你确认">
      <span class="badge" :class="aiStatus?.configured ? 'ok' : 'warn'">
        <span class="dot" :class="aiStatus?.configured ? 'live' : ''"></span>
        {{ aiStatus?.configured ? aiStatus.model : '未配置模型' }}
      </span>
      <mdui-button variant="outlined" @click="newChat">
        <i slot="icon" class="fa-solid fa-plus"></i>新对话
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
          <div v-for="(m, i) in messages" :key="m.id || i" class="ai-msg" :class="m.role">
            <div class="ai-avatar">
              <i :class="['fa-solid', m.role === 'user' ? 'fa-user' : m.role === 'system' ? 'fa-circle-info' : 'fa-robot']"></i>
            </div>
            <div class="ai-bubble">
              <details v-if="m.reasoning" class="ai-reasoning">
                <summary>
                  <i class="fa-solid fa-brain"></i>
                  思考过程
                  <span v-if="m.streaming" class="ai-thinking-inline"><span></span><span></span><span></span></span>
                </summary>
                <div class="ai-reasoning-body">{{ m.reasoning }}</div>
              </details>
              <div v-if="m.content && m.role === 'assistant'" class="ai-text ai-markdown" v-html="renderMarkdown(m.content)"></div>
              <div v-else-if="m.content" class="ai-text">{{ m.content }}</div>
              <span v-if="m.streaming" class="ai-caret"></span>
              <div v-else-if="m.streaming" class="ai-thinking"><span></span><span></span><span></span></div>
              <div v-if="m.proposals?.length" class="tiny muted" style="margin-top: 8px">
                <i class="fa-solid fa-paperclip"></i> 此消息包含 {{ m.proposals.length }} 个配置提案
              </div>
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
              <div class="card-title"><i class="fa-solid fa-clock-rotate-left"></i>历史对话</div>
              <div class="card-sub">{{ conversations.length }} 个会话</div>
            </div>
            <div class="spacer"></div>
            <mdui-button-icon title="新对话" @click="newChat">
              <i class="fa-solid fa-plus"></i>
            </mdui-button-icon>
          </div>
          <div v-if="conversations.length" class="ai-history">
            <button
              v-for="c in conversations"
              :key="c.id"
              class="ai-history-item"
              :class="{ active: c.id === conversationId }"
              @click="openConversation(c.id)"
            >
              <div class="ai-history-title">{{ c.title || '未命名对话' }}</div>
              <div class="ai-history-meta">{{ relTime(c.updated_at) }} · {{ c.message_count }} 条</div>
              <span class="ai-history-del" title="删除" @click.stop="removeConversation(c.id)">
                <i class="fa-solid fa-xmark"></i>
              </span>
            </button>
          </div>
          <div v-else class="tiny muted" style="padding: 8px 0">还没有历史记录，发一条消息就会自动保存。</div>
        </div>

        <div class="card section-gap">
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
            只读账号只能查询。思考过程默认折叠，点击消息里的「思考过程」展开。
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
import MarkdownIt from 'markdown-it'
import { snackbar } from 'mdui'
import { api, getToken } from '../api'
import { useAuth } from '../stores/auth'
import { useLive } from '../stores/live'
import { fmtNum, relTime } from '../utils'
import PageHead from '../components/PageHead.vue'

interface AiProposal {
  id: string
  kind: 'actuator' | 'thresholds'
  device_id: string
  title: string
  summary: string[]
  payload: Record<string, unknown>
}

interface AiMessage {
  id?: number
  role: 'user' | 'assistant' | 'system'
  content: string
  reasoning?: string
  proposals?: AiProposal[]
  streaming?: boolean
}

interface AiStatus {
  configured: boolean
  model: string
  base_url: string
}

interface Conversation {
  id: number
  title: string
  created_at: string
  updated_at: string
  message_count: number
}

const md = new MarkdownIt({
  html: false,
  linkify: true,
  breaks: true,
  typographer: false,
})
const linkOpen = md.renderer.rules.link_open
md.renderer.rules.link_open = (tokens, idx, options, env, self) => {
  tokens[idx].attrSet('target', '_blank')
  tokens[idx].attrSet('rel', 'noopener noreferrer')
  if (linkOpen) return linkOpen(tokens, idx, options, env, self)
  return self.renderToken(tokens, idx, options)
}

function renderMarkdown(text: string): string {
  return md.render(text || '')
}

const auth = useAuth()
const live = useLive()

const greeting = '你好，我是 MontiClass 环境助手。可以帮你查看当前环境、分析历史曲线，也会生成灯光/风扇/舵机和自动控制阈值的配置。\n\n配置会先以弹窗给你确认，你点「确认下发」后才会真正执行。'

const aiStatus = ref<AiStatus | null>(null)
const conversations = ref<Conversation[]>([])
const conversationId = ref<number | null>(null)
const messages = ref<AiMessage[]>([{ role: 'assistant', content: greeting }])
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

function newChat() {
  conversationId.value = null
  pending.value = []
  messages.value = [{ role: 'assistant', content: greeting }]
  input.value = ''
  scrollToBottom()
}

async function loadConversations() {
  try {
    conversations.value = await api.get<Conversation[]>('/api/ai/conversations')
  } catch {
    // 历史列表失败不阻塞聊天
  }
}

async function openConversation(id: number) {
  if (sending.value) return
  try {
    const r = await api.get<{ conversation: Conversation; messages: AiMessage[] }>(`/api/ai/conversations/${id}`)
    conversationId.value = id
    pending.value = []
    messages.value = (r.messages || []).map((m) => ({
      id: m.id,
      role: m.role,
      content: m.content,
      reasoning: m.reasoning || '',
      proposals: Array.isArray(m.proposals) ? m.proposals : [],
    }))
    if (!messages.value.length) {
      messages.value = [{ role: 'assistant', content: greeting }]
    }
    scrollToBottom()
  } catch (e: any) {
    snackbar({ message: e?.message || '读取对话失败' })
  }
}

async function removeConversation(id: number) {
  if (!window.confirm('删除这个历史对话？')) return
  try {
    await api.del(`/api/ai/conversations/${id}`)
    if (conversationId.value === id) newChat()
    await loadConversations()
    snackbar({ message: '对话已删除' })
  } catch (e: any) {
    snackbar({ message: e?.message || '删除失败' })
  }
}

function ask(text: string) {
  input.value = text
  void send()
}

function parseSSEBlock(block: string): { event: string; data: any } | null {
  let event = 'message'
  const dataLines: string[] = []
  for (const line of block.split(/\r?\n/)) {
    if (line.startsWith('event:')) event = line.slice(6).trim()
    else if (line.startsWith('data:')) dataLines.push(line.slice(5).trimStart())
  }
  if (!dataLines.length) return null
  const raw = dataLines.join('\n')
  if (!raw) return null
  try {
    return { event, data: JSON.parse(raw) }
  } catch {
    return null
  }
}

async function consumeSSE(res: Response, onEvent: (event: string, data: any) => void) {
  if (!res.body) throw new Error('流式响应不可用')
  const reader = res.body.getReader()
  const decoder = new TextDecoder()
  let buffer = ''
  while (true) {
    const { value, done } = await reader.read()
    if (done) break
    buffer += decoder.decode(value, { stream: true }).replace(/\r\n/g, '\n')
    let index = buffer.indexOf('\n\n')
    while (index >= 0) {
      const block = buffer.slice(0, index)
      buffer = buffer.slice(index + 2)
      const parsed = parseSSEBlock(block)
      if (parsed) onEvent(parsed.event, parsed.data)
      index = buffer.indexOf('\n\n')
    }
  }
  const tail = parseSSEBlock(buffer)
  if (tail) onEvent(tail.event, tail.data)
}

async function send() {
  const text = input.value.trim()
  if (!text || sending.value || !aiStatus.value?.configured) return
  const skipOnce = userAskedSkip(text)
  messages.value.push({ role: 'user', content: text })
  input.value = ''
  sending.value = true
  const msgIndex = messages.value.length
  messages.value.push({ role: 'assistant', content: '', reasoning: '', streaming: true })
  const assistant = messages.value[msgIndex]
  const streamProposals: AiProposal[] = []
  let streamError = ''
  scrollToBottom()

  try {
    const res = await fetch('/api/ai/chat/stream', {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
        Authorization: `Bearer ${getToken()}`,
      },
      body: JSON.stringify({
        conversation_id: conversationId.value || 0,
        message: text,
        device_id: live.current?.id || '',
      }),
    })
    if (!res.ok || !res.body) {
      let message = `HTTP ${res.status}`
      try {
        const j = await res.json()
        message = j?.message || message
      } catch {
        // ignore
      }
      throw new Error(message)
    }

    await consumeSSE(res, (event, data) => {
      if (event === 'meta') {
        conversationId.value = Number(data.conversation_id) || conversationId.value
      } else if (event === 'reasoning') {
        assistant.reasoning = (assistant.reasoning || '') + (data.delta || '')
        scrollToBottom()
      } else if (event === 'token') {
        assistant.content += data.delta || ''
        scrollToBottom()
      } else if (event === 'tool') {
        const label = data.status === 'error'
          ? `[工具] ${data.name} 失败${data.message ? '：' + data.message : ''}`
          : `[工具] ${data.name} ${data.status === 'running' ? '调用中…' : '完成'}`
        assistant.reasoning = (assistant.reasoning || '') + `\n${label}`
        scrollToBottom()
      } else if (event === 'proposal') {
        if (data.proposal) streamProposals.push(data.proposal)
      } else if (event === 'error') {
        streamError = data.message || 'AI 流式响应失败'
      } else if (event === 'done') {
        assistant.content = data.message || assistant.content
        assistant.reasoning = data.reasoning || assistant.reasoning
        if (Array.isArray(data.proposals) && data.proposals.length) {
          streamProposals.length = 0
          streamProposals.push(...data.proposals)
        }
        assistant.proposals = [...streamProposals]
        assistant.streaming = false
      }
    })

    assistant.streaming = false
    if (streamError) throw new Error(streamError)
    if (!assistant.content) assistant.content = '已处理。'
    assistant.proposals = [...streamProposals]
    if (streamProposals.length) {
      pending.value.push(...streamProposals)
      if (!requireConfirm.value || skipOnce) {
        messages.value.push({
          role: 'system',
          content: skipOnce ? '你要求跳过确认，正在直接下发 AI 生成的配置…' : '已关闭「下发前确认」，正在直接下发…',
        })
        await applyAll()
      }
    }
    await loadConversations()
  } catch (e: any) {
    assistant.streaming = false
    if (!assistant.content) {
      messages.value.push({ role: 'system', content: e?.message || 'AI 对话失败' })
      assistant.content = ''
    } else {
      messages.value.push({ role: 'system', content: `对话中断：${e?.message || '未知错误'}` })
    }
  } finally {
    sending.value = false
    assistant.streaming = false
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
  return api.put<{ id: string }>(path, p.payload)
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
  await loadConversations()
  scrollToBottom()
})
</script>
