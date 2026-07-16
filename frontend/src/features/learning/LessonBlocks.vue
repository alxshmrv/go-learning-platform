<script setup lang="ts">
import type { LessonBlock } from './api'

defineProps<{
  blocks: LessonBlock[]
  autoExpandCSharp?: boolean
}>()
</script>

<template>
  <div class="lesson-blocks">
    <template v-for="block in blocks" :key="block.id">
      <section v-if="block.kind === 'markdown'" class="lesson-block lesson-block--markdown">
        <div class="lesson-markdown" v-html="block.renderedHtml"></div>
      </section>

      <section v-else-if="block.kind === 'code'" class="lesson-block lesson-block--code">
        <header>
          <span>{{ block.title || 'CODE' }}</span>
          <span>{{ block.language || 'text' }}</span>
        </header>
        <pre><code>{{ block.body }}</code></pre>
      </section>

      <aside
        v-else-if="block.kind === 'callout'"
        class="lesson-block lesson-block--callout"
        :class="`lesson-block--${block.calloutTone || 'info'}`"
      >
        <strong>{{ block.title || 'Обратите внимание' }}</strong>
        <div class="lesson-markdown" v-html="block.renderedHtml"></div>
      </aside>

      <details
        v-else-if="block.kind === 'csharp_comparison'"
        class="lesson-block lesson-block--comparison"
        :open="autoExpandCSharp"
      >
        <summary>{{ block.title || 'Сравнение с C#' }}</summary>
        <div class="lesson-markdown" v-html="block.renderedHtml"></div>
      </details>
    </template>
  </div>
</template>
