<script setup lang="ts">
import type { ChromeIconName } from './chrome-icons'
import ChromeIcon from './ChromeIcon.vue'

defineProps<{
  label: string
  icon?: ChromeIconName
  meta?: string
}>()
</script>

<template>
  <header class="panel-header">
    <span class="panel-header__icon">
      <ChromeIcon :name="icon ?? 'panel'" size="xs" />
    </span>
    <h2>{{ label }}</h2>
    <span v-if="meta" class="panel-header__meta">{{ meta }}</span>
  </header>
</template>
