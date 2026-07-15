<script setup lang="ts">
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
    <span class="signal-button__arrow" aria-hidden="true">›</span>
  </button>
</template>
