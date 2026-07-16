<script setup lang="ts">
import { computed } from 'vue'
import { useRoute } from 'vue-router'

import gopherCourse from '@/assets/brand/gopher-course.png'
import { routeLocation } from '@/app/navigation'
import LessonBlocks from '@/features/learning/LessonBlocks.vue'
import { learningErrorMessage, usePublishedLesson } from '@/features/learning/api'
import { useProfile } from '@/features/profile/api'
import BevelPanel from '@/shared/ui/BevelPanel.vue'
import PageTitlePlate from '@/shared/ui/PageTitlePlate.vue'
import PanelHeader from '@/shared/ui/PanelHeader.vue'
import SignalButton from '@/shared/ui/SignalButton.vue'
import SignalLink from '@/shared/ui/SignalLink.vue'

const route = useRoute()
const slug = computed(() => String(route.params.lessonSlug || ''))
const lesson = usePublishedLesson(slug)
const profile = useProfile()
const lessonError = computed(() =>
  learningErrorMessage(lesson.error.value, 'Не удалось загрузить опубликованный урок.'),
)
</script>

<template>
  <div class="lesson-page">
    <div v-if="lesson.isPending.value" class="content-state" role="status">
      Загружаем опубликованный урок…
    </div>
    <BevelPanel v-else-if="lesson.isError.value" tone="light">
      <PanelHeader label="Урок недоступен" icon="info" />
      <div class="content-state content-state--error" role="alert">
        <p>{{ lessonError }}</p>
        <SignalButton label="Повторить" kind="utility" @click="lesson.refetch()" />
      </div>
    </BevelPanel>

    <template v-else-if="lesson.data.value">
      <PageTitlePlate
        eyebrow="КУРС / ОПУБЛИКОВАННЫЙ УРОК"
        :title="lesson.data.value.title"
        :description="lesson.data.value.summary"
        :mascot-src="gopherCourse"
        mascot-placement="course"
        tone="ice"
        density="compact"
      >
        <template #aside>
          <div class="version-cartridge version-cartridge--published">
            <span>PUBLISHED</span>
            <strong>V{{ lesson.data.value.versionNumber }}</strong>
            <small>IMMUTABLE</small>
          </div>
        </template>
      </PageTitlePlate>

      <div class="lesson-reading-layout">
        <main class="lesson-reading-column">
          <BevelPanel tone="light">
            <PanelHeader label="Материал урока" icon="theory" :meta="`version ${lesson.data.value.versionNumber}`" />
            <LessonBlocks
              :blocks="lesson.data.value.blocks"
              :auto-expand-c-sharp="profile.data.value?.autoExpandCSharp || false"
            />
          </BevelPanel>
        </main>

        <aside class="lesson-reading-rail" aria-label="Сведения об уроке">
          <BevelPanel tone="carbon">
            <PanelHeader label="Версия" icon="info" />
            <dl class="lesson-version-readout">
              <div><dt>STATE</dt><dd>PUBLISHED</dd></div>
              <div><dt>VERSION</dt><dd>{{ lesson.data.value.versionNumber }}</dd></div>
              <div><dt>BLOCKS</dt><dd>{{ lesson.data.value.blocks.length }}</dd></div>
            </dl>
          </BevelPanel>
          <SignalLink label="Вернуться к карте курса" :to="routeLocation('course')" />
        </aside>
      </div>
    </template>
  </div>
</template>
