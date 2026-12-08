<template>
  <div class="page">
    <PageHead title="我的" :sub="`${auth.user?.username || ''} · ${roleLabel(auth.user?.role)}`">
      <mdui-button variant="text" @click="auth.logout()">
        <i slot="icon" class="fa-solid fa-right-from-bracket"></i>退出登录
      </mdui-button>
    </PageHead>

    <div class="split-even">
      <div class="card">
        <div class="card-head">
          <div>
            <div class="card-title"><i class="fa-solid fa-user"></i>账号资料</div>
            <div class="card-sub">姓名与邮箱会显示在操作日志和报警通知里</div>
          </div>
        </div>

        <div class="stack">
          <mdui-text-field label="用户名" :value="auth.user?.username || ''" disabled></mdui-text-field>
          <mdui-text-field label="姓名" :value="form.display_name" @input="form.display_name = ($event.target as any).value"></mdui-text-field>
          <mdui-text-field label="邮箱" :value="form.email" @input="form.email = ($event.target as any).value"></mdui-text-field>
        </div>

        <div class="card-foot">
          <span class="badge info">{{ roleLabel(auth.user?.role) }}</span>
          <span class="tiny muted">权限由管理员分配</span>
          <div class="spacer"></div>
          <mdui-button variant="filled" @click="saveProfile">
            <i slot="icon" class="fa-solid fa-floppy-disk"></i>保存资料
          </mdui-button>
        </div>
      </div>

      <div class="card">
        <div class="card-head">
          <div>
            <div class="card-title"><i class="fa-solid fa-lock"></i>修改密码</div>
            <div class="card-sub">至少 6 位；修改成功后需要重新登录</div>
          </div>
        </div>

        <div class="stack">
          <mdui-text-field label="原密码" type="password" toggle-password :value="pwd.old" @input="pwd.old = ($event.target as any).value"></mdui-text-field>
          <mdui-text-field label="新密码" type="password" toggle-password :value="pwd.next" @input="pwd.next = ($event.target as any).value"></mdui-text-field>
          <mdui-text-field label="确认新密码" type="password" toggle-password :value="pwd.confirm" @input="pwd.confirm = ($event.target as any).value"></mdui-text-field>
        </div>

        <div class="card-foot">
          <span class="tiny muted">密码使用 bcrypt + 随机盐存储</span>
          <div class="spacer"></div>
          <mdui-button variant="filled" @click="changePwd">
            <i slot="icon" class="fa-solid fa-key"></i>修改密码
          </mdui-button>
        </div>
      </div>
    </div>

    <div class="card section-gap">
      <div class="card-head">
        <div>
          <div class="card-title"><i class="fa-solid fa-palette"></i>外观</div>
          <div class="card-sub">主题色与深浅色会立即生效，保存在本机浏览器</div>
        </div>
      </div>

      <div class="field-label">主题色</div>
      <div class="swatches mb">
        <button
          v-for="c in palette"
          :key="c"
          class="swatch"
          :class="{ active: current === c }"
          :style="{ background: c }"
          :title="c"
          @click="pickColor(c)"
        ></button>
        <label class="swatch" :style="{ background: current, display: 'grid', placeItems: 'center', overflow: 'hidden' }" title="自定义颜色">
          <input type="color" :value="current" style="opacity: 0; width: 100%; height: 100%; cursor: pointer" @input="pickColor(($event.target as any).value)" />
        </label>
      </div>

      <div class="switch-row">
        <div>
          <div class="label">深色模式</div>
          <div class="desc">适合晚自习或低照度环境，切换后图表会同步换色</div>
        </div>
        <mdui-switch :checked="isDark" @change="toggleDark"></mdui-switch>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { reactive, ref } from 'vue'
import { snackbar } from 'mdui'
import { api, type User } from '../../api'
import { useAuth } from '../../stores/auth'
import { roleLabel } from '../../utils'
import PageHead from '../../components/PageHead.vue'

const auth = useAuth()
const form = reactive({ display_name: auth.user?.display_name || '', email: auth.user?.email || '' })
const pwd = reactive({ old: '', next: '', confirm: '' })

const palette = ['#2f6fed', '#00696d', '#6750a4', '#b3261e', '#7d5260', '#3f6212', '#8d4e00']
const current = ref(localStorage.getItem('mc_color') || '#2f6fed')
const isDark = ref(localStorage.getItem('mc_theme') === 'dark')

function notify() {
  window.dispatchEvent(new Event('mc-appearance'))
}
function pickColor(c: string) {
  if (!c) return
  current.value = c
  localStorage.setItem('mc_color', c)
  notify()
}
function toggleDark(e: Event) {
  const on = !!(e.target as any).checked
  isDark.value = on
  localStorage.setItem('mc_theme', on ? 'dark' : 'light')
  notify()
}

async function saveProfile() {
  try {
    auth.setUser(await api.post<User>('/api/users/me', { ...form }))
    snackbar({ message: '资料已保存' })
  } catch (e: any) {
    snackbar({ message: e?.message || '保存失败' })
  }
}

async function changePwd() {
  if (pwd.next.length < 6) {
    snackbar({ message: '新密码至少 6 位' })
    return
  }
  if (pwd.next !== pwd.confirm) {
    snackbar({ message: '两次输入的新密码不一致' })
    return
  }
  try {
    await api.put('/api/auth/password', { old_password: pwd.old, new_password: pwd.next })
    snackbar({ message: '密码已修改，请重新登录' })
    setTimeout(() => auth.logout(), 800)
  } catch (e: any) {
    snackbar({ message: e?.message || '修改失败' })
  }
}
</script>
