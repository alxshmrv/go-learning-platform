<script setup lang="ts">
withDefaults(
  defineProps<{
    eyebrow: string
    title: string
    description?: string
    mascotSrc: string
    mascotPlacement: 'course' | 'practice' | 'projects' | 'admin'
    tone?: 'lavender' | 'ice' | 'carbon'
    density?: 'default' | 'compact'
  }>(),
  {
    description: '',
    tone: 'lavender',
    density: 'default',
  },
)
</script>

<template>
  <header
    class="page-title-plate page-title-plate--with-mascot"
    :class="[`page-title-plate--${tone}`, `page-title-plate--${density}`]"
  >
    <div>
      <p class="eyebrow">{{ eyebrow }}</p>
      <h1>{{ title }}</h1>
      <p class="page-title-plate__description">
        <slot name="description">{{ description }}</slot>
      </p>
    </div>
    <img
      class="page-mascot"
      :class="`page-mascot--${mascotPlacement}`"
      :src="mascotSrc"
      alt=""
      aria-hidden="true"
    />
    <slot name="aside" />
  </header>
</template>
