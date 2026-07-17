<script setup lang="ts">
import { computed, reactive, ref } from 'vue'
import { RouterLink } from 'vue-router'

import { projectLocation, routeLocation } from '@/app/navigation'
import gopherAdmin from '@/assets/brand/gopher-admin.png'
import {
  projectErrorMessage,
  splitProjectTags,
  type ProjectDifficulty,
  type ProjectFilters,
  type ProjectMetadataInput,
  type ProjectSourceKind,
  useImportGitHubProject,
  useImportZIPProject,
  useProjectCatalog,
  useRefreshProject,
} from '@/features/projects/api'
import BevelPanel from '@/shared/ui/BevelPanel.vue'
import ForwardCue from '@/shared/ui/ForwardCue.vue'
import PageTitlePlate from '@/shared/ui/PageTitlePlate.vue'
import PanelHeader from '@/shared/ui/PanelHeader.vue'
import SignalButton from '@/shared/ui/SignalButton.vue'
import SignalLink from '@/shared/ui/SignalLink.vue'

const sourceKind = ref<ProjectSourceKind>('zip')
const sourceURL = ref('')
const archive = ref<File>()
const form = reactive({
  title: '',
  description: '',
  difficulty: 'beginner' as ProjectDifficulty,
  topics: 'Go',
  technologies: '',
  practices: '',
})
const emptyFilters: ProjectFilters = { query: '', difficulty: '', topic: '', technology: '', practice: '' }
const catalog = useProjectCatalog(emptyFilters)
const projects = computed(() => catalog.data.value?.pages.flatMap((page) => page.projects) || [])
const importGitHub = useImportGitHubProject()
const importZIP = useImportZIPProject()
const refresh = useRefreshProject()
const lastImported = computed(() => importGitHub.data.value || importZIP.data.value)
const mutationError = computed(() => importGitHub.error.value || importZIP.error.value || refresh.error.value)
const errorMessage = computed(() =>
  projectErrorMessage(mutationError.value, 'Не удалось импортировать project snapshot.'),
)
const pending = computed(() => importGitHub.isPending.value || importZIP.isPending.value)

function metadata(): ProjectMetadataInput {
  return {
    title: form.title,
    description: form.description,
    difficulty: form.difficulty,
    topics: splitProjectTags(form.topics),
    technologies: splitProjectTags(form.technologies),
    practices: splitProjectTags(form.practices),
  }
}

function submit() {
  if (sourceKind.value === 'github') {
    importGitHub.mutate({ ...metadata(), sourceUrl: sourceURL.value })
    return
  }
  if (archive.value) importZIP.mutate({ metadata: metadata(), archive: archive.value })
}

function selectArchive(event: Event) {
  archive.value = (event.target as HTMLInputElement).files?.[0]
}
</script>

<template>
  <div class="content-page">
    <PageTitlePlate
      eyebrow="ADMIN // PROJECT IMPORT"
      title="Project Library"
      description="Bounded public GitHub и ZIP import. Успех создаёт immutable snapshot без execution path."
      :mascot-src="gopherAdmin"
      mascot-placement="admin"
      tone="carbon"
    >
      <template #aside><span class="admin-badge">ADMIN</span></template>
    </PageTitlePlate>

    <div class="project-page-actions"><SignalLink label="К админке" :to="routeLocation('admin')" /></div>

    <BevelPanel tone="light">
      <PanelHeader label="Import cartridge" icon="projects" meta="10 MiB ZIP / 32 MiB expanded" />
      <form class="project-import-form" @submit.prevent="submit">
        <label><span>SOURCE</span><select v-model="sourceKind"><option value="zip">Admin ZIP</option><option value="github">Public GitHub</option></select></label>
        <label class="project-import-form__title"><span>TITLE</span><input v-model="form.title" type="text" maxlength="120" required /></label>
        <label class="project-import-form__description"><span>DESCRIPTION</span><textarea v-model="form.description" rows="3" maxlength="2000" required></textarea></label>
        <label><span>DIFFICULTY</span><select v-model="form.difficulty"><option value="beginner">Начальный</option><option value="intermediate">Средний</option><option value="advanced">Продвинутый</option></select></label>
        <label><span>TOPICS</span><input v-model="form.topics" type="text" placeholder="Go, HTTP" required /></label>
        <label><span>TECHNOLOGIES</span><input v-model="form.technologies" type="text" placeholder="PostgreSQL, Docker" /></label>
        <label><span>PRACTICES</span><input v-model="form.practices" type="text" placeholder="Testing, Graceful shutdown" /></label>
        <label v-if="sourceKind === 'github'" class="project-import-form__source"><span>PUBLIC GITHUB URL</span><input v-model="sourceURL" type="url" placeholder="https://github.com/owner/repository" required /></label>
        <label v-else class="project-import-form__source"><span>ZIP ARCHIVE</span><input type="file" accept=".zip,application/zip" required @change="selectArchive" /></label>
        <SignalButton
          type="submit"
          :label="pending ? 'Импортируем…' : 'Создать snapshot'"
          :disabled="pending || !form.title.trim() || !form.description.trim() || !splitProjectTags(form.topics).length || (sourceKind === 'github' ? !sourceURL.trim() : !archive)"
        />
      </form>
      <div v-if="mutationError" class="content-state content-state--error" role="alert">{{ errorMessage }}</div>
      <div v-if="lastImported" class="project-import-success" role="status">
        <strong>SNAPSHOT #{{ lastImported.snapshot.ordinal }} СОХРАНЁН</strong>
        <RouterLink :to="projectLocation(lastImported.project.id)">Открыть viewer <ForwardCue surface="chip" size="sm" /></RouterLink>
      </div>
    </BevelPanel>

    <BevelPanel tone="inset">
      <PanelHeader label="Imported projects" icon="projects" :meta="`${projects.length} loaded`" />
      <div v-if="catalog.isPending.value" class="content-state" role="status">Загружаем catalog…</div>
      <div v-else-if="catalog.isError.value" class="content-state content-state--error" role="alert">Не удалось загрузить catalog.</div>
      <p v-else-if="projects.length === 0" class="content-state">Импортированных проектов пока нет.</p>
      <ul v-else class="admin-project-list">
        <li v-for="item in projects" :key="item.project.id">
          <div><strong>{{ item.project.title }}</strong><small>{{ item.project.sourceKind }} / snapshot #{{ item.snapshot.ordinal }} / {{ item.snapshot.commitSha?.slice(0, 8) || 'ZIP' }}</small></div>
          <RouterLink :to="projectLocation(item.project.id)">VIEW / ANNOTATE</RouterLink>
          <button
            v-if="item.project.sourceKind === 'github'"
            type="button"
            :disabled="refresh.isPending.value"
            @click="refresh.mutate(item.project.id)"
          >REFRESH</button>
        </li>
      </ul>
    </BevelPanel>
  </div>
</template>
