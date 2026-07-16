<script setup lang="ts">
import BevelPanel from './BevelPanel.vue'

defineProps<{
  label: string
  title: string
}>()
</script>

<template>
  <BevelPanel tone="default" class="utility-notice">
    <span class="utility-tab">{{ label }}</span>
    <strong>{{ title }}</strong>
    <p><slot /></p>
  </BevelPanel>
</template>
