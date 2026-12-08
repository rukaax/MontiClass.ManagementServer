<template>
  <div class="page">
    <PageHead title="AI 模型" sub="AI 助手与设备端 AI 决策共用的模型配置；保存在数据库，不写入 .env">
      <span class="badge" :class="cfg?.configured ? 'ok' : 'warn'">
        {{ cfg?.configured ? '已配置' : '未配置' }}
      </span>
      <mdui-button variant="outlined" @click="load">
        <i slot="icon" class="fa-solid fa-rotate-right"></i>刷新
      </mdui-button>
    </PageHead>

    <div class="card">
      <div class="card-head">
        <div>
          <div class="card-title"><i class="fa-solid fa-robot"></i>OpenAI 兼容接口</div>
          <div class="card-sub">支持 DeepSeek、OpenAI 或其他兼容 Chat Completions 的服务</div>
        </div>
        <div class="spacer"></div>
        <span class="badge muted">{{ cfg?.model || '未设置模型' }}</span>
      </div>

      <div class="form-grid">
        <label class="field-block" style="grid-column: 1 / -1">
          <span class="field-label">Base URL</span>
          <input v-model="form.base_url" class="num-input" type="url" placeholder="https://api.deepseek.com" :disabled="saving" />
          <span class="tiny muted">不带或带 <code class="inline">/v1</code> 均可，后端自动追加 <code class="inline">/chat/completions</code></span>
        </label>
        <label class="field-block">
          <span class="field-label">模型名称</span>
          <input v-model="form.model" class="num-input" type="text" placeholder="deepseek-reasoner" :disabled="saving" />
          <span class="tiny muted">要显示「思考过程」，请使用 deepseek-reasoner 等返回 reasoning_content 的模型</span>
        </label>
        <label class="field-block">
          <span class="field-label">API Key</span>
          <input
            v-model="form.api_key"
            class="num-input"
            type="password"
            autocomplete="new-password"
            :placeholder="cfg?.has_key ? '已配置：' + cfg.api_key_masked + '，留空保持不变' : '首次配置必须填写'"
            :disabled="saving"
          />
        </label>
      </div>

      <div class="hint" style="margin-top: 16px">
        <i class="fa-solid fa-database"></i>
        <span>
          配置写入数据库 <code class="inline">settings</code> 表，API Key 使用由 <code class="inline">JWT_SECRET</code>
          派生的 AES-GCM 密钥加密；浏览器只能看到脱敏值。
        </span>
      </div>

      <div class="card-foot">
        <span v-if="cfg?.updated_at" class="tiny muted">最后保存：{{ fmtTime(cfg.updated_at) }}</span>
        <div class="spacer"></div>
        <mdui-button variant="filled" :loading="saving" @click="save">
          <i slot="icon" class="fa-solid fa-floppy-disk"></i>保存配置
        </mdui-button>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { snackbar } from 'mdui'
import { api } from '../../api'
import { fmtTime } from '../../utils'
import PageHead from '../../components/PageHead.vue'

interface AIConfig {
  base_url: string
  model: string
  has_key: boolean
  api_key_masked: string
  configured: boolean
  updated_at: string
}

const cfg = ref<AIConfig | null>(null)
const saving = ref(false)
const form = reactive({ base_url: '', model: '', api_key: '' })

async function load() {
  try {
    cfg.value = await api.get<AIConfig>('/api/ai/config')
    form.base_url = cfg.value.base_url || 'https://api.deepseek.com'
    form.model = cfg.value.model || 'deepseek-reasoner'
    form.api_key = ''
  } catch (e: any) {
    snackbar({ message: e?.message || '读取 AI 配置失败' })
  }
}

async function save() {
  if (!form.base_url.trim() || !form.model.trim()) {
    snackbar({ message: 'Base URL 与模型名称不能为空' })
    return
  }
  if (!cfg.value?.has_key && !form.api_key.trim()) {
    snackbar({ message: '首次配置必须填写 API Key' })
    return
  }
  saving.value = true
  try {
    cfg.value = await api.put<AIConfig>('/api/ai/config', {
      base_url: form.base_url.trim(),
      model: form.model.trim(),
      api_key: form.api_key.trim(),
    })
    form.api_key = ''
    snackbar({ message: 'AI 模型配置已保存到数据库' })
  } catch (e: any) {
    snackbar({ message: e?.message || '保存失败' })
  } finally {
    saving.value = false
  }
}

onMounted(load)
</script>
