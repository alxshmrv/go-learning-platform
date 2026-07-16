<script setup lang="ts">
import gopherCourse from '@/assets/brand/gopher-course.png'
import { routeLocation } from '@/app/navigation'
import BevelPanel from '@/shared/ui/BevelPanel.vue'
import PageTitlePlate from '@/shared/ui/PageTitlePlate.vue'
import PanelHeader from '@/shared/ui/PanelHeader.vue'
import SignalLink from '@/shared/ui/SignalLink.vue'
</script>

<template>
  <div class="content-page">
    <PageTitlePlate
      eyebrow="COURSE MAP // 00"
      title="Учебный маршрут"
      description="Последовательная карта курса появится здесь после публикации первых материалов."
      :mascot-src="gopherCourse"
      mascot-placement="course"
    >
      <template #aside>
        <div class="title-dial" aria-label="Опубликовано 0 уроков">
          <span>LESSONS</span>
          <strong>000</strong>
        </div>
      </template>
    </PageTitlePlate>

    <div class="course-layout">
      <BevelPanel tone="light">
        <PanelHeader label="Разделы курса" icon="course" meta="0 опубликовано" />
        <div class="course-empty">
          <div class="course-empty__diagram" aria-hidden="true">
            <span>SECTION</span><i></i><span>MODULE</span><i></i><span>LESSON</span>
          </div>
          <h2>Контент ещё не загружен</h2>
          <p>
            Каркас уже поддерживает будущую структуру «раздел → модуль → урок». Прототип не
            подменяет её демонстрационными темами.
          </p>
          <SignalLink label="Осмотреть поверхность урока" :to="routeLocation('lessonPrototype')" />
        </div>
      </BevelPanel>

      <BevelPanel tone="inset">
        <PanelHeader label="Правила маршрута" icon="info" />
        <ul class="rules-list">
          <li><span>01</span>Все опубликованные уроки доступны сразу.</li>
          <li><span>02</span>Практика находится внутри урока.</li>
          <li><span>03</span>Обновление урока не сбрасывает прогресс.</li>
        </ul>
      </BevelPanel>
    </div>
  </div>
</template>
