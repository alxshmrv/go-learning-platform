<script setup lang="ts">
import { computed } from 'vue'

import gopherCourse from '@/assets/brand/gopher-course.png'
import { lessonLocation } from '@/app/navigation'
import { learningErrorMessage, usePublishedCourse } from '@/features/learning/api'
import BevelPanel from '@/shared/ui/BevelPanel.vue'
import PageTitlePlate from '@/shared/ui/PageTitlePlate.vue'
import PanelHeader from '@/shared/ui/PanelHeader.vue'
import SignalButton from '@/shared/ui/SignalButton.vue'
import SignalLink from '@/shared/ui/SignalLink.vue'

const course = usePublishedCourse()
const lessonCount = computed(
  () =>
    course.data.value?.sections.reduce(
      (total, section) =>
        total + section.modules.reduce((moduleTotal, module) => moduleTotal + module.lessons.length, 0),
      0,
    ) || 0,
)
const courseError = computed(() =>
  learningErrorMessage(course.error.value, 'Не удалось загрузить опубликованный маршрут.'),
)
</script>

<template>
  <div class="content-page">
    <PageTitlePlate
      eyebrow="COURSE MAP // PUBLISHED"
      :title="course.data.value?.title || 'Учебный маршрут'"
      description="Все опубликованные уроки доступны сразу; порядок остаётся рекомендуемым."
      :mascot-src="gopherCourse"
      mascot-placement="course"
    >
      <template #aside>
        <div class="title-dial" :aria-label="`Опубликовано уроков: ${lessonCount}`">
          <span>LESSONS</span>
          <strong>{{ String(lessonCount).padStart(3, '0') }}</strong>
        </div>
      </template>
    </PageTitlePlate>

    <div v-if="course.isPending.value" class="content-state" role="status">
      Загружаем опубликованный маршрут…
    </div>
    <BevelPanel v-else-if="course.isError.value" tone="light">
      <PanelHeader label="Маршрут недоступен" icon="info" />
      <div class="content-state content-state--error" role="alert">
        <p>{{ courseError }}</p>
        <SignalButton label="Повторить" kind="utility" @click="course.refetch()" />
      </div>
    </BevelPanel>

    <div v-else class="course-layout">
      <BevelPanel tone="light">
        <PanelHeader label="Разделы курса" icon="course" :meta="`${lessonCount} опубликовано`" />
        <div class="course-tree">
          <section v-for="section in course.data.value?.sections" :key="section.id" class="course-section">
            <header>
              <span>SECTION {{ String(section.position + 1).padStart(2, '0') }}</span>
              <h2>{{ section.title }}</h2>
            </header>
            <article v-for="module in section.modules" :key="module.id" class="course-module">
              <h3>MODULE {{ String(module.position + 1).padStart(2, '0') }} // {{ module.title }}</h3>
              <ul>
                <li v-for="lesson in module.lessons" :key="lesson.id">
                  <div>
                    <span>LESSON {{ String(lesson.position + 1).padStart(2, '0') }}</span>
                    <strong>{{ lesson.title }}</strong>
                    <p>{{ lesson.summary }}</p>
                  </div>
                  <div class="course-lesson__action">
                    <small>VERSION {{ lesson.publishedVersionNumber }}</small>
                    <SignalLink label="Открыть урок" :to="lessonLocation(lesson.slug)" />
                  </div>
                </li>
              </ul>
            </article>
          </section>
        </div>
      </BevelPanel>

      <BevelPanel tone="inset">
        <PanelHeader label="Правила маршрута" icon="info" />
        <ul class="rules-list">
          <li><span>01</span>Все опубликованные уроки доступны сразу.</li>
          <li><span>02</span>Практика находится внутри урока.</li>
          <li><span>03</span>Новая версия не меняет предыдущую.</li>
        </ul>
      </BevelPanel>
    </div>
  </div>
</template>
