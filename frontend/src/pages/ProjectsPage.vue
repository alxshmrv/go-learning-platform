<script setup lang="ts">
import gopherProjects from '@/assets/brand/gopher-projects.png'
import BevelPanel from '@/shared/ui/BevelPanel.vue'
import GoWordmark from '@/shared/ui/GoWordmark.vue'
import PageTitlePlate from '@/shared/ui/PageTitlePlate.vue'
import PanelHeader from '@/shared/ui/PanelHeader.vue'
</script>

<template>
  <div class="content-page">
    <PageTitlePlate
      eyebrow="READ ONLY // PROJECT LIBRARY"
      title="Библиотека проектов"
      :mascot-src="gopherProjects"
      mascot-placement="projects"
      tone="ice"
    >
      <template #description>
        <span aria-label="Эталонные Go-проекты будут доступны для чтения и разбора, но никогда для запуска.">
          Эталонные <GoWordmark decorative size="inline" />-проекты будут доступны для чтения и разбора,
          но никогда для запуска.
        </span>
      </template>
    </PageTitlePlate>

    <BevelPanel tone="light">
      <PanelHeader label="Каталог" icon="search" meta="0 проектов" />
      <form class="filter-console" @submit.prevent>
        <label>
          <span>ПОИСК</span>
          <input type="search" placeholder="Название, технология или практика" disabled />
        </label>
        <label>
          <span>УРОВЕНЬ</span>
          <select disabled>
            <option>Все уровни</option>
          </select>
        </label>
        <button type="submit" disabled>НАЙТИ</button>
      </form>

      <div class="library-empty">
        <div class="file-stack" aria-hidden="true">
          <span><GoWordmark decorative size="inline" /></span>
          <span>README</span>
          <span>COMMIT</span>
        </div>
        <div>
          <h2>Снимков проектов пока нет</h2>
          <p>
            После подключения импорта здесь появятся README, дерево файлов, source tabs и
            аннотации к строкам.
          </p>
        </div>
      </div>
    </BevelPanel>
  </div>
</template>
