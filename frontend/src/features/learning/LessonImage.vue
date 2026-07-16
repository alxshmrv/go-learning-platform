<script setup lang="ts">
import { onBeforeUnmount, ref, toRef, watch } from 'vue'

import { useContentImage } from './api'

const props = defineProps<{ assetId: string; alt: string; title?: string }>()
const image = useContentImage(toRef(props, 'assetId'))
const objectURL = ref('')

watch(
  () => image.data.value,
  (blob) => {
    if (objectURL.value) URL.revokeObjectURL(objectURL.value)
    objectURL.value = blob ? URL.createObjectURL(blob) : ''
  },
  { immediate: true },
)

onBeforeUnmount(() => {
  if (objectURL.value) URL.revokeObjectURL(objectURL.value)
})
</script>

<template>
  <figure class="lesson-block lesson-block--image">
    <div v-if="image.isPending.value" class="lesson-media-state" role="status">
      Загружаем изображение…
    </div>
    <div v-else-if="image.isError.value" class="lesson-media-state" role="alert">
      Изображение недоступно.
    </div>
    <img v-else-if="objectURL" :src="objectURL" :alt="alt" />
    <figcaption v-if="title">{{ title }}</figcaption>
  </figure>
</template>
