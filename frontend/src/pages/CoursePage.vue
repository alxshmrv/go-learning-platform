<script setup lang="ts">
import { computed } from 'vue'

import gopherCourse from '@/assets/brand/gopher-course.png'
import { lessonLocation } from '@/app/navigation'
import { progressErrorMessage, useProgressOverview, type ProgressStatus } from '@/features/progress/api'
import BevelPanel from '@/shared/ui/BevelPanel.vue'
import PageTitlePlate from '@/shared/ui/PageTitlePlate.vue'
import PanelHeader from '@/shared/ui/PanelHeader.vue'
import SignalButton from '@/shared/ui/SignalButton.vue'
import SignalLink from '@/shared/ui/SignalLink.vue'

const progress = useProgressOverview()
const aggregate = computed(() => progress.data.value?.aggregate)
const progressError = computed(() =>
  progressErrorMessage(progress.error.value, 'Не удалось загрузить карту прогресса.'),
)

const statusLabels: Record<ProgressStatus, string> = {
  not_started: 'НЕ НАЧАТ',
  in_progress: 'В РАБОТЕ',
  completed: 'ЗАВЕРШЁН',
}
</script>

<template>
  <div class="content-page">
    <PageTitlePlate
      eyebrow="COURSE MAP // PROGRESS"
      :title="progress.data.value?.courseTitle || 'Учебный маршрут'"
      description="Все опубликованные уроки доступны сразу; порядок остаётся рекомендуемым."
      :mascot-src="gopherCourse"
      mascot-placement="course"
    >
      <template #aside>
        <div class="title-dial" :aria-label="`Прогресс курса: ${aggregate?.progressPercent || 0} процентов`">
          <span>PROGRESS</span>
          <strong>{{ String(aggregate?.progressPercent || 0).padStart(3, '0') }}%</strong>
        </div>
      </template>
    </PageTitlePlate>

    <div v-if="progress.isPending.value" class="content-state" role="status">
      Загружаем карту прогресса…
    </div>
    <BevelPanel v-else-if="progress.isError.value" tone="light">
      <PanelHeader label="Карта недоступна" icon="info" />
      <div class="content-state content-state--error" role="alert">
        <p>{{ progressError }}</p>
        <SignalButton label="Повторить" kind="utility" @click="progress.refetch()" />
      </div>
    </BevelPanel>

    <div v-else class="course-layout">
      <BevelPanel tone="light">
        <PanelHeader
          label="Разделы курса"
          icon="course"
          :meta="`${aggregate?.completedLessons || 0}/${aggregate?.totalLessons || 0} завершено`"
        />
        <div class="course-tree">
          <section v-for="section in progress.data.value?.sections" :key="section.id" class="course-section">
            <header>
              <span>SECTION {{ String(section.position + 1).padStart(2, '0') }}</span>
              <h2>{{ section.title }} // {{ section.aggregate.progressPercent }}%</h2>
            </header>
            <article v-for="module in section.modules" :key="module.id" class="course-module">
              <h3>
                MODULE {{ String(module.position + 1).padStart(2, '0') }} // {{ module.title }}
                // {{ module.aggregate.completedLessons }}/{{ module.aggregate.totalLessons }}
              </h3>
              <ul>
                <li
                  v-for="lesson in module.lessons"
                  :key="lesson.id"
                  :data-status="lesson.status"
                >
                  <div>
                    <span>
                      LESSON {{ String(lesson.position + 1).padStart(2, '0') }}
                      // {{ statusLabels[lesson.status] }}
                    </span>
                    <strong>{{ lesson.title }}</strong>
                    <p>{{ lesson.summary }}</p>
                    <small class="course-lesson__tasks">
                      TASKS {{ lesson.completedTasks }}/{{ lesson.requiredTasks }}
                    </small>
                  </div>
                  <div class="course-lesson__action">
                    <small>
                      VERSION {{ lesson.versionNumber }}
                      <template v-if="lesson.completedVersionNumber">
                        // COMPLETED V{{ lesson.completedVersionNumber }}
                      </template>
                    </small>
                    <SignalLink label="Открыть урок" :to="lessonLocation(lesson.slug)" />
                  </div>
                </li>
              </ul>
            </article>
          </section>
        </div>
      </BevelPanel>

      <div class="lesson-reading-rail">
        <BevelPanel tone="inset">
          <PanelHeader label="Следующий урок" icon="play" />
          <div v-if="progress.data.value?.recommended" class="course-recommendation">
            <strong>{{ progress.data.value.recommended.title }}</strong>
            <p>Первый незавершённый урок в опубликованном порядке курса.</p>
            <SignalLink
              label="Продолжить"
              :to="lessonLocation(progress.data.value.recommended.slug)"
            />
          </div>
          <div v-else class="course-recommendation" role="status">
            <strong>Курс завершён</strong>
            <p>Незавершённых опубликованных уроков не осталось.</p>
          </div>
        </BevelPanel>
        <BevelPanel tone="inset">
          <PanelHeader label="Правила маршрута" icon="info" />
          <ul class="rules-list">
            <li><span>01</span>Все опубликованные уроки доступны сразу.</li>
            <li><span>02</span>Завершение подтверждается явно после обязательных заданий.</li>
            <li><span>03</span>Новая версия не сбрасывает завершённый урок.</li>
          </ul>
        </BevelPanel>
      </div>
    </div>
  </div>
</template>
