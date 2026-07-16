<script setup lang="ts">
import ForwardCue from './ForwardCue.vue'

withDefaults(
  defineProps<{
    label: string
    kind?: 'forward' | 'utility' | 'dark'
    disabled?: boolean
    type?: 'button' | 'submit'
  }>(),
  {
    kind: 'forward',
    disabled: false,
    type: 'button',
  },
)
</script>

<template>
  <button class="signal-button" :class="`signal-button--${kind}`" :type="type" :disabled="disabled">
    <span>{{ label }}</span>
    <ForwardCue surface="segment" size="lg" :tone="disabled ? 'muted' : 'signal'" />
  </button>
</template>
