<script setup lang="ts">
import { computed } from 'vue'
import { RouterLink } from 'vue-router'

import gopherDashboard from '@/assets/brand/gopher-dashboard.png'
import { lessonLocation, routeLocation, type PlatformRoute } from '@/app/navigation'
import { progressErrorMessage, useProgressOverview } from '@/features/progress/api'
import BevelPanel from '@/shared/ui/BevelPanel.vue'
import ChromeIcon from '@/shared/ui/ChromeIcon.vue'
import type { ChromeIconName } from '@/shared/ui/chrome-icons'
import ForwardCue from '@/shared/ui/ForwardCue.vue'
import GoWordmark from '@/shared/ui/GoWordmark.vue'
import PanelHeader from '@/shared/ui/PanelHeader.vue'
import SignalButton from '@/shared/ui/SignalButton.vue'
import SignalLink from '@/shared/ui/SignalLink.vue'
import StatusLight from '@/shared/ui/StatusLight.vue'
import UtilityNotice from '@/shared/ui/UtilityNotice.vue'

const progress = useProgressOverview()
const modules = computed(() =>
  (progress.data.value?.sections || []).flatMap((section) => section.modules),
)
const aggregate = computed(() => progress.data.value?.aggregate)
const progressError = computed(() =>
  progressErrorMessage(progress.error.value, 'Не удалось загрузить прогресс курса.'),
)
const courseStatus = computed(() => {
  if (progress.isPending.value) {
    return { title: 'СИНХРОНИЗИРУЕМ ПРОГРЕСС', detail: 'Собираем актуальный маршрут и результаты заданий.' }
  }
  if (progress.isError.value) {
    return { title: 'ПРОГРЕСС НЕДОСТУПЕН', detail: 'Read model не вернул состояние курса.' }
  }
  if (aggregate.value?.status === 'completed') {
    return { title: 'КУРС ЗАВЕРШЁН', detail: 'Все опубликованные уроки отмечены завершёнными.' }
  }
  return { title: 'МАРШРУТ АКТИВЕН', detail: 'Все опубликованные уроки открыты; порядок остаётся рекомендуемым.' }
})
const systems = computed(() => [
  {
    label: 'Уроки',
    value: aggregate.value ? `${aggregate.value.completedLessons}/${aggregate.value.totalLessons}` : '—',
    state: progress.isPending.value || progress.isError.value ? 'idle' : 'ready',
  },
  {
    label: 'Практика',
    value: progress.data.value ? `${progress.data.value.tasks.completed}/${progress.data.value.tasks.required}` : '—',
    state: progress.isPending.value || progress.isError.value ? 'idle' : 'ready',
  },
  { label: 'Проекты', value: '0 снимков', state: 'ready' },
] as const)

const quickLinks: Array<{
  route: PlatformRoute
  icon: ChromeIconName
  label: string
  detail: string
}> = [
  { route: 'practicePrototype', icon: 'practice', label: 'CODE LAB', detail: 'Открыть Runner' },
  { route: 'projects', icon: 'projects', label: 'PROJECT FILES', detail: 'Открыть библиотеку' },
]
</script>

<template>
  <div class="dashboard-page page-grid">
    <section class="hero-plate" aria-labelledby="dashboard-title">
      <div class="circuit-field" aria-hidden="true">
        <span v-for="index in 10" :key="index" :class="`circuit-node circuit-node--${index}`"></span>
      </div>
      <div class="hero-copy">
        <p class="eyebrow">СИСТЕМА ОБУЧЕНИЯ // PROGRESS ONLINE</p>
        <h1 id="dashboard-title" aria-label="Go Backend">
          <GoWordmark decorative descriptor="BACKEND" size="display" stacked plate />
        </h1>
        <p class="hero-tagline">Путь от синтаксиса языка до production-сервисов.</p>
        <SignalLink
          v-if="progress.data.value?.recommended"
          label="Продолжить урок"
          :to="lessonLocation(progress.data.value.recommended.slug)"
          kind="hero"
        />
        <SignalLink v-else label="Открыть маршрут" :to="routeLocation('course')" kind="hero" />
      </div>
      <img class="hero-gopher" :src="gopherDashboard" alt="" aria-hidden="true" />
      <div class="hero-module" aria-label="Состояние курса">
        <span class="hero-module__index">
          {{ String(aggregate?.totalLessons || 0).padStart(2, '0') }} PUBLISHED
        </span>
        <strong>{{ courseStatus.title }}</strong>
        <p>{{ courseStatus.detail }}</p>
      </div>
    </section>

    <div class="dashboard-main">
      <BevelPanel tone="light">
        <PanelHeader label="Учебный маршрут" icon="course" :meta="`${aggregate?.progressPercent || 0}%`" />
        <div
          v-if="!progress.isPending.value && !progress.isError.value"
          class="progress-console"
          :aria-label="`Общий прогресс курса: ${aggregate?.progressPercent || 0} процентов`"
        >
          <div class="progress-console__readout">
            <span>COURSE PROGRESS</span>
            <strong>{{ String(aggregate?.progressPercent || 0).padStart(3, '0') }}%</strong>
          </div>
          <div class="progress-track" aria-hidden="true">
            <span :style="{ width: `${aggregate?.progressPercent || 0}%` }"></span>
          </div>
          <p>
            Завершено {{ aggregate?.completedLessons || 0 }} из {{ aggregate?.totalLessons || 0 }}
            опубликованных уроков.
          </p>
        </div>
        <div v-else-if="progress.isPending.value" class="content-state" role="status">
          Собираем актуальный прогресс…
        </div>
        <div v-else class="content-state content-state--error" role="alert">
          <p>{{ progressError }}</p>
          <SignalButton label="Повторить" kind="utility" @click="progress.refetch()" />
        </div>

        <ol v-if="modules.length" class="module-list">
          <li v-for="(module, index) in modules" :key="module.id" class="module-row">
            <span class="module-code">{{ String(index + 1).padStart(2, '0') }}</span>
            <div class="module-copy">
              <strong>{{ module.title }}</strong>
              <span>{{ module.aggregate.completedLessons }}/{{ module.aggregate.totalLessons }} уроков</span>
            </div>
            <span class="module-progress">{{ module.aggregate.progressPercent }}%</span>
            <ForwardCue surface="chip" size="sm" />
          </li>
        </ol>
      </BevelPanel>

      <BevelPanel tone="inset">
        <PanelHeader label="Учебная статистика" icon="activity" meta="Текущий курс" />
        <div class="empty-module">
          <div class="empty-module__glyph"><ChromeIcon name="activity" size="md" /></div>
          <div>
            <strong>{{ progress.data.value?.tasks.attempts || 0 }} попыток проверки</strong>
            <p>
              Самостоятельно завершено {{ progress.data.value?.tasks.completedIndependently || 0 }};
              после просмотра решения — {{ progress.data.value?.tasks.completedAfterSolution || 0 }}.
            </p>
          </div>
        </div>
      </BevelPanel>
    </div>

    <aside class="dashboard-rail" aria-label="Боковая панель">
      <BevelPanel tone="carbon">
        <PanelHeader label="Быстрый старт" icon="play" />
        <RouterLink
          v-for="link in quickLinks"
          :key="link.route"
          class="command-link"
          :to="routeLocation(link.route)"
        >
          <span class="command-link__icon"><ChromeIcon :name="link.icon" size="sm" /></span>
          <span><strong>{{ link.label }}</strong><small>{{ link.detail }}</small></span>
          <ForwardCue surface="round" size="xs" />
        </RouterLink>
      </BevelPanel>

      <BevelPanel tone="light">
        <PanelHeader label="Состояние модулей" icon="admin" />
        <dl class="system-list">
          <div v-for="system in systems" :key="system.label">
            <dt><StatusLight :tone="system.state" />{{ system.label }}</dt>
            <dd>{{ system.value }}</dd>
          </div>
        </dl>
      </BevelPanel>

      <UtilityNotice label="STAGE 4A" title="Прогресс подключён">
        Завершение уроков, course map и следующая рекомендация работают на реальных данных.
        Активное время, streak и achievements остаются следующим срезом Stage 4.
      </UtilityNotice>
    </aside>
  </div>
</template>
