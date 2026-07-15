<script setup lang="ts">
import { RouterLink } from 'vue-router'

import gopherCourse from '@/assets/brand/gopher-course.png'
import BevelPanel from '@/shared/ui/BevelPanel.vue'
import PanelHeader from '@/shared/ui/PanelHeader.vue'
</script>

<template>
  <div class="content-page">
    <header class="page-title-plate page-title-plate--with-mascot">
      <div>
        <p class="eyebrow">COURSE MAP // 00</p>
        <h1>Учебный маршрут</h1>
        <p>Последовательная карта курса появится здесь после публикации первых материалов.</p>
      </div>
      <img class="page-mascot page-mascot--course" :src="gopherCourse" alt="" aria-hidden="true" />
      <div class="title-dial" aria-label="Опубликовано 0 уроков">
        <span>LESSONS</span>
        <strong>000</strong>
      </div>
    </header>

    <div class="course-layout">
      <BevelPanel tone="light">
        <PanelHeader label="Разделы курса" icon="≡" meta="0 опубликовано" />
        <div class="course-empty">
          <div class="course-empty__diagram" aria-hidden="true">
            <span>SECTION</span><i></i><span>MODULE</span><i></i><span>LESSON</span>
          </div>
          <h2>Контент ещё не загружен</h2>
          <p>
            Каркас уже поддерживает будущую структуру «раздел → модуль → урок». Прототип не
            подменяет её демонстрационными темами.
          </p>
          <RouterLink class="inline-action" to="/course/lessons/prototype">
            Осмотреть поверхность урока <span aria-hidden="true">›</span>
          </RouterLink>
        </div>
      </BevelPanel>

      <BevelPanel tone="inset">
        <PanelHeader label="Правила маршрута" icon="i" />
        <ul class="rules-list">
          <li><span>01</span>Все опубликованные уроки доступны сразу.</li>
          <li><span>02</span>Практика находится внутри урока.</li>
          <li><span>03</span>Обновление урока не сбрасывает прогресс.</li>
        </ul>
      </BevelPanel>
    </div>
  </div>
</template>
