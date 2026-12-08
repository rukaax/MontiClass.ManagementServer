<template>
  <svg class="sparkline" viewBox="0 0 200 34" preserveAspectRatio="none" aria-hidden="true">
    <defs>
      <linearGradient :id="uid" x1="0" y1="0" x2="0" y2="1">
        <stop offset="0%" :stop-color="color" stop-opacity="0.22" />
        <stop offset="100%" :stop-color="color" stop-opacity="0" />
      </linearGradient>
    </defs>
    <path v-if="geometry.area" :d="geometry.area" :fill="`url(#${uid})`" stroke="none" />
    <path
      v-if="geometry.line"
      :d="geometry.line"
      fill="none"
      :stroke="color"
      stroke-width="1.6"
      stroke-linecap="round"
      stroke-linejoin="round"
    />
  </svg>
</template>

<script setup lang="ts">
import { computed } from 'vue'

const props = withDefaults(
  defineProps<{
    values: Array<number | null | undefined>
    color?: string
    height?: number
  }>(),
  { color: 'currentColor', height: 34 },
)

const uid = `spark-${Math.random().toString(36).slice(2, 9)}`

const geometry = computed(() => {
  const vals = (props.values || []).filter((v): v is number => typeof v === 'number' && Number.isFinite(v))
  if (vals.length < 2) return { line: '', area: '' }
  const w = 200
  const h = props.height
  const pad = 3
  const min = Math.min(...vals)
  const max = Math.max(...vals)
  const span = max - min || 1
  const pts = vals.map((v, i) => {
    const x = pad + (i / (vals.length - 1)) * (w - pad * 2)
    const y = h - pad - ((v - min) / span) * (h - pad * 2)
    return [x, y]
  })
  const line = pts.map(([x, y], i) => `${i === 0 ? 'M' : 'L'}${x.toFixed(1)} ${y.toFixed(1)}`).join(' ')
  const last = pts[pts.length - 1]
  const first = pts[0]
  const area = `${line} L${last[0].toFixed(1)} ${h - pad} L${first[0].toFixed(1)} ${h - pad} Z`
  return { line, area }
})
</script>
