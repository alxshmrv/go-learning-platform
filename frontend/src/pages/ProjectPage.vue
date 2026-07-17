<script setup lang="ts">
import { computed } from 'vue'
import { useRoute } from 'vue-router'

import { useAuth } from '@/app/auth'
import { routeLocation } from '@/app/navigation'
import gopherProjects from '@/assets/brand/gopher-projects.png'
import CommentsPanel from '@/features/community/CommentsPanel.vue'
import ProjectAnnotationPanel from '@/features/projects/ProjectAnnotationPanel.vue'
import ProjectViewer from '@/features/projects/ProjectViewer.vue'
import { projectErrorMessage, useProject, useRefreshProject } from '@/features/projects/api'
import BevelPanel from '@/shared/ui/BevelPanel.vue'
import PageTitlePlate from '@/shared/ui/PageTitlePlate.vue'
import PanelHeader from '@/shared/ui/PanelHeader.vue'
import SignalButton from '@/shared/ui/SignalButton.vue'
import SignalLink from '@/shared/ui/SignalLink.vue'

const route = useRoute()
const auth = useAuth()
const projectId = computed(() => String(route.params.projectId || ''))
const snapshotId = computed(() => String(route.params.snapshotId || ''))
const project = useProject(projectId, snapshotId)
const refresh = useRefreshProject()
const errorMessage = computed(() =>
  projectErrorMessage(project.error.value || refresh.error.value, 'Не удалось открыть project snapshot.'),
)
</script>

<template>
  <div class="content-page">
    <PageTitlePlate
      eyebrow="PROJECT VIEWER // READ ONLY"
      :title="project.data.value?.project.title || 'Снимок проекта'"
      description="README, tree, source tabs и author annotations. Выполнение отсутствует по архитектуре."
      :mascot-src="gopherProjects"
      mascot-placement="projects"
      tone="ice"
    >
      <template #aside>
        <span v-if="project.data.value" class="admin-badge">
          #{{ project.data.value.snapshot.ordinal }}
        </span>
      </template>
    </PageTitlePlate>

    <div class="project-page-actions">
      <SignalLink label="К каталогу" :to="routeLocation('projects')" />
      <SignalButton
        v-if="auth.hasRole('admin') && project.data.value?.project.sourceKind === 'github' && !snapshotId"
        :label="refresh.isPending.value ? 'Обновляем…' : 'Новый snapshot'"
        kind="utility"
        :disabled="refresh.isPending.value"
        @click="refresh.mutate(projectId)"
      />
    </div>

    <div v-if="project.isPending.value" class="content-state" role="status">Загружаем immutable snapshot…</div>
    <BevelPanel v-else-if="project.isError.value" tone="light">
      <PanelHeader label="Snapshot недоступен" icon="error" />
      <div class="content-state content-state--error" role="alert">
        <p>{{ errorMessage }}</p>
        <SignalButton label="Повторить" kind="utility" @click="project.refetch()" />
      </div>
    </BevelPanel>
    <template v-else-if="project.data.value">
      <div v-if="refresh.isError.value" class="content-state content-state--error" role="alert">{{ errorMessage }}</div>
      <ProjectViewer :detail="project.data.value" />
      <BevelPanel v-if="auth.hasRole('admin')" tone="inset">
        <ProjectAnnotationPanel :detail="project.data.value" />
      </BevelPanel>
      <BevelPanel tone="light">
        <CommentsPanel target-type="project" :target-id="project.data.value.project.id" />
      </BevelPanel>
    </template>
  </div>
</template>
