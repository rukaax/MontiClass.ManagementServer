<template>
  <section class="card" :class="{ flush }">
    <div v-if="title || $slots.actions" class="card-head" :style="flush ? 'padding: 18px 18px 0' : ''">
      <div>
        <div class="card-title">
          <i v-if="icon" :class="['fa-solid', icon]"></i>
          {{ title }}
        </div>
        <div v-if="sub" class="card-sub">{{ sub }}</div>
      </div>
      <div class="spacer"></div>
      <slot name="actions" />
    </div>
    <slot />
  </section>
</template>

<script setup lang="ts">
defineProps<{
  title?: string
  sub?: string
  icon?: string
  flush?: boolean
}>()
</script>
