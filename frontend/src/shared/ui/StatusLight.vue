<script setup lang="ts">
withDefaults(
  defineProps<{
    tone?: 'ready' | 'idle' | 'error'
  }>(),
  { tone: 'ready' },
)
</script>

<template>
  <span class="status-light" :class="`status-light--${tone}`" aria-hidden="true"></span>
</template>
