<script setup lang="ts">
defineProps<{
  label: string
  icon?: string
  meta?: string
}>()
</script>

<template>
  <header class="panel-header">
    <span class="panel-header__icon" aria-hidden="true">{{ icon ?? '▦' }}</span>
    <h2>{{ label }}</h2>
    <span v-if="meta" class="panel-header__meta">{{ meta }}</span>
  </header>
</template>
