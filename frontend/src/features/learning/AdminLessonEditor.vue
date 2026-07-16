<script setup lang="ts">
import { computed, reactive, ref, toRef, watch } from 'vue'

import BevelPanel from '@/shared/ui/BevelPanel.vue'
import PanelHeader from '@/shared/ui/PanelHeader.vue'
import SignalButton from '@/shared/ui/SignalButton.vue'

import {
  type CalloutTone,
  type LessonBlockInput,
  type LessonBlockKind,
  type LessonDocument,
  isLessonRevisionConflict,
  learningErrorMessage,
  useLessonDraft,
  usePreviewLesson,
  usePublishLesson,
  useUpdateLessonDraft,
} from './api'
import LessonBlocks from './LessonBlocks.vue'

const props = defineProps<{ lessonId: string }>()
const lessonId = toRef(props, 'lessonId')
const draftQuery = useLessonDraft(lessonId)
const updateDraft = useUpdateLessonDraft(lessonId)
const previewLesson = usePreviewLesson(lessonId)
const publishLesson = usePublishLesson(lessonId)

const form = reactive({ title: '', summary: '', blocks: [] as LessonBlockInput[] })
const baseRevision = ref(0)
const dirty = ref(false)
const feedback = ref('')
const operationError = ref('')
const revisionConflict = ref(false)
const reloadingLatest = ref(false)

const pending = computed(
  () =>
    updateDraft.isPending.value ||
    previewLesson.isPending.value ||
    publishLesson.isPending.value ||
    reloadingLatest.value,
)
const draftError = computed(() =>
  learningErrorMessage(
    draftQuery.error.value,
    'Не удалось загрузить рабочую копию урока. Повторите попытку.',
  ),
)
const previewDocument = computed(() => {
  if (!draftQuery.data.value || draftQuery.data.value.status !== 'preview') return undefined
  return draftQuery.data.value
})

watch(
  () => draftQuery.data.value,
  (draft) => {
    if (draft && !dirty.value) applyServerDraft(draft)
  },
  { immediate: true },
)

function applyServerDraft(draft: LessonDocument) {
  form.title = draft.title
  form.summary = draft.summary
  form.blocks = draft.blocks.map(({ kind, title, body, language, calloutTone }) => ({
    kind,
    title,
    body,
    language,
    calloutTone,
  }))
  baseRevision.value = draft.revision || 0
  dirty.value = false
}

function markDirty() {
  dirty.value = true
  feedback.value = ''
}

function beginOperation() {
  updateDraft.reset()
  previewLesson.reset()
  publishLesson.reset()
  operationError.value = ''
  revisionConflict.value = false
  feedback.value = ''
}

function captureOperationError(error: unknown, fallback: string) {
  operationError.value = learningErrorMessage(error, fallback)
  revisionConflict.value = isLessonRevisionConflict(error)
}

function addBlock(kind: LessonBlockKind) {
  const block: LessonBlockInput = { kind, body: '' }
  if (kind === 'code') block.language = 'go'
  if (kind === 'callout') block.calloutTone = 'info'
  form.blocks.push(block)
  markDirty()
}

function removeBlock(index: number) {
  form.blocks.splice(index, 1)
  markDirty()
}

function changeBlockKind(index: number) {
  const block = form.blocks[index]
  if (!block) return

  if (block.kind === 'markdown') block.title = undefined
  block.language = block.kind === 'code' ? block.language || 'go' : undefined
  block.calloutTone = block.kind === 'callout' ? block.calloutTone || 'info' : undefined
  markDirty()
}

async function save() {
	beginOperation()
  try {
    const updated = await updateDraft.mutateAsync({
      expectedRevision: baseRevision.value,
      title: form.title,
      summary: form.summary,
      blocks: form.blocks,
    })
    applyServerDraft(updated)
    feedback.value = 'Черновик сохранён.'
	} catch (error) {
		captureOperationError(error, 'Не удалось сохранить черновик. Повторите попытку.')
  }
}

async function preview() {
	beginOperation()
  try {
    const previewed = await previewLesson.mutateAsync(baseRevision.value)
    applyServerDraft(previewed)
    feedback.value = 'Preview готов. Проверьте его перед публикацией.'
	} catch (error) {
		captureOperationError(error, 'Не удалось подготовить preview. Повторите попытку.')
  }
}

async function publish() {
	beginOperation()
  try {
    const result = await publishLesson.mutateAsync(baseRevision.value)
    applyServerDraft(result.workingDraft)
    feedback.value = `Опубликована версия ${result.publishedLesson.versionNumber}.`
	} catch (error) {
		captureOperationError(error, 'Не удалось опубликовать урок. Повторите попытку.')
  }
}

async function reloadLatest() {
	feedback.value = ''
	operationError.value = ''
	reloadingLatest.value = true
	try {
		const result = await draftQuery.refetch()
		if (result.data) {
			applyServerDraft(result.data)
			revisionConflict.value = false
			return
		}
		captureOperationError(
			result.error,
			'Не удалось загрузить актуальную версию. Повторите попытку.',
		)
	} finally {
		reloadingLatest.value = false
	}
}

function toneOptions(): Array<{ value: CalloutTone; label: string }> {
  return [
    { value: 'info', label: 'Информация' },
    { value: 'warning', label: 'Предупреждение' },
    { value: 'important', label: 'Важно' },
  ]
}
</script>

<template>
  <BevelPanel tone="light">
    <PanelHeader
      label="Редактор урока"
      icon="course"
      :meta="draftQuery.data.value ? `${draftQuery.data.value.status} / rev ${baseRevision}` : 'loading'"
    />

    <div v-if="draftQuery.isPending.value" class="content-state" role="status">
      Загружаем working copy…
    </div>
    <div v-else-if="draftQuery.isError.value" class="content-state content-state--error" role="alert">
			<p>{{ draftError }}</p>
      <SignalButton label="Повторить" kind="utility" @click="draftQuery.refetch()" />
    </div>

    <form v-else class="admin-editor" @submit.prevent="save">
      <div class="version-cartridge" :data-status="draftQuery.data.value?.status">
        <span>WORKING COPY</span>
        <strong>{{ draftQuery.data.value?.status.toUpperCase() }}</strong>
        <small>REV {{ baseRevision }}</small>
      </div>

      <div class="admin-editor__metadata">
        <label>
          <span>Название урока</span>
          <input v-model="form.title" type="text" maxlength="200" required @input="markDirty" />
        </label>
        <label>
          <span>Краткое описание</span>
          <textarea v-model="form.summary" maxlength="500" rows="2" @input="markDirty"></textarea>
        </label>
      </div>

      <div class="admin-block-list">
        <article v-for="(block, index) in form.blocks" :key="index" class="admin-block-card">
          <header>
            <span>BLOCK {{ String(index + 1).padStart(2, '0') }}</span>
            <select v-model="block.kind" aria-label="Тип блока" @change="changeBlockKind(index)">
              <option value="markdown">Markdown</option>
              <option value="code">Code</option>
              <option value="callout">Callout</option>
              <option value="csharp_comparison">C# comparison</option>
            </select>
            <button type="button" aria-label="Удалить блок" @click="removeBlock(index)">УДАЛИТЬ</button>
          </header>
          <label v-if="block.kind !== 'markdown'">
            <span>Заголовок</span>
            <input v-model="block.title" type="text" maxlength="160" @input="markDirty" />
          </label>
          <label v-if="block.kind === 'code'">
            <span>Язык</span>
            <input v-model="block.language" type="text" maxlength="32" @input="markDirty" />
          </label>
          <label v-if="block.kind === 'callout'">
            <span>Тон</span>
            <select v-model="block.calloutTone" @change="markDirty">
              <option v-for="tone in toneOptions()" :key="tone.value" :value="tone.value">
                {{ tone.label }}
              </option>
            </select>
          </label>
          <label>
            <span>{{ block.kind === 'code' ? 'Код' : 'Содержимое' }}</span>
            <textarea v-model="block.body" rows="6" required @input="markDirty"></textarea>
          </label>
        </article>
      </div>

      <div class="admin-block-tools" aria-label="Добавить блок">
        <span>ДОБАВИТЬ:</span>
        <button type="button" @click="addBlock('markdown')">Markdown</button>
        <button type="button" @click="addBlock('code')">Code</button>
        <button type="button" @click="addBlock('callout')">Callout</button>
        <button type="button" @click="addBlock('csharp_comparison')">C# comparison</button>
      </div>

			<div v-if="operationError" class="form-feedback form-feedback--error" role="alert">
				<p>{{ operationError }}</p>
				<SignalButton
					v-if="revisionConflict"
					label="Загрузить актуальную версию"
					kind="utility"
					type="button"
					:disabled="reloadingLatest"
					@click="reloadLatest"
				/>
			</div>
      <p v-else-if="feedback" class="form-feedback" role="status">{{ feedback }}</p>

      <div class="admin-editor__actions">
        <span>{{ dirty ? 'Есть несохранённые изменения' : 'Working copy синхронизирована' }}</span>
				<SignalButton
					label="Сохранить draft"
					kind="utility"
					type="submit"
					:disabled="pending || !dirty || revisionConflict"
				/>
        <SignalButton
          label="Открыть preview"
          kind="dark"
          type="button"
          :disabled="pending || dirty || draftQuery.data.value?.status !== 'draft'"
          @click="preview"
        />
        <SignalButton
          label="Опубликовать"
          type="button"
          :disabled="pending || dirty || draftQuery.data.value?.status !== 'preview'"
          @click="publish"
        />
      </div>
    </form>
  </BevelPanel>

  <BevelPanel v-if="previewDocument" tone="inset">
    <PanelHeader label="Preview" icon="theory" :meta="`rev ${previewDocument.revision}`" />
    <div class="admin-preview">
      <h2>{{ previewDocument.title }}</h2>
      <p>{{ previewDocument.summary }}</p>
      <LessonBlocks :blocks="previewDocument.blocks" :auto-expand-c-sharp="true" />
    </div>
  </BevelPanel>
</template>
