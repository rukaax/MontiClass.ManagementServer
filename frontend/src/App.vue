<template>
  <router-view v-if="isPublic" />

  <div v-else class="shell" :class="{ 'is-collapsed': !drawerOpen && !narrow }">
    <header class="topbar">
      <mdui-button-icon title="切换侧边栏" @click="toggleDrawer">
        <i class="fa-solid fa-bars"></i>
      </mdui-button-icon>
      <h1 class="topbar-title">{{ title }}</h1>

      <div class="spacer"></div>

      <div class="topbar-right">
        <div
          class="conn-chip"
          :class="live.current ? (live.current.online ? 'online' : 'offline') : 'pending'"
          :title="live.current ? (live.current.name || live.current.id) : '尚未接入设备'"
        >
          <i class="fa-solid fa-microchip" style="font-size: 12px; opacity: 0.75"></i>
          <span class="dot" :class="live.current?.online ? 'live' : ''"></span>
          {{ live.current ? (live.current.online ? '在线' : '离线') : '暂无设备' }}
        </div>

        <mdui-button-icon title="切换深浅色" @click="toggleTheme">
          <i :class="['fa-solid', dark ? 'fa-sun' : 'fa-moon']"></i>
        </mdui-button-icon>

        <div class="user-wrap">
          <button class="user-chip" @click.stop="userOpen = !userOpen">
            <span class="avatar">{{ initial }}</span>
            <span class="user-name">{{ auth.user?.display_name || auth.user?.username }}</span>
            <i class="fa-solid fa-chevron-down" style="font-size: 10px; opacity: 0.55"></i>
          </button>

          <div v-if="userOpen" class="user-menu" @click.stop>
            <div class="um-head">
              <div class="um-name">{{ auth.user?.display_name || auth.user?.username }}</div>
              <div class="um-role">{{ roleLabel(auth.user?.role) }}</div>
            </div>
            <button @click="go('/settings/profile')"><i class="fa-solid fa-user"></i>个人设置</button>
            <button v-if="auth.isAdmin" @click="go('/settings/users')"><i class="fa-solid fa-users"></i>用户管理</button>
            <button v-if="auth.isAdmin" @click="go('/settings/connectors')"><i class="fa-solid fa-tower-broadcast"></i>MQTT 配置</button>
            <button @click="openDocs"><i class="fa-solid fa-code"></i>API 文档</button>
            <div class="divider"></div>
            <button @click="logout"><i class="fa-solid fa-right-from-bracket"></i>退出登录</button>
          </div>
        </div>
      </div>
    </header>

    <aside class="sidebar" :class="{ 'is-open': drawerOpen }">
      <div class="sidebar-inner">
        <div class="drawer-brand">
          <div class="row">
            <div style="min-width: 0">
              <h2>{{ live.siteName }}</h2>
              <div class="muted">智能教室环境监测</div>
            </div>
            <div class="spacer"></div>
            <mdui-button-icon title="收起侧边栏" @click="hideDrawer">
              <i class="fa-solid fa-angles-left"></i>
            </mdui-button-icon>
          </div>
        </div>

        <nav class="drawer-scroll">
          <template v-for="section in nav" :key="section.group">
            <div class="nav-group">{{ section.group }}</div>
            <mdui-list>
              <mdui-list-item
                v-for="item in section.items"
                :key="item.path"
                :active="route.path === item.path"
                @click="go(item.path)"
              >
                <i slot="icon" :class="['fa-solid', item.icon]"></i>
                {{ item.label }}
                <span v-if="item.badge" slot="end-icon" class="nav-dot">{{ item.badge }}</span>
              </mdui-list-item>
            </mdui-list>
          </template>
        </nav>

        <div class="drawer-foot">
          <mdui-list>
            <mdui-list-item @click="openDocs">
              <i slot="icon" class="fa-solid fa-code"></i>
              API 文档
            </mdui-list-item>
            <mdui-list-item @click="logout">
              <i slot="icon" class="fa-solid fa-right-from-bracket"></i>
              退出登录
            </mdui-list-item>
          </mdui-list>
        </div>
      </div>
    </aside>

    <div v-if="narrow && drawerOpen" class="sidebar-mask" @click="hideDrawer"></div>

    <div class="main">
      <main class="content">
        <router-view />
      </main>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { getTheme, setColorScheme, setTheme } from 'mdui'
import { useAuth } from './stores/auth'
import { useLive } from './stores/live'
import { roleLabel } from './utils'

const route = useRoute()
const router = useRouter()
const auth = useAuth()
const live = useLive()

const narrow = ref(window.innerWidth < 1024)
const drawerOpen = ref(!narrow.value && localStorage.getItem('mc_drawer') !== 'closed')
const userOpen = ref(false)
const dark = ref(getTheme() === 'dark')

const isPublic = computed(() => !!route.meta.public || !auth.loggedIn)
const title = computed(() => (route.meta.title as string) || 'MontiClass')

const initial = computed(() => {
  const name = auth.user?.display_name || auth.user?.username || 'A'
  return name.slice(0, 1).toUpperCase()
})

const nav = computed(() => {
  const sections: Array<{ group: string; items: Array<{ path: string; icon: string; label: string; badge?: number }> }> = [
    {
      group: '概览',
      items: [
        { path: '/dashboard', icon: 'fa-gauge-high', label: '实时概览' },
        { path: '/ai', icon: 'fa-robot', label: 'AI 助手' },
      ],
    },
    {
      group: '数据',
      items: [
        { path: '/charts', icon: 'fa-chart-line', label: '数据图表' },
        { path: '/history', icon: 'fa-clock-rotate-left', label: '历史数据' },
      ],
    },
    {
      group: '设备',
      items: [
        { path: '/devices/guide', icon: 'fa-book-open', label: '设备接入' },
        { path: '/actuators', icon: 'fa-sliders', label: '执行器' },
        { path: '/control', icon: 'fa-tower-broadcast', label: '下发配置' },
        { path: '/logs', icon: 'fa-list-check', label: '日志中心' },
      ],
    },
    {
      group: '设置',
      items: [
        { path: '/settings/thresholds', icon: 'fa-bell', label: '报警阈值' },
        ...(auth.isAdmin
          ? [
              { path: '/settings/users', icon: 'fa-users', label: '用户管理' },
              { path: '/settings/sso', icon: 'fa-key', label: 'OIDC 单点登录' },
              { path: '/settings/connectors', icon: 'fa-tower-broadcast', label: 'MQTT 配置' },
              { path: '/settings/ai', icon: 'fa-robot', label: 'AI 模型' },
            ]
          : []),
        { path: '/settings/profile', icon: 'fa-user', label: '我的' },
      ],
    },
  ]
  const alarms = live.overview.active_alarms
  if (alarms > 0) sections[0].items[0].badge = alarms
  return sections
})

function go(path: string) {
  userOpen.value = false
  if (route.path !== path) router.push(path)
  if (narrow.value) hideDrawer()
}

function openDocs() {
  window.open('/api/docs', '_blank')
}

function logout() {
  userOpen.value = false
  live.dispose()
  auth.logout()
}

function showDrawer() {
  drawerOpen.value = true
  if (!narrow.value) localStorage.setItem('mc_drawer', 'open')
}

function hideDrawer() {
  drawerOpen.value = false
  if (!narrow.value) localStorage.setItem('mc_drawer', 'closed')
}

function toggleDrawer() {
  drawerOpen.value ? hideDrawer() : showDrawer()
}

function toggleTheme() {
  dark.value = !dark.value
  setTheme(dark.value ? 'dark' : 'light')
  localStorage.setItem('mc_theme', dark.value ? 'dark' : 'light')
}

function applySavedAppearance() {
  const savedTheme = localStorage.getItem('mc_theme')
  if (savedTheme) {
    dark.value = savedTheme === 'dark'
    setTheme(savedTheme as 'dark' | 'light')
  }
  const color = localStorage.getItem('mc_color') || '#2f6fed'
  setColorScheme(color)
}

function onDocClick(e: MouseEvent) {
  if (!(e.target as HTMLElement)?.closest('.user-wrap')) userOpen.value = false
}

function onResize() {
  const nextNarrow = window.innerWidth < 1024
  if (nextNarrow === narrow.value) return
  narrow.value = nextNarrow
  drawerOpen.value = !nextNarrow && localStorage.getItem('mc_drawer') !== 'closed'
}

function onAppearance() {
  applySavedAppearance()
}

watch(
  () => route.fullPath,
  () => {
    userOpen.value = false
    if (narrow.value) hideDrawer()
  },
)

watch(
  () => auth.loggedIn,
  (v) => {
    if (v) live.init()
    else live.dispose()
  },
)

onMounted(() => {
  applySavedAppearance()
  document.addEventListener('click', onDocClick)
  window.addEventListener('resize', onResize)
  window.addEventListener('mc-appearance', onAppearance)
  if (auth.loggedIn) live.init()
})

onBeforeUnmount(() => {
  document.removeEventListener('click', onDocClick)
  window.removeEventListener('resize', onResize)
  window.removeEventListener('mc-appearance', onAppearance)
})
</script>
