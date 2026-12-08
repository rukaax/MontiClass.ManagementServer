<template>
  <div class="slider-row">
    <div class="slider-head">
      <span class="slider-label">{{ label }}</span>
      <span class="slider-value">{{ modelValue }}{{ unit }}</span>
    </div>
    <div class="slider-wrap">
      <mdui-slider
        :value="modelValue"
        :min="min"
        :max="max"
        :step="step"
        :disabled="disabled"
        @change="onSlider"
      ></mdui-slider>
      <input
        class="num-input slider-input"
        type="number"
        :value="modelValue"
        :min="min"
        :max="max"
        :disabled="disabled"
        @input="onInput"
      />
    </div>
  </div>
</template>

<script setup lang="ts">
const props = withDefaults(
  defineProps<{
    modelValue: number
    label: string
    unit?: string
    min?: number
    max?: number
    step?: number
    disabled?: boolean
  }>(),
  { unit: '', min: 0, max: 100, step: 1 },
)
const emit = defineEmits<{ 'update:modelValue': [number] }>()

function clamp(n: number) {
  if (Number.isNaN(n)) return props.min
  return Math.min(props.max, Math.max(props.min, Math.round(n)))
}

function onSlider(e: Event) {
  emit('update:modelValue', clamp(Number((e.target as any).value)))
}
function onInput(e: Event) {
  emit('update:modelValue', clamp(Number((e.target as any).value)))
}
</script>
