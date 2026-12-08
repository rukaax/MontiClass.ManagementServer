import { defineStore } from 'pinia'
import { computed, ref } from 'vue'
import { api, getToken, setToken, type User } from '../api'

export const useAuth = defineStore('auth', () => {
  const user = ref<User | null>(null)
  const ready = ref(false)

  const isAdmin = computed(() => user.value?.role === 'admin')
  const canWrite = computed(() => ['admin', 'operator'].includes(user.value?.role || ''))
  const loggedIn = computed(() => !!user.value)

  async function login(username: string, password: string) {
    const r = await api.post<{ token: string; user: User }>('/api/auth/login', { username, password })
    setToken(r.token)
    user.value = r.user
  }

  async function init() {
    if (getToken()) {
      try {
        user.value = await api.get<User>('/api/auth/me')
      } catch {
        setToken(null)
        user.value = null
      }
    }
    ready.value = true
  }

  function logout() {
    setToken(null)
    user.value = null
    location.hash = '#/login'
  }

  function setUser(u: User) {
    user.value = u
  }

  return { user, ready, isAdmin, canWrite, loggedIn, login, init, logout, setUser }
})
