<script setup lang="ts">
import { chromeIconPaths, type ChromeIconName } from './chrome-icons'

withDefaults(
  defineProps<{
    name: ChromeIconName
    size?: 'xs' | 'sm' | 'md'
  }>(),
  { size: 'sm' },
)
</script>

<template>
  <span class="chrome-icon" :class="`chrome-icon--${size}`" aria-hidden="true">
    <svg viewBox="0 0 16 16" fill="none" focusable="false">
      <path v-for="path in chromeIconPaths[name]" :key="path" :d="path" />
    </svg>
  </span>
</template>
