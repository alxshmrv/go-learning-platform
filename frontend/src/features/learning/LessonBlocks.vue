<script setup lang="ts">
import type { LessonBlock } from './api'
import LessonImage from './LessonImage.vue'
import CommentsPanel from '@/features/community/CommentsPanel.vue'
import PracticeTask from '@/features/practice/PracticeTask.vue'

withDefaults(
  defineProps<{
    blocks: LessonBlock[]
    autoExpandCSharp?: boolean
    interactivePractice?: boolean
  }>(),
  {
    autoExpandCSharp: false,
    interactivePractice: true,
  },
)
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

      <section v-else-if="block.kind === 'table'" class="lesson-block lesson-block--table">
        <div class="lesson-markdown" v-html="block.renderedHtml"></div>
      </section>

      <LessonImage
        v-else-if="block.kind === 'image' && block.assetId"
        :asset-id="block.assetId"
        :alt="block.imageAlt || ''"
        :title="block.title"
      />

      <figure v-else-if="block.kind === 'video' && block.embedUrl" class="lesson-block lesson-block--video">
        <div class="lesson-video-frame">
          <iframe
            :src="block.embedUrl"
            :title="block.title || 'Видео к уроку'"
            loading="lazy"
            sandbox="allow-scripts allow-same-origin allow-presentation"
            referrerpolicy="strict-origin-when-cross-origin"
            allow="accelerometer; autoplay; encrypted-media; gyroscope; picture-in-picture"
            allowfullscreen
          ></iframe>
        </div>
        <figcaption v-if="block.title">{{ block.title }}</figcaption>
      </figure>

      <template v-else-if="block.kind === 'practice' && block.taskId && interactivePractice !== false">
        <PracticeTask :task-id="block.taskId" />
        <CommentsPanel target-type="task" :target-id="block.taskId" compact />
      </template>

      <section v-else-if="block.kind === 'practice'" class="lesson-block lesson-block--practice-preview">
        <strong>{{ block.task?.title || 'Практическое задание' }}</strong>
        <p>{{ block.task?.instructions || 'Интерактивная практика доступна в опубликованном уроке.' }}</p>
      </section>
    </template>
  </div>
</template>
