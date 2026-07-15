<script setup lang="ts">
withDefaults(
  defineProps<{
    as?: 'section' | 'article' | 'aside' | 'div'
    tone?: 'default' | 'light' | 'carbon' | 'inset'
  }>(),
  {
    as: 'section',
    tone: 'default',
  },
)
</script>

<template>
  <component :is="as" class="bevel-panel" :class="`bevel-panel--${tone}`">
    <slot />
  </component>
</template>
