<script setup lang="ts">
import { computed, reactive, ref } from 'vue'
import { RouterLink } from 'vue-router'

import { projectLocation } from '@/app/navigation'
import gopherProjects from '@/assets/brand/gopher-projects.png'
import {
  projectErrorMessage,
  type ProjectFilters,
  useProjectCatalog,
} from '@/features/projects/api'
import BevelPanel from '@/shared/ui/BevelPanel.vue'
import ChromeIcon from '@/shared/ui/ChromeIcon.vue'
import ForwardCue from '@/shared/ui/ForwardCue.vue'
import GoWordmark from '@/shared/ui/GoWordmark.vue'
import PageTitlePlate from '@/shared/ui/PageTitlePlate.vue'
import PanelHeader from '@/shared/ui/PanelHeader.vue'
import SignalButton from '@/shared/ui/SignalButton.vue'

const emptyFilters = (): ProjectFilters => ({
  query: '',
  difficulty: '',
  topic: '',
  technology: '',
  practice: '',
})
const draft = reactive<ProjectFilters>(emptyFilters())
const applied = ref<ProjectFilters>(emptyFilters())
const catalog = useProjectCatalog(applied)
const projects = computed(() => catalog.data.value?.pages.flatMap((page) => page.projects) || [])
const errorMessage = computed(() =>
  projectErrorMessage(catalog.error.value, 'Не удалось загрузить библиотеку проектов.'),
)

function applyFilters() {
  applied.value = { ...draft }
}

function resetFilters() {
  Object.assign(draft, emptyFilters())
  applied.value = emptyFilters()
}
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
        <span>
          Эталонные <GoWordmark decorative size="inline" />-проекты: immutable snapshots,
          README и исходники только для чтения.
        </span>
      </template>
    </PageTitlePlate>

    <BevelPanel tone="light">
      <PanelHeader label="Поиск и фильтры" icon="search" :meta="`${projects.length} загружено`" />
      <form class="project-filter" role="search" @submit.prevent="applyFilters">
        <label class="project-filter__query">
          <span>ПОИСК</span>
          <input v-model="draft.query" type="search" placeholder="Название, описание или tag" />
        </label>
        <label>
          <span>СЛОЖНОСТЬ</span>
          <select v-model="draft.difficulty">
            <option value="">Все уровни</option>
            <option value="beginner">Начальный</option>
            <option value="intermediate">Средний</option>
            <option value="advanced">Продвинутый</option>
          </select>
        </label>
        <label><span>ТЕМА</span><input v-model="draft.topic" type="text" placeholder="HTTP" /></label>
        <label><span>ТЕХНОЛОГИЯ</span><input v-model="draft.technology" type="text" placeholder="PostgreSQL" /></label>
        <label><span>ПРАКТИКА</span><input v-model="draft.practice" type="text" placeholder="Testing" /></label>
        <div class="project-filter__actions">
          <SignalButton type="submit" label="Найти" />
          <button type="button" @click="resetFilters">СБРОСИТЬ</button>
        </div>
      </form>
    </BevelPanel>

    <div v-if="catalog.isPending.value" class="content-state" role="status">
      Загружаем project cartridges…
    </div>
    <BevelPanel v-else-if="catalog.isError.value" tone="light">
      <PanelHeader label="Каталог недоступен" icon="error" />
      <div class="content-state content-state--error" role="alert">
        <p>{{ errorMessage }}</p>
        <SignalButton label="Повторить" kind="utility" @click="catalog.refetch()" />
      </div>
    </BevelPanel>
    <BevelPanel v-else-if="projects.length === 0" tone="light">
      <PanelHeader label="Каталог" icon="projects" meta="0 проектов" />
      <div class="library-empty">
        <div class="file-stack" aria-hidden="true">
          <span><GoWordmark decorative size="inline" /></span>
          <span>README</span>
          <span>COMMIT</span>
        </div>
        <div>
          <h2>По этому запросу снимков нет</h2>
          <p>Измените фильтры или попросите администратора импортировать bounded GitHub/ZIP snapshot.</p>
        </div>
      </div>
    </BevelPanel>

    <section v-else class="project-catalog" aria-label="Каталог проектов">
      <article v-for="item in projects" :key="item.project.id" class="project-card">
        <div class="project-card__index"><ChromeIcon name="projects" size="md" /></div>
        <div class="project-card__body">
          <div class="project-card__labels">
            <span>{{ item.project.difficulty }}</span>
            <span>{{ item.project.sourceKind }}</span>
          </div>
          <h2>{{ item.project.title }}</h2>
          <p>{{ item.project.description }}</p>
          <ul class="project-tags" aria-label="Метки проекта">
            <li v-for="tag in [...item.project.topics, ...item.project.technologies, ...item.project.practices]" :key="tag">{{ tag }}</li>
          </ul>
        </div>
        <div class="snapshot-cartridge">
          <span>SNAPSHOT</span>
          <strong>#{{ item.snapshot.ordinal }}</strong>
          <code>{{ item.snapshot.commitSha?.slice(0, 8) || 'ZIP' }}</code>
        </div>
        <RouterLink class="project-card__open" :to="projectLocation(item.project.id)">
          ОТКРЫТЬ <ForwardCue surface="chip" size="sm" />
        </RouterLink>
      </article>
      <SignalButton
        v-if="catalog.hasNextPage.value"
        :label="catalog.isFetchingNextPage.value ? 'Загружаем…' : 'Показать ещё'"
        kind="utility"
        :disabled="catalog.isFetchingNextPage.value"
        @click="catalog.fetchNextPage()"
      />
    </section>
  </div>
</template>
