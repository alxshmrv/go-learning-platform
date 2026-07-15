<script setup lang="ts">
import { RouterLink } from 'vue-router'

import gopherDashboard from '@/assets/brand/gopher-dashboard.png'
import BevelPanel from '@/shared/ui/BevelPanel.vue'
import GoWordmark from '@/shared/ui/GoWordmark.vue'
import PanelHeader from '@/shared/ui/PanelHeader.vue'

const modules = [
  { code: '01', label: 'Основы', go: true, state: 'Каркас раздела', progress: 0 },
  { code: '02', label: 'Идиоматичный', go: true, state: 'Ожидает наполнения', progress: 0 },
  { code: '03', label: 'Backend и HTTP', go: false, state: 'Ожидает наполнения', progress: 0 },
]

const systems = [
  { label: 'Маршрут', value: '0 уроков', state: 'ready' },
  { label: 'Практика', value: 'Runner off', state: 'idle' },
  { label: 'Проекты', value: '0 снимков', state: 'ready' },
]
</script>

<template>
  <div class="dashboard-page page-grid">
    <section class="hero-plate" aria-labelledby="dashboard-title">
      <div class="circuit-field" aria-hidden="true">
        <span v-for="index in 10" :key="index" :class="`circuit-node circuit-node--${index}`"></span>
      </div>
      <div class="hero-copy">
        <p class="eyebrow">СИСТЕМА ОБУЧЕНИЯ // КАРКАС</p>
        <h1 id="dashboard-title" aria-label="Go Backend">
          <GoWordmark decorative descriptor="BACKEND" size="display" stacked plate />
        </h1>
        <p class="hero-tagline">Путь от синтаксиса языка до production-сервисов.</p>
        <RouterLink class="hero-action" to="/course">
          Открыть маршрут
          <span aria-hidden="true">›</span>
        </RouterLink>
      </div>
      <img class="hero-gopher" :src="gopherDashboard" alt="" aria-hidden="true" />
      <div class="hero-module" aria-label="Состояние курса">
        <span class="hero-module__index">00 / 00</span>
        <strong>КУРС ПОКА ПУСТ</strong>
        <p>Навигация и учебные поверхности готовы к будущему контенту.</p>
      </div>
    </section>

    <div class="dashboard-main">
      <BevelPanel tone="light">
        <PanelHeader label="Учебный маршрут" icon="≡" meta="0%" />
        <div class="progress-console" aria-label="Общий прогресс курса: 0 процентов">
          <div class="progress-console__readout">
            <span>COURSE PROGRESS</span>
            <strong>000%</strong>
          </div>
          <div class="progress-track" aria-hidden="true">
            <span></span>
          </div>
          <p>Опубликованных уроков ещё нет. Все будущие уроки останутся доступны без блокировок.</p>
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
            <span class="arrow-chip" aria-hidden="true">›</span>
          </li>
        </ol>
      </BevelPanel>

      <BevelPanel tone="inset">
        <PanelHeader label="Последняя активность" icon="⌁" meta="Сегодня" />
        <div class="empty-module">
          <div class="empty-module__glyph" aria-hidden="true">∷</div>
          <div>
            <strong>Здесь появится история обучения</strong>
            <p>После наполнения платформа покажет продолжительность, попытки и завершённые уроки.</p>
          </div>
        </div>
      </BevelPanel>
    </div>

    <aside class="dashboard-rail" aria-label="Боковая панель">
      <BevelPanel tone="carbon">
        <PanelHeader label="Быстрый старт" icon="▶" />
        <RouterLink class="command-link" to="/course/lessons/prototype">
          <span class="command-link__icon" aria-hidden="true">&gt;_</span>
          <span><strong>CODE LAB</strong><small>Осмотреть редактор</small></span>
          <span aria-hidden="true">›</span>
        </RouterLink>
        <RouterLink class="command-link" to="/projects">
          <span class="command-link__icon" aria-hidden="true">▦</span>
          <span><strong>PROJECT FILES</strong><small>Открыть библиотеку</small></span>
          <span aria-hidden="true">›</span>
        </RouterLink>
      </BevelPanel>

      <BevelPanel tone="light">
        <PanelHeader label="Состояние модулей" icon="◆" />
        <dl class="system-list">
          <div v-for="system in systems" :key="system.label">
            <dt>
              <span class="status-light" :class="`status-light--${system.state}`" aria-hidden="true"></span>
              {{ system.label }}
            </dt>
            <dd>{{ system.value }}</dd>
          </div>
        </dl>
      </BevelPanel>

      <BevelPanel tone="default" class="utility-card">
        <span class="utility-tab">ПРОТОТИП</span>
        <strong>Фундамент собран</strong>
        <p>Сейчас можно оценить desktop shell и визуальную систему без фиктивного backend.</p>
      </BevelPanel>
    </aside>
  </div>
</template>
