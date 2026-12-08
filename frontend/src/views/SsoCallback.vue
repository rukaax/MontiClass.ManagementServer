<template>
  <div class="login-page">
    <div class="login-card" style="text-align: center">
      <div class="brand-mark" style="margin: 0 auto 18px; width: 46px; height: 46px; border-radius: 15px; font-size: 20px">
        <i class="fa-solid fa-school"></i>
      </div>
      <mdui-circular-progress></mdui-circular-progress>
      <p class="muted" style="margin-top: 14px">正在完成单点登录…</p>
    </div>
  </div>
</template>

<script setup lang="ts">
import { onMounted } from 'vue'
import { useRouter } from 'vue-router'
import { snackbar } from 'mdui'
import { setToken } from '../api'
import { useAuth } from '../stores/auth'

const router = useRouter()
const auth = useAuth()

onMounted(async () => {
  const params = new URLSearchParams(location.hash.split('?')[1] || '')
  const token = params.get('token')
  if (!token) {
    snackbar({ message: '缺少登录凭据' })
    router.replace('/login')
    return
  }
  setToken(token)
  await auth.init()
  router.replace(auth.loggedIn ? '/dashboard' : '/login')
})
</script>
