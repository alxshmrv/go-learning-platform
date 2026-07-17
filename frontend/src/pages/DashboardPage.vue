<script setup lang="ts">
import { computed } from 'vue'
import { RouterLink } from 'vue-router'

import gopherDashboard from '@/assets/brand/gopher-dashboard.png'
import { lessonLocation, routeLocation, type PlatformRoute } from '@/app/navigation'
import {
  achievementPresentation,
  activityLevel,
  formatActiveTime,
} from '@/features/progress/activity'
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
const activity = computed(() => progress.data.value?.activity)
const achievements = computed(() =>
  (progress.data.value?.achievements || []).map((achievement) => ({
    ...achievement,
    ...achievementPresentation[achievement.code],
  })),
)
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
  {
    label: 'Серия',
    value: activity.value ? `${activity.value.currentStreakDays} дн.` : '—',
    state: progress.isPending.value || progress.isError.value ? 'idle' : 'ready',
  },
] as const)

const lastActivity = computed(() => {
  if (!activity.value?.lastActivityAt) return 'Нет активности'
  return new Intl.DateTimeFormat('ru-RU', {
    day: 'numeric',
    month: 'short',
    hour: '2-digit',
    minute: '2-digit',
  }).format(new Date(activity.value.lastActivityAt))
})

function calendarDayLabel(day: { date: string; activeSeconds: number }) {
  const date = new Intl.DateTimeFormat('ru-RU', { day: 'numeric', month: 'long' }).format(
    new Date(`${day.date}T00:00:00`),
  )
  return `${date}: ${formatActiveTime(day.activeSeconds)}`
}

function achievementProgress(code: string, current: number, target: number) {
  if (code === 'active_hour') return `${formatActiveTime(current)} / 1 ч`
  return `${Math.min(current, target)} / ${target}`
}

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
        <PanelHeader
          label="Учебная активность"
          icon="activity"
          :meta="activity ? `Серия ${activity.currentStreakDays}` : '42 дня'"
        />
        <template v-if="activity">
          <dl class="activity-readouts">
            <div>
              <dt>ACTIVE TIME</dt>
              <dd>{{ formatActiveTime(activity.totalActiveSeconds) }}</dd>
            </div>
            <div>
              <dt>CURRENT STREAK</dt>
              <dd>{{ activity.currentStreakDays }} дн.</dd>
            </div>
            <div>
              <dt>LAST ACTIVITY</dt>
              <dd>{{ lastActivity }}</dd>
            </div>
          </dl>

          <div class="activity-calendar-shell">
            <ol class="activity-calendar" aria-label="Активность за последние 42 дня">
              <li
                v-for="day in activity.calendar"
                :key="day.date"
                :data-level="activityLevel(day.activeSeconds)"
                :aria-label="calendarDayLabel(day)"
              >
                <time :datetime="day.date">{{ day.date.slice(8) }}</time>
              </li>
            </ol>
            <div class="activity-calendar__legend" aria-hidden="true">
              <span>42 ДНЯ НАЗАД</span>
              <i data-level="0"></i><i data-level="1"></i><i data-level="2"></i><i data-level="3"></i>
              <span>СЕГОДНЯ</span>
            </div>
          </div>

          <p class="activity-practice-summary">
            {{ progress.data.value?.tasks.attempts || 0 }} попыток проверки · самостоятельно
            {{ progress.data.value?.tasks.completedIndependently || 0 }} · после решения
            {{ progress.data.value?.tasks.completedAfterSolution || 0 }}
          </p>
        </template>
        <div v-else class="content-state" role="status">Собираем учебную активность…</div>
      </BevelPanel>

      <BevelPanel tone="light">
        <PanelHeader
          label="Достижения"
          icon="activity"
          :meta="`${achievements.filter((item) => item.unlocked).length}/${achievements.length}`"
        />
        <ul v-if="achievements.length" class="achievement-grid">
          <li
            v-for="achievement in achievements"
            :key="achievement.code"
            :data-unlocked="achievement.unlocked"
          >
            <span class="achievement-grid__icon">
              <ChromeIcon :name="achievement.icon" size="sm" />
            </span>
            <span>
              <strong>{{ achievement.title }}</strong>
              <small>{{ achievement.detail }}</small>
            </span>
            <em>
              {{ achievement.unlocked ? 'ОТКРЫТО' : achievementProgress(achievement.code, achievement.current, achievement.target) }}
            </em>
          </li>
        </ul>
        <div v-else class="content-state" role="status">Загружаем достижения…</div>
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

      <UtilityNotice label="STAGE 4" title="Учебный цикл подключён">
        Завершение уроков, активное время, локальная серия, календарь и достижения работают на реальных данных.
      </UtilityNotice>
    </aside>
  </div>
</template>
