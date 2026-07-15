<script setup lang="ts">
import goLogo from '@/assets/brand/go-logo-aqua.svg'

withDefaults(
  defineProps<{
    decorative?: boolean
    descriptor?: string
    plate?: boolean
    size?: 'inline' | 'compact' | 'display'
    stacked?: boolean
  }>(),
  {
    decorative: false,
    descriptor: '',
    plate: false,
    size: 'compact',
    stacked: false,
  },
)
</script>

<template>
  <span
    class="go-wordmark"
    :class="[
      `go-wordmark--${size}`,
      { 'go-wordmark--stacked': stacked, 'go-wordmark--plate': plate },
    ]"
    :role="decorative ? undefined : 'img'"
    :aria-label="decorative ? undefined : 'Go'"
    :aria-hidden="decorative ? 'true' : undefined"
  >
    <span class="go-wordmark__logo-window">
      <img :src="goLogo" alt="" draggable="false" />
    </span>
    <span v-if="descriptor" class="go-wordmark__descriptor">{{ descriptor }}</span>
  </span>
</template>

<style scoped>
.go-wordmark {
  display: inline-flex;
  align-items: center;
  gap: 0.26em;
  max-width: 100%;
  vertical-align: -0.12em;
}

.go-wordmark--stacked {
  flex-direction: column;
  align-items: flex-start;
  gap: 1px;
}

.go-wordmark__logo-window {
  position: relative;
  display: inline-block;
  flex: 0 0 auto;
  aspect-ratio: 2.75 / 1;
  overflow: hidden;
}

.go-wordmark__logo-window img {
  display: block;
  width: 100%;
  height: 100%;
  object-fit: cover;
  object-position: center;
  pointer-events: none;
  user-select: none;
}

.go-wordmark__descriptor {
  color: currentColor;
  font-family: "Arial Black", Arial, sans-serif;
  font-weight: 900;
  line-height: 0.9;
  letter-spacing: -0.04em;
  text-transform: uppercase;
}

.go-wordmark--inline .go-wordmark__logo-window {
  width: 2.55em;
  height: 0.92em;
}

.go-wordmark--inline .go-wordmark__descriptor {
  font-size: 1em;
}

.go-wordmark--compact .go-wordmark__logo-window {
  width: 68px;
  height: 25px;
}

.go-wordmark--compact .go-wordmark__descriptor {
  font-size: 20px;
}

.go-wordmark--display .go-wordmark__logo-window {
  width: clamp(150px, 19vw, 222px);
  height: clamp(55px, 7vw, 81px);
}

.go-wordmark--display .go-wordmark__descriptor {
  font-size: clamp(42px, 7vw, 64px);
  -webkit-text-stroke: 2px var(--carbon);
  text-shadow: 4px 4px 0 var(--chrome-indigo), 7px 7px 0 rgb(33 36 46 / 44%);
}

.go-wordmark--plate .go-wordmark__logo-window {
  padding: 3px 8px;
  background: var(--surface);
  border-top: 2px solid var(--surface);
  border-right: 2px solid var(--chrome-indigo);
  border-bottom: 4px solid var(--chrome-indigo);
  border-left: 2px solid var(--ice);
  box-shadow: 3px 3px 0 rgb(33 36 46 / 40%);
  clip-path: polygon(6px 0, 100% 0, 100% calc(100% - 6px), calc(100% - 6px) 100%, 0 100%, 0 6px);
}
</style>
