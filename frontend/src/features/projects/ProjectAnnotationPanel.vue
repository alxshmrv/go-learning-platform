<script setup lang="ts">
import { computed, ref, watch } from 'vue'

import PanelHeader from '@/shared/ui/PanelHeader.vue'
import SignalButton from '@/shared/ui/SignalButton.vue'

import {
  projectErrorMessage,
  type ProjectAnnotationKind,
  type ProjectDetail,
  useCreateProjectAnnotation,
  useDeleteProjectAnnotation,
} from './api'

const props = defineProps<{ detail: ProjectDetail }>()
const kind = ref<ProjectAnnotationKind>('project')
const path = ref('')
const lineStart = ref(1)
const lineEnd = ref(1)
const body = ref('')
const createAnnotation = useCreateProjectAnnotation()
const deleteAnnotation = useDeleteProjectAnnotation()
const files = computed(() => props.detail.files.filter((file) => file.viewable))
const bodyLength = computed(() => Array.from(body.value).length)
const errorMessage = computed(() =>
  projectErrorMessage(
    createAnnotation.error.value || deleteAnnotation.error.value,
    'Не удалось обновить author annotations.',
  ),
)

watch(files, (available) => {
  if (!available.some((file) => file.path === path.value)) path.value = available[0]?.path || ''
}, { immediate: true })

function submit() {
  const input = {
    kind: kind.value,
    body: body.value,
    ...(kind.value === 'project' ? {} : {
      snapshotId: props.detail.snapshot.id,
      path: path.value,
    }),
    ...(kind.value === 'line' ? { lineStart: lineStart.value, lineEnd: lineEnd.value } : {}),
  }
  createAnnotation.mutate(
    { projectId: props.detail.project.id, input },
    { onSuccess: () => { body.value = '' } },
  )
}
</script>

<template>
  <section class="project-annotation-console" aria-label="Управление пояснениями">
    <PanelHeader label="Annotation console" icon="admin" :meta="`SNAPSHOT #${detail.snapshot.ordinal}`" />
    <form @submit.prevent="submit">
      <label>
        <span>TARGET</span>
        <select v-model="kind">
          <option value="project">Project</option>
          <option value="file">File</option>
          <option value="line">Line range</option>
        </select>
      </label>
      <label v-if="kind !== 'project'">
        <span>FILE</span>
        <select v-model="path" required>
          <option v-for="file in files" :key="file.path" :value="file.path">{{ file.path }}</option>
        </select>
      </label>
      <template v-if="kind === 'line'">
        <label><span>LINE START</span><input v-model.number="lineStart" type="number" min="1" required /></label>
        <label><span>LINE END</span><input v-model.number="lineEnd" type="number" :min="lineStart" required /></label>
      </template>
      <label class="project-annotation-console__body">
        <span>PLAIN TEXT</span>
        <textarea v-model="body" rows="3" maxlength="4000" required></textarea>
        <small>{{ bodyLength }}/4000</small>
      </label>
      <SignalButton
        type="submit"
        :label="createAnnotation.isPending.value ? 'Сохраняем…' : 'Добавить пояснение'"
        :disabled="!body.trim() || bodyLength > 4000 || (kind !== 'project' && !path) || createAnnotation.isPending.value"
      />
    </form>
    <div v-if="createAnnotation.isError.value || deleteAnnotation.isError.value" class="content-state content-state--error" role="alert">
      {{ errorMessage }}
    </div>
    <ol v-if="detail.annotations.length" class="project-annotation-admin-list">
      <li v-for="annotation in detail.annotations" :key="annotation.id">
        <span>{{ annotation.kind }}<template v-if="annotation.path"> / {{ annotation.path }}</template></span>
        <p>{{ annotation.body }}</p>
        <button
          type="button"
          :disabled="deleteAnnotation.isPending.value"
          @click="deleteAnnotation.mutate({ projectId: detail.project.id, annotationId: annotation.id })"
        >УДАЛИТЬ</button>
      </li>
    </ol>
  </section>
</template>
