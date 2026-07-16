<script setup lang="ts">
import type { RouteLocationRaw } from 'vue-router'
import { RouterLink } from 'vue-router'

import ForwardCue from './ForwardCue.vue'

withDefaults(
  defineProps<{
    label: string
    to: RouteLocationRaw
    kind?: 'default' | 'hero'
  }>(),
  { kind: 'default' },
)
</script>

<template>
  <RouterLink class="signal-link" :class="`signal-link--${kind}`" :to="to">
    <span>{{ label }}</span>
    <ForwardCue surface="round" :size="kind === 'hero' ? 'lg' : 'md'" />
  </RouterLink>
</template>
