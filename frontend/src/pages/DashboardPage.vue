<script setup lang="ts">
import { computed } from 'vue'
import { RouterLink } from 'vue-router'

import gopherDashboard from '@/assets/brand/gopher-dashboard.png'
import { routeLocation, type PlatformRoute } from '@/app/navigation'
import { usePublishedCourse } from '@/features/learning/api'
import BevelPanel from '@/shared/ui/BevelPanel.vue'
import ChromeIcon from '@/shared/ui/ChromeIcon.vue'
import type { ChromeIconName } from '@/shared/ui/chrome-icons'
import ForwardCue from '@/shared/ui/ForwardCue.vue'
import GoWordmark from '@/shared/ui/GoWordmark.vue'
import PanelHeader from '@/shared/ui/PanelHeader.vue'
import SignalLink from '@/shared/ui/SignalLink.vue'
import StatusLight from '@/shared/ui/StatusLight.vue'
import UtilityNotice from '@/shared/ui/UtilityNotice.vue'

const modules = [
  { code: '01', label: 'Основы', go: true, state: 'Каркас раздела', progress: 0 },
  { code: '02', label: 'Идиоматичный', go: true, state: 'Ожидает наполнения', progress: 0 },
  { code: '03', label: 'Backend и HTTP', go: false, state: 'Ожидает наполнения', progress: 0 },
]

const course = usePublishedCourse()
const lessonCount = computed(
  () =>
    course.data.value?.sections.reduce(
      (total, section) =>
        total + section.modules.reduce((moduleTotal, module) => moduleTotal + module.lessons.length, 0),
      0,
    ) || 0,
)
const courseReadout = computed(() => {
  if (course.isPending.value) return 'Загрузка'
  if (course.isError.value) return 'Недоступен'
  return `${lessonCount.value} опубликовано`
})
const courseStatus = computed(() => {
  if (course.isPending.value) {
    return { title: 'ПРОВЕРЯЕМ МАРШРУТ', detail: 'Запрашиваем published course через защищённый API.' }
  }
  if (course.isError.value) {
    return { title: 'МАРШРУТ НЕДОСТУПЕН', detail: 'Published course API не вернул доступный маршрут.' }
  }
  if (lessonCount.value === 0) {
    return { title: 'ПУБЛИКАЦИЙ НЕТ', detail: 'Content spine готов, но опубликованных уроков пока нет.' }
  }
  return { title: 'CONTENT SPINE ГОТОВ', detail: 'Опубликован минимальный заменяемый demo lesson.' }
})
const systems = computed(() => [
  { label: 'Маршрут', value: courseReadout.value, state: course.isError.value ? 'idle' : 'ready' },
  { label: 'Практика', value: 'Runner off', state: 'idle' },
  { label: 'Проекты', value: '0 снимков', state: 'ready' },
] as const)

const quickLinks: Array<{
  route: PlatformRoute
  icon: ChromeIconName
  label: string
  detail: string
}> = [
  { route: 'practicePrototype', icon: 'practice', label: 'CODE LAB', detail: 'Осмотреть редактор' },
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
        <p class="eyebrow">СИСТЕМА ОБУЧЕНИЯ // CONTENT SPINE</p>
        <h1 id="dashboard-title" aria-label="Go Backend">
          <GoWordmark decorative descriptor="BACKEND" size="display" stacked plate />
        </h1>
        <p class="hero-tagline">Путь от синтаксиса языка до production-сервисов.</p>
        <SignalLink label="Открыть маршрут" :to="routeLocation('course')" kind="hero" />
      </div>
      <img class="hero-gopher" :src="gopherDashboard" alt="" aria-hidden="true" />
      <div class="hero-module" aria-label="Состояние курса">
        <span class="hero-module__index">{{ String(lessonCount).padStart(2, '0') }} PUBLISHED</span>
        <strong>{{ courseStatus.title }}</strong>
        <p>{{ courseStatus.detail }}</p>
      </div>
    </section>

    <div class="dashboard-main">
      <BevelPanel tone="light">
        <PanelHeader label="Учебный маршрут" icon="course" meta="0%" />
        <div class="progress-console" aria-label="Общий прогресс курса: 0 процентов">
          <div class="progress-console__readout">
            <span>COURSE PROGRESS</span>
            <strong>000%</strong>
          </div>
          <div class="progress-track" aria-hidden="true">
            <span></span>
          </div>
          <p>Progress ещё не подключён. Опубликованные уроки уже доступны без блокировок.</p>
        </div>

        <ol class="module-list">
          <li v-for="module in modules" :key="module.code" class="module-row">
            <span class="module-code">{{ module.code }}</span>
            <div class="module-copy">
              <strong :aria-label="module.go ? `${module.label} Go` : module.label">
                {{ module.label }}
                <GoWordmark v-if="module.go" decorative size="inline" />
              </strong>
              <span>{{ module.state }}</span>
            </div>
            <span class="module-progress">{{ module.progress }}%</span>
            <ForwardCue surface="chip" size="sm" />
          </li>
        </ol>
      </BevelPanel>

      <BevelPanel tone="inset">
        <PanelHeader label="Последняя активность" icon="activity" meta="Сегодня" />
        <div class="empty-module">
          <div class="empty-module__glyph"><ChromeIcon name="activity" size="md" /></div>
          <div>
            <strong>Здесь появится история обучения</strong>
            <p>После наполнения платформа покажет продолжительность, попытки и завершённые уроки.</p>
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
            <dt>
              <StatusLight :tone="system.state" />
              {{ system.label }}
            </dt>
            <dd>{{ system.value }}</dd>
          </div>
        </dl>
      </BevelPanel>

      <UtilityNotice label="STAGE 2A" title="Content spine собран">
        Реальный опубликованный урок доступен в маршруте; Runner и progress пока не подключены.
      </UtilityNotice>
    </aside>
  </div>
</template>
