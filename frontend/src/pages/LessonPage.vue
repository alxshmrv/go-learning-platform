<script setup lang="ts">
import { computed } from 'vue'
import { useRoute } from 'vue-router'

import gopherCourse from '@/assets/brand/gopher-course.png'
import { routeLocation } from '@/app/navigation'
import CommentsPanel from '@/features/community/CommentsPanel.vue'
import LessonBlocks from '@/features/learning/LessonBlocks.vue'
import { learningErrorMessage, usePublishedLesson } from '@/features/learning/api'
import { useProfile } from '@/features/profile/api'
import {
  findProgressLesson,
  progressErrorMessage,
  useCompleteLesson,
  useProgressOverview,
} from '@/features/progress/api'
import BevelPanel from '@/shared/ui/BevelPanel.vue'
import PageTitlePlate from '@/shared/ui/PageTitlePlate.vue'
import PanelHeader from '@/shared/ui/PanelHeader.vue'
import SignalButton from '@/shared/ui/SignalButton.vue'
import SignalLink from '@/shared/ui/SignalLink.vue'

const route = useRoute()
const slug = computed(() => String(route.params.lessonSlug || ''))
const lesson = usePublishedLesson(slug)
const profile = useProfile()
const progress = useProgressOverview()
const completeLesson = useCompleteLesson()
const lessonProgress = computed(() =>
  findProgressLesson(progress.data.value, lesson.data.value?.lessonId || ''),
)
const lessonError = computed(() =>
  learningErrorMessage(lesson.error.value, 'Не удалось загрузить опубликованный урок.'),
)
const progressError = computed(() =>
  progressErrorMessage(
    completeLesson.error.value || progress.error.value,
    'Не удалось обновить прогресс урока.',
  ),
)
const completionHint = computed(() => {
  if (progress.isPending.value) return 'Проверяем обязательные задания…'
  if (progress.isError.value) return 'Прогресс временно недоступен.'
  if (lessonProgress.value?.status === 'completed') {
    return `Завершена версия ${lessonProgress.value.completedVersionNumber}. Новая публикация не сбросит этот результат.`
  }
  if (lessonProgress.value?.completionAvailable) {
    return 'Все обязательные задания завершены. Подтвердите завершение урока.'
  }
  return `Завершено заданий: ${lessonProgress.value?.completedTasks || 0}/${lessonProgress.value?.requiredTasks || 0}.`
})
const completionTitle = computed(() => {
  if (lessonProgress.value?.status === 'completed') return 'УРОК ЗАВЕРШЁН'
  if (lessonProgress.value?.completionAvailable) return 'ГОТОВ К ЗАВЕРШЕНИЮ'
  if (lessonProgress.value?.status === 'in_progress') return 'УРОК В РАБОТЕ'
  return 'УРОК НЕ НАЧАТ'
})

function confirmCompletion() {
  const currentLesson = lesson.data.value
  if (!currentLesson) return
  completeLesson.mutate({ lessonId: currentLesson.lessonId, lessonVersionId: currentLesson.versionId })
}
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
          <CommentsPanel target-type="lesson" :target-id="lesson.data.value.lessonId" />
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
          <BevelPanel tone="inset">
            <PanelHeader label="Завершение" icon="course" />
            <div class="lesson-completion" :data-status="lessonProgress?.status || 'not_started'">
              <strong>{{ completionTitle }}</strong>
              <p>{{ completionHint }}</p>
              <div v-if="progress.isError.value || completeLesson.isError.value" role="alert">
                <p>{{ progressError }}</p>
                <SignalButton
                  v-if="progress.isError.value"
                  label="Повторить"
                  kind="utility"
                  @click="progress.refetch()"
                />
              </div>
              <SignalButton
                v-if="lessonProgress?.status !== 'completed'"
                :label="completeLesson.isPending.value ? 'Сохраняем…' : 'Завершить урок'"
                :disabled="!lessonProgress?.completionAvailable || completeLesson.isPending.value"
                @click="confirmCompletion"
              />
            </div>
          </BevelPanel>
          <SignalLink label="Вернуться к карте курса" :to="routeLocation('course')" />
        </aside>
      </div>
    </template>
  </div>
</template>
