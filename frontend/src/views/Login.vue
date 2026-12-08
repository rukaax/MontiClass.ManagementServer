<template>
  <div class="login-page">
    <div class="login-card">
      <div class="login-brand">
        <div class="brand-mark"><i class="fa-solid fa-school"></i></div>
        <div>
          <h1>{{ siteName }}</h1>
          <div class="sub">智能教室环境监测与调节系统</div>
        </div>
      </div>

      <form class="login-form" @submit.prevent="submit">
        <div v-if="error" class="login-error">
          <i class="fa-solid fa-circle-exclamation"></i>
          {{ error }}
        </div>

        <mdui-text-field
          label="用户名"
          :value="username"
          autocomplete="username"
          @input="username = ($event.target as any).value"
        ></mdui-text-field>
        <mdui-text-field
          label="密码"
          type="password"
          toggle-password
          :value="password"
          autocomplete="current-password"
          @input="password = ($event.target as any).value"
        ></mdui-text-field>

        <mdui-button variant="filled" type="submit" full-width :loading="loading" :disabled="loading">
          <i slot="icon" class="fa-solid fa-right-to-bracket"></i>
          {{ loading ? '登录中…' : '登录控制台' }}
        </mdui-button>
      </form>

      <template v-if="oidcEnabled">
        <div class="sso-divider">或使用统一身份登录</div>
        <button class="sso-btn" type="button" @click="ssoLogin">
          <i class="fa-solid fa-key"></i>使用 SSO 登录
        </button>
      </template>

      <div class="login-feats">
        <div class="login-feat"><i class="fa-solid fa-bolt"></i>MQTT 实时上报 · 断线自动降级轮询</div>
        <div class="login-feat"><i class="fa-solid fa-bell"></i>阈值越界持续报警 · 可追溯</div>
        <div class="login-feat"><i class="fa-solid fa-sliders"></i>灯光 / 风扇 / 蜂鸣器远程下发</div>
      </div>

      <div class="login-foot">
        <span>MontiClass · Classroom IoT</span>
        <span>v1.0</span>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api } from '../api'
import { useAuth } from '../stores/auth'

const router = useRouter()
const route = useRoute()
const auth = useAuth()

const username = ref('')
const password = ref('')
const loading = ref(false)
const error = ref('')
const oidcEnabled = ref(false)
const siteName = ref('MontiClass')

async function submit() {
  error.value = ''
  if (!username.value || !password.value) {
    error.value = '请输入用户名和密码'
    return
  }
  loading.value = true
  try {
    await auth.login(username.value, password.value)
    router.replace((route.query.redirect as string) || '/dashboard')
  } catch (e: any) {
    error.value = e?.message || '登录失败，请检查账号密码'
  } finally {
    loading.value = false
  }
}

function ssoLogin() {
  location.href = '/api/auth/oidc/start'
}

onMounted(async () => {
  try {
    const cfg = await api.get<any>('/api/public/config')
    oidcEnabled.value = !!cfg?.oidc_enabled
    if (cfg?.app_public?.site_name) siteName.value = cfg.app_public.site_name
  } catch {
    /* 忽略 */
  }
})
</script>
