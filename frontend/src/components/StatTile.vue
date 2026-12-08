<template>
  <div class="card metric-card" :style="{ color, display: 'flex', flexDirection: 'column' }">
    <div class="metric-top">
      <span class="metric-icon"><i :class="['fa-solid', icon]"></i></span>
      <span style="color: var(--text-2)">{{ label }}</span>
    </div>
    <div class="metric-value">
      <b>{{ value }}</b>
      <span v-if="unit">{{ unit }}</span>
    </div>
    <div v-if="hint" class="metric-foot">
      <span class="hint-text">{{ hint }}</span>
    </div>
    <div v-if="progress !== null && progress !== undefined" class="metric-bar">
      <div class="metric-bar-track">
        <span :style="{ width: Math.max(0, Math.min(100, progress)) + '%' }"></span>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'

const props = defineProps<{
  icon: string
  label: string
  value: string | number
  unit?: string
  hint?: string
  color?: string
  progress?: number | null
}>()

const color = computed(() => props.color || 'var(--primary)')
</script>
