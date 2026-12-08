<template>
  <div
    class="card metric-card"
    :class="{ exceed: exceed === 'high', 'exceed-low': exceed === 'low' }"
    :style="{ color: metric.color }"
  >
    <div class="metric-top">
      <span class="metric-icon"><i :class="['fa-solid', metric.icon]"></i></span>
      <span style="color: var(--text-2)">{{ metric.label }}</span>
      <span v-if="exceed" class="badge danger" style="margin-left: auto">
        <i class="fa-solid fa-triangle-exclamation"></i>
        {{ exceed === 'high' ? '超上限' : '低于下限' }}
      </span>
    </div>

    <div class="metric-value">
      <b>{{ display }}</b>
      <span v-if="metric.unit">{{ metric.unit }}</span>
    </div>

    <div class="metric-foot">
      <span class="hint-text" :title="hint">{{ hint }}</span>
      <span class="nowrap">{{ relTime(updatedAt) }}</span>
    </div>

    <div class="metric-spark">
      <Sparkline :values="sparkValues" :color="metric.color" :height="30" />
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import Sparkline from './Sparkline.vue'
import { exceedOf, fmtNum, relTime, thresholdHint, type MetricMeta } from '../utils'
import type { Point, Threshold } from '../api'

const props = defineProps<{
  metric: MetricMeta
  value: number | null | undefined
  points?: Point[]
  threshold?: Threshold | null
  updatedAt?: string | null
}>()

const display = computed(() => {
  if (props.value === null || props.value === undefined) return '--'
  return fmtNum(props.value, props.metric.digits)
})

const exceed = computed(() => exceedOf(props.value, props.threshold))

const hint = computed(() => thresholdHint(props.threshold))

const sparkValues = computed(() => (props.points || []).map((p) => p.v))
</script>
