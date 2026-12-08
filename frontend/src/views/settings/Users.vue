<template>
  <div class="page">
    <PageHead title="用户管理" :sub="`共 ${users.length} 个账号 · 管理员可创建、禁用与调整角色`">
      <mdui-text-field
        placeholder="搜索用户名 / 姓名"
        :value="query"
        style="width: 220px"
        @input="query = ($event.target as any).value"
      ></mdui-text-field>
      <mdui-button variant="filled" @click="openCreate">
        <i slot="icon" class="fa-solid fa-user-plus"></i>新建用户
      </mdui-button>
    </PageHead>

    <div class="card flush">
      <div class="table-wrap flush">
        <table class="data">
          <thead>
            <tr><th>用户</th><th>邮箱</th><th>角色</th><th>状态</th><th>创建时间</th><th style="text-align: right; padding-right: 20px">操作</th></tr>
          </thead>
          <tbody>
            <tr v-for="u in filtered" :key="u.id">
              <td>
                <div style="display: flex; align-items: center; gap: 10px">
                  <span class="avatar" style="width: 30px; height: 30px; font-size: 12px">{{ (u.display_name || u.username).slice(0, 1).toUpperCase() }}</span>
                  <div>
                    <div style="font-weight: 600">{{ u.display_name || u.username }}</div>
                    <div class="tiny muted mono">{{ u.username }} · #{{ u.id }}</div>
                  </div>
                </div>
              </td>
              <td>{{ u.email || '—' }}</td>
              <td><span class="badge" :class="u.role === 'admin' ? 'ok' : u.role === 'operator' ? 'info' : 'muted'">{{ roleLabel(u.role) }}</span></td>
              <td><span class="badge" :class="u.disabled ? 'danger' : 'ok'">{{ u.disabled ? '已禁用' : '正常' }}</span></td>
              <td>{{ fmtTime(u.created_at, false) }}</td>
              <td>
                <div style="display: flex; justify-content: flex-end; gap: 2px">
                  <mdui-button-icon title="编辑" :disabled="u.id === auth.user?.id" @click="openEdit(u)">
                    <i class="fa-solid fa-pen-to-square"></i>
                  </mdui-button-icon>
                  <mdui-button-icon title="删除" :disabled="u.id === auth.user?.id" @click="remove(u)">
                    <i class="fa-solid fa-trash"></i>
                  </mdui-button-icon>
                </div>
              </td>
            </tr>
            <tr v-if="!filtered.length">
              <td colspan="6"><div class="empty"><i class="fa-solid fa-users"></i>{{ query ? '没有匹配的账号' : '还没有账号' }}</div></td>
            </tr>
          </tbody>
        </table>
      </div>
      <div class="tiny muted" style="padding: 12px 18px">自己的账号不能在这里改，请到「我的」页面修改资料与密码。</div>
    </div>

    <mdui-dialog :open="dialogOpen" @closed="dialogOpen = false">
      <span slot="headline">{{ editing ? '编辑用户' : '新建用户' }}</span>
      <div slot="description">
        <div class="stack" style="min-width: 360px; padding-top: 4px">
          <mdui-text-field label="用户名" :value="form.username" :disabled="editing" @input="form.username = ($event.target as any).value"></mdui-text-field>
          <mdui-text-field :label="editing ? '新密码（留空不修改）' : '密码'" type="password" toggle-password :value="form.password" @input="form.password = ($event.target as any).value"></mdui-text-field>
          <mdui-text-field label="姓名" :value="form.display_name" @input="form.display_name = ($event.target as any).value"></mdui-text-field>
          <mdui-text-field label="邮箱" :value="form.email" @input="form.email = ($event.target as any).value"></mdui-text-field>
          <div class="field-block">
            <label class="field-label">角色</label>
            <select class="num-input" :value="form.role" @change="form.role = ($event.target as any).value">
              <option value="admin">管理员 · 全部权限</option>
              <option value="operator">操作员 · 可下发与控制</option>
              <option value="viewer">观察者 · 只读</option>
            </select>
          </div>
          <div class="switch-row" style="border: 0; padding: 4px 0">
            <div>
              <div class="label">禁用账号</div>
              <div class="desc">禁用后无法登录，但历史记录保留</div>
            </div>
            <mdui-switch :checked="form.disabled" @change="form.disabled = !!($event.target as any).checked"></mdui-switch>
          </div>
        </div>
      </div>
      <mdui-button slot="action" variant="text" @click="dialogOpen = false">取消</mdui-button>
      <mdui-button slot="action" variant="filled" :loading="saving" @click="save">保存</mdui-button>
    </mdui-dialog>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { snackbar } from 'mdui'
import { api, type User } from '../../api'
import { useAuth } from '../../stores/auth'
import { fmtTime, roleLabel } from '../../utils'
import PageHead from '../../components/PageHead.vue'

const auth = useAuth()
const users = ref<User[]>([])
const query = ref('')
const dialogOpen = ref(false)
const editing = ref(false)
const saving = ref(false)
const editId = ref<number | null>(null)

const form = reactive({ username: '', password: '', display_name: '', email: '', role: 'viewer', disabled: false })

const filtered = computed(() => {
  const q = query.value.trim().toLowerCase()
  if (!q) return users.value
  return users.value.filter((u) =>
    u.username.toLowerCase().includes(q) || (u.display_name || '').toLowerCase().includes(q),
  )
})

async function load() {
  try {
    users.value = await api.get<User[]>('/api/users')
  } catch (e: any) {
    snackbar({ message: e?.message || '加载失败' })
  }
}

function reset() {
  form.username = ''
  form.password = ''
  form.display_name = ''
  form.email = ''
  form.role = 'viewer'
  form.disabled = false
}

function openCreate() {
  editing.value = false
  editId.value = null
  reset()
  dialogOpen.value = true
}

function openEdit(u: User) {
  if (u.id === auth.user?.id) {
    snackbar({ message: '自己的账号请到「我的」页面修改' })
    return
  }
  editing.value = true
  editId.value = u.id
  form.username = u.username
  form.password = ''
  form.display_name = u.display_name
  form.email = u.email
  form.role = u.role
  form.disabled = u.disabled
  dialogOpen.value = true
}

async function save() {
  saving.value = true
  try {
    if (editing.value && editId.value) await api.put(`/api/users/${editId.value}`, { ...form })
    else await api.post('/api/users', { ...form })
    dialogOpen.value = false
    await load()
    snackbar({ message: '已保存' })
  } catch (e: any) {
    snackbar({ message: e?.message || '保存失败' })
  } finally {
    saving.value = false
  }
}

async function remove(u: User) {
  try {
    await api.del(`/api/users/${u.id}`)
    await load()
    snackbar({ message: '已删除' })
  } catch (e: any) {
    snackbar({ message: e?.message || '删除失败' })
  }
}

onMounted(load)
</script>
