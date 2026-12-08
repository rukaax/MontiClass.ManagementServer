<template>
  <div v-if="compact" class="dev-chips">
    <template v-if="live.current">
      <span class="badge" :class="live.current.online ? 'ok' : 'danger'">
        <span class="dot" :class="live.current.online ? 'live' : ''"></span>
        {{ live.current.name || live.current.id }} {{ live.current.online ? '在线' : '离线' }}
      </span>
      <span class="tiny muted">最后上报 {{ relTime(live.current.last_seen) }}</span>
    </template>
    <template v-else>
      <span class="badge" :class="tone">{{ summaryText }}</span>
      <span class="tiny muted">在线 {{ live.summary.online }} / 共 {{ live.summary.total }} 台</span>
    </template>
  </div>

  <div v-else>
    <div class="dev-summary-head">
      <div>
        <div class="status-title">{{ live.current ? (live.current.name || live.current.id) : '暂无设备' }}</div>
        <div class="status-desc">
          <template v-if="live.current">
            {{ live.current.online ? '设备在线，数据实时上报中' : '设备离线，等待重新连接' }}
            <template v-if="live.current.location"> · {{ live.current.location }}</template>
          </template>
          <template v-else>在线 {{ live.summary.online }} · 离线 {{ live.summary.offline }} · 共 {{ live.summary.total }} 台</template>
        </div>
      </div>
      <div style="margin-left: auto">
        <span class="badge" :class="live.current ? (live.current.online ? 'ok' : 'danger') : tone">
          <span class="dot" :class="(live.current ? live.current.online : live.summary.online > 0) ? 'live' : ''"></span>
          {{ live.current ? (live.current.online ? '在线' : '离线') : summaryText }}
        </span>
      </div>
    </div>

    <template v-if="live.devices.length > 1">
      <div class="dev-bar"><span :style="{ width: onlineRate + '%' }"></span></div>
      <div class="tiny muted">在线率 {{ onlineRate }}% · 每 {{ live.refreshMs / 1000 }} 秒自动刷新</div>
    </template>

    <div v-if="live.devices.length > 1" class="dev-list">
      <div
        v-for="d in live.devices"
        :key="d.id"
        class="dev-row"
        style="cursor: pointer"
        @click="live.setFilter(d.id)"
      >
        <span class="dot" :class="d.online ? 'live' : ''" :style="{ background: d.online ? 'var(--ok)' : 'var(--text-2)' }"></span>
        <span class="dev-name">{{ d.name || d.id }}</span>
        <span v-if="d.id === live.filter" class="badge muted" style="font-size: 10px">当前</span>
        <span class="dev-time">
          <template v-if="d.online">在线</template>
          <template v-else>{{ relTime(d.last_seen) }}</template>
        </span>
      </div>
      <div v-if="!live.devices.length" class="empty" style="padding: 14px 0">
        <i class="fa-solid fa-microchip"></i>
        暂无设备，等待 ESP32 连接…
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useLive } from '../stores/live'
import { relTime } from '../utils'

defineProps<{ compact?: boolean }>()

const live = useLive()

const summaryText = computed(() => {
  switch (live.summary.state) {
    case 'all_online': return '全部在线'
    case 'partial': return '部分在线'
    case 'all_offline': return '全部离线'
    default: return '暂无设备'
  }
})

const tone = computed(() => {
  switch (live.summary.state) {
    case 'all_online': return 'ok'
    case 'partial': return 'warn'
    case 'all_offline': return 'danger'
    default: return 'muted'
  }
})

const onlineRate = computed(() => {
  const s = live.summary
  if (!s.total) return 0
  return Math.round((s.online / s.total) * 100)
})
</script>
