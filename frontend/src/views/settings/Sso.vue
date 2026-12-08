<template>
  <div class="page">
    <PageHead title="OIDC 单点登录" :sub="cfg.enabled ? '已启用 · 首次登录自动建档为观察者' : '未启用 · 当前仅支持本地账号'">
      <span class="badge" :class="cfg.enabled ? 'ok' : 'muted'">
        <span class="dot" :class="cfg.enabled ? 'live' : ''"></span>
        {{ cfg.enabled ? '已启用' : '未启用' }}
      </span>
      <mdui-button variant="outlined" @click="testLogin">
        <i slot="icon" class="fa-solid fa-arrow-up-right-from-square"></i>测试登录
      </mdui-button>
    </PageHead>

    <div class="split-even">
      <div class="card">
        <div class="card-head">
          <div>
            <div class="card-title"><i class="fa-solid fa-key"></i>身份提供方配置</div>
            <div class="card-sub">支持标准 OIDC（Keycloak、Auth0、Casdoor、Authentik 等）</div>
          </div>
          <div class="spacer"></div>
          <mdui-button variant="filled" :loading="saving" @click="save">
            <i slot="icon" class="fa-solid fa-floppy-disk"></i>保存
          </mdui-button>
        </div>

        <div class="switch-row" style="padding-top: 0">
          <div>
            <div class="label">启用 SSO 登录</div>
            <div class="desc">启用后登录页会出现「使用 SSO 登录」按钮</div>
          </div>
          <mdui-switch :checked="cfg.enabled" @change="cfg.enabled = !!($event.target as any).checked"></mdui-switch>
        </div>

        <div class="stack" style="margin-top: 16px">
          <mdui-text-field label="Issuer" :value="cfg.issuer" @input="cfg.issuer = ($event.target as any).value"></mdui-text-field>
          <mdui-text-field label="Client ID" :value="cfg.client_id" @input="cfg.client_id = ($event.target as any).value"></mdui-text-field>
          <mdui-text-field label="Client Secret（留空表示不修改）" type="password" toggle-password :value="cfg.client_secret || ''" @input="cfg.client_secret = ($event.target as any).value"></mdui-text-field>
          <mdui-text-field label="回调地址" :value="cfg.redirect_url" @input="cfg.redirect_url = ($event.target as any).value"></mdui-text-field>
          <mdui-text-field label="Scope" :value="cfg.scopes" @input="cfg.scopes = ($event.target as any).value"></mdui-text-field>
        </div>

        <div class="hint mt">
          <i class="fa-solid fa-shield-halved"></i>
          <span>已启用 PKCE 与 ID Token 签名校验（go-oidc）。若 IdP 报 <code class="inline">CodeChallenge empty</code>，说明服务端是旧版本。</span>
        </div>
      </div>

      <div>
        <div class="card">
          <div class="card-head">
            <div>
              <div class="card-title"><i class="fa-solid fa-list-ol"></i>接入步骤</div>
              <div class="card-sub">以 IdP 后台的「Web 应用」类型创建</div>
            </div>
          </div>

          <div class="stack">
            <div class="mini-item" style="align-items: flex-start">
              <span class="badge info">1</span>
              <div>
                <div style="font-weight: 600">创建 OIDC 应用</div>
                <div class="tiny muted" style="margin-top: 3px">类型选 Web 应用，启用 Authorization Code + PKCE</div>
              </div>
            </div>
            <div class="mini-item" style="align-items: flex-start">
              <span class="badge info">2</span>
              <div style="min-width: 0">
                <div style="font-weight: 600">配置回调地址</div>
                <div class="copy-line" style="margin-top: 6px">
                  {{ callback }}
                  <button @click="copy(callback)"><i class="fa-regular fa-copy"></i></button>
                </div>
              </div>
            </div>
            <div class="mini-item" style="align-items: flex-start">
              <span class="badge info">3</span>
              <div>
                <div style="font-weight: 600">填写 Client ID / Secret</div>
                <div class="tiny muted" style="margin-top: 3px">Scope 至少包含 <code class="inline">openid profile email</code></div>
              </div>
            </div>
            <div class="mini-item" style="align-items: flex-start">
              <span class="badge info">4</span>
              <div>
                <div style="font-weight: 600">启用并测试</div>
                <div class="tiny muted" style="margin-top: 3px">首次登录会自动建档，默认「观察者」，需管理员手动提权</div>
              </div>
            </div>
          </div>
        </div>

        <div class="card section-gap">
          <div class="card-head">
            <div>
              <div class="card-title"><i class="fa-solid fa-circle-info"></i>当前状态</div>
            </div>
          </div>
          <table class="data">
            <tbody>
              <tr><td class="muted" style="width: 110px">Issuer</td><td class="mono" style="white-space: normal; word-break: break-all">{{ cfg.issuer || '—' }}</td></tr>
              <tr><td class="muted">Client ID</td><td class="mono">{{ cfg.client_id || '—' }}</td></tr>
              <tr><td class="muted">回调地址</td><td class="mono" style="white-space: normal; word-break: break-all">{{ cfg.redirect_url || '—' }}</td></tr>
            </tbody>
          </table>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { snackbar } from 'mdui'
import { api, type OIDCConfig } from '../../api'
import PageHead from '../../components/PageHead.vue'

const cfg = reactive<OIDCConfig>({
  enabled: false, issuer: '', client_id: '', client_secret: '',
  redirect_url: '', scopes: 'openid profile email',
})
const saving = ref(false)

const callback = computed(() => cfg.redirect_url || `${location.origin}/api/auth/oidc/callback`)

async function load() {
  try {
    Object.assign(cfg, await api.get<OIDCConfig>('/api/oidc'))
    cfg.client_secret = ''
    if (!cfg.redirect_url) cfg.redirect_url = `${location.origin}/api/auth/oidc/callback`
  } catch (e: any) {
    snackbar({ message: e?.message || '加载失败' })
  }
}

async function save() {
  saving.value = true
  try {
    await api.put('/api/oidc', { ...cfg })
    snackbar({ message: '已保存' })
    await load()
  } catch (e: any) {
    snackbar({ message: e?.message || '保存失败' })
  } finally {
    saving.value = false
  }
}

function testLogin() {
  if (!cfg.enabled) {
    snackbar({ message: '请先保存并启用 OIDC' })
    return
  }
  location.href = '/api/auth/oidc/start'
}

async function copy(text: string) {
  try {
    await navigator.clipboard.writeText(text)
    snackbar({ message: '已复制' })
  } catch {
    snackbar({ message: '复制失败，请手动选择' })
  }
}

onMounted(load)
</script>
