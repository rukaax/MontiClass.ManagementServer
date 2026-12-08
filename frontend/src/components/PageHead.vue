<template>
  <div class="page-head">
    <div>
      <h1>{{ title }}</h1>
      <p v-if="sub">{{ sub }}</p>
    </div>
    <div class="spacer"></div>
    <div class="mdui-btn-row"><slot /></div>
  </div>
</template>

<script setup lang="ts">
defineProps<{ title: string; sub?: string }>()
</script>
