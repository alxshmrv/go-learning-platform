<script setup lang="ts">
withDefaults(
  defineProps<{
    surface?: 'round' | 'chip' | 'segment'
    size?: 'xs' | 'sm' | 'md' | 'lg'
    tone?: 'signal' | 'muted'
  }>(),
  {
    surface: 'round',
    size: 'md',
    tone: 'signal',
  },
)
</script>

<template>
  <span
    class="forward-cue"
    :class="[
      `forward-cue--${surface}`,
      `forward-cue--${size}`,
      `forward-cue--${tone}`,
    ]"
    aria-hidden="true"
  >
    <svg
      class="forward-cue__glyph"
      viewBox="0 0 12 18"
      fill="none"
      focusable="false"
    >
      <path d="M3 2.5 8.5 9 3 15.5" />
    </svg>
  </span>
</template>
