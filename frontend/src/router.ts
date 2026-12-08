import { createRouter, createWebHashHistory, type RouteRecordRaw } from 'vue-router'
import { useAuth } from './stores/auth'

const routes: RouteRecordRaw[] = [
  { path: '/login', component: () => import('./views/Login.vue'), meta: { public: true, title: '登录' } },
  { path: '/sso/callback', component: () => import('./views/SsoCallback.vue'), meta: { public: true, title: '登录中' } },
  { path: '/', redirect: '/dashboard' },
  { path: '/dashboard', component: () => import('./views/Dashboard.vue'), meta: { title: '实时概览' } },
  { path: '/ai', component: () => import('./views/Ai.vue'), meta: { title: 'AI 助手' } },
  { path: '/charts', component: () => import('./views/Charts.vue'), meta: { title: '数据图表' } },
  { path: '/history', component: () => import('./views/History.vue'), meta: { title: '历史数据' } },
  { path: '/devices/guide', component: () => import('./views/DeviceGuide.vue'), meta: { title: '设备接入' } },
  { path: '/actuators', component: () => import('./views/Actuators.vue'), meta: { title: '执行器' } },
  { path: '/control', component: () => import('./views/Control.vue'), meta: { title: '下发配置' } },
  { path: '/logs', component: () => import('./views/Logs.vue'), meta: { title: '日志中心' } },
  { path: '/settings/users', component: () => import('./views/settings/Users.vue'), meta: { title: '用户管理', admin: true } },
  { path: '/settings/sso', component: () => import('./views/settings/Sso.vue'), meta: { title: 'OIDC 单点登录', admin: true } },
  { path: '/settings/connectors', component: () => import('./views/settings/Connectors.vue'), meta: { title: 'MQTT 配置', admin: true } },
  { path: '/settings/ai', component: () => import('./views/settings/Ai.vue'), meta: { title: 'AI 模型', admin: true } },
  { path: '/settings/thresholds', component: () => import('./views/settings/Thresholds.vue'), meta: { title: '报警阈值' } },
  { path: '/settings/profile', component: () => import('./views/settings/Profile.vue'), meta: { title: '我的' } },
  { path: '/:pathMatch(.*)*', redirect: '/dashboard' },
]

export const router = createRouter({
  history: createWebHashHistory(),
  routes,
})

router.beforeEach((to) => {
  const auth = useAuth()
  if (!to.meta.public && !auth.loggedIn) {
    return { path: '/login', query: { redirect: to.fullPath } }
  }
  if (to.meta.admin && !auth.isAdmin) {
    return { path: '/dashboard' }
  }
  return true
})
