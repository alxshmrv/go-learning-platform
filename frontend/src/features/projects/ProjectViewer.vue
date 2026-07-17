<script setup lang="ts">
import { computed, defineAsyncComponent, ref, watch } from 'vue'
import { RouterLink } from 'vue-router'

import { projectSnapshotLocation } from '@/app/navigation'
import BevelPanel from '@/shared/ui/BevelPanel.vue'
import ChromeIcon from '@/shared/ui/ChromeIcon.vue'
import PanelHeader from '@/shared/ui/PanelHeader.vue'
import SignalButton from '@/shared/ui/SignalButton.vue'

import { type ProjectDetail, type ProjectFile, projectErrorMessage, useProjectFile } from './api'
import { loadProjectCodeViewer } from './loadProjectMonaco'
import { projectTreeRows } from './tree'

const props = defineProps<{ detail: ProjectDetail }>()
const ProjectCodeViewer = defineAsyncComponent(loadProjectCodeViewer)
const activePath = ref('')
const openPaths = ref<string[]>([])
const rows = computed(() => projectTreeRows(props.detail.files))
const activeFile = computed(() => props.detail.files.find((file) => file.path === activePath.value))
const fileQuery = useProjectFile(
  () => props.detail.project.id,
  () => props.detail.snapshot.id,
  activePath,
  () => Boolean(activeFile.value?.viewable),
)
const projectAnnotations = computed(() =>
  props.detail.annotations.filter((annotation) => annotation.kind === 'project'),
)
const activeAnnotations = computed(() =>
  props.detail.annotations.filter((annotation) =>
    annotation.snapshotId === props.detail.snapshot.id && annotation.path === activePath.value,
  ),
)
const fileError = computed(() =>
  projectErrorMessage(fileQuery.error.value, 'Не удалось открыть файл snapshot.'),
)

watch(
  () => props.detail.snapshot.id,
  () => {
    activePath.value = ''
    openPaths.value = []
  },
)

function openFile(file: ProjectFile | undefined) {
  if (!file) return
  if (!openPaths.value.includes(file.path)) openPaths.value.push(file.path)
  activePath.value = file.path
}
</script>

<template>
  <div class="project-viewer">
    <BevelPanel tone="light" class="project-overview">
      <PanelHeader label="Project readout" icon="projects" :meta="`${detail.files.length} files`" />
      <div class="project-overview__body">
        <div>
          <p>{{ detail.project.description }}</p>
          <ul class="project-tags" aria-label="Метки проекта">
            <li v-for="tag in [...detail.project.topics, ...detail.project.technologies, ...detail.project.practices]" :key="tag">{{ tag }}</li>
          </ul>
          <a v-if="detail.project.sourceUrl" :href="detail.project.sourceUrl" target="_blank" rel="noopener noreferrer">
            Исходный GitHub repository
          </a>
        </div>
        <div class="snapshot-cartridge snapshot-cartridge--large">
          <span>IMMUTABLE SNAPSHOT</span>
          <strong>#{{ detail.snapshot.ordinal }}</strong>
          <code>{{ detail.snapshot.commitSha || 'ADMIN ZIP' }}</code>
        </div>
      </div>
      <nav v-if="detail.snapshots.length > 1" class="snapshot-history" aria-label="История снимков">
        <RouterLink
          v-for="snapshot in detail.snapshots"
          :key="snapshot.id"
          :to="projectSnapshotLocation(detail.project.id, snapshot.id)"
          :aria-current="snapshot.id === detail.snapshot.id ? 'page' : undefined"
        >
          SNAPSHOT #{{ snapshot.ordinal }} / {{ snapshot.commitSha?.slice(0, 8) || 'ZIP' }}
        </RouterLink>
      </nav>
    </BevelPanel>

    <div class="project-reader-grid">
      <BevelPanel tone="inset" class="project-tree-panel">
        <PanelHeader label="File tree" icon="course" />
        <ul class="project-file-tree" role="tree" aria-label="Дерево файлов">
          <li
            v-for="row in rows"
            :key="row.key"
            role="treeitem"
            :aria-level="row.depth"
            :aria-expanded="row.kind === 'directory' ? true : undefined"
            :style="{ '--tree-depth': row.depth - 1 }"
          >
            <span v-if="row.kind === 'directory'" class="project-file-tree__directory">
              <ChromeIcon name="projects" size="xs" /> {{ row.name }}
            </span>
            <button
              v-else
              type="button"
              :aria-current="activePath === row.path ? 'true' : undefined"
              @click="openFile(row.file)"
            >
              <ChromeIcon name="practice" size="xs" />
              <span>{{ row.name }}</span>
              <small v-if="!row.file?.viewable">BINARY/LARGE</small>
            </button>
          </li>
        </ul>
      </BevelPanel>

      <BevelPanel tone="carbon" class="project-source-panel">
        <PanelHeader label="Read-only source tabs" icon="practice" :meta="activePath || 'SELECT FILE'" />
        <div v-if="openPaths.length" class="project-source-tabs" role="tablist" aria-label="Открытые файлы">
          <button
            v-for="path in openPaths"
            :key="path"
            type="button"
            role="tab"
            :aria-selected="activePath === path"
            @click="activePath = path"
          >{{ path }}</button>
        </div>
        <div v-if="!activeFile" class="project-source-state">Выберите файл в дереве.</div>
        <div v-else-if="!activeFile.viewable" class="project-source-state" role="status">
          Файл сохранён в immutable snapshot, но не возвращается browser как text.
        </div>
        <div v-else-if="fileQuery.isPending.value" class="project-source-state" role="status">Загружаем text blob…</div>
        <div v-else-if="fileQuery.isError.value" class="project-source-state project-source-state--error" role="alert">
          <p>{{ fileError }}</p>
          <SignalButton label="Повторить" kind="utility" @click="fileQuery.refetch()" />
        </div>
        <div v-else-if="fileQuery.data.value" class="project-code-pane" role="tabpanel">
          <ProjectCodeViewer
            :key="`${detail.snapshot.id}:${fileQuery.data.value.path}`"
            :content="fileQuery.data.value.content"
            :path="fileQuery.data.value.path"
            :language="fileQuery.data.value.language"
            :snapshot-id="detail.snapshot.id"
          />
        </div>
      </BevelPanel>

      <BevelPanel tone="light" class="project-annotations-panel">
        <PanelHeader label="Author annotations" icon="info" :meta="`${detail.annotations.length} notes`" />
        <div v-if="projectAnnotations.length" class="project-annotation-group">
          <h3>PROJECT</h3>
          <article v-for="annotation in projectAnnotations" :key="annotation.id">
            <p>{{ annotation.body }}</p>
          </article>
        </div>
        <div v-if="activeAnnotations.length" class="project-annotation-group">
          <h3>{{ activePath }}</h3>
          <article v-for="annotation in activeAnnotations" :key="annotation.id">
            <strong v-if="annotation.kind === 'line'">LINES {{ annotation.lineStart }}–{{ annotation.lineEnd }}</strong>
            <strong v-else>FILE</strong>
            <p>{{ annotation.body }}</p>
          </article>
        </div>
        <p v-if="projectAnnotations.length === 0 && activeAnnotations.length === 0" class="project-annotation-empty">
          Для проекта или выбранного файла пояснений пока нет.
        </p>
      </BevelPanel>
    </div>

    <BevelPanel tone="light" class="project-readme">
      <PanelHeader label="README" icon="theory" :meta="detail.readmeHtml ? 'SAFE MARKDOWN' : 'NOT FOUND'" />
      <div v-if="detail.readmeHtml" class="markdown-body" v-html="detail.readmeHtml"></div>
      <p v-else class="content-state">В корне snapshot нет viewable README.md.</p>
    </BevelPanel>
  </div>
</template>
