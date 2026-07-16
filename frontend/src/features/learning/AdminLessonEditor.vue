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
  type PracticeTaskDraft,
  isLessonRevisionConflict,
  learningErrorMessage,
  useLessonDraft,
  usePreviewMarkdown,
  usePreviewLesson,
  usePublishLesson,
  useUpdateLessonDraft,
  useUploadContentImage,
} from './api'
import LessonBlocks from './LessonBlocks.vue'

const props = defineProps<{ lessonId: string }>()
const lessonId = toRef(props, 'lessonId')
const draftQuery = useLessonDraft(lessonId)
const updateDraft = useUpdateLessonDraft(lessonId)
const previewLesson = usePreviewLesson(lessonId)
const publishLesson = usePublishLesson(lessonId)
const previewMarkdown = usePreviewMarkdown()
const uploadContentImage = useUploadContentImage()

const form = reactive({ title: '', summary: '', blocks: [] as LessonBlockInput[] })
const baseRevision = ref(0)
const loadedLessonId = ref('')
const dirty = ref(false)
const feedback = ref('')
const operationError = ref('')
const revisionConflict = ref(false)
const reloadingLatest = ref(false)
const markdownPreviews = reactive<Record<number, string>>({})
const previewingBlock = ref(-1)
const uploadingBlock = ref(-1)

const pending = computed(
  () =>
    updateDraft.isPending.value ||
    previewLesson.isPending.value ||
    publishLesson.isPending.value ||
    previewMarkdown.isPending.value ||
    uploadContentImage.isPending.value ||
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
    if (draft && (!dirty.value || loadedLessonId.value !== draft.lessonId)) applyServerDraft(draft)
  },
  { immediate: true },
)

function applyServerDraft(draft: LessonDocument) {
  loadedLessonId.value = draft.lessonId
  form.title = draft.title
  form.summary = draft.summary
  form.blocks = draft.blocks.map(({ kind, title, body, language, calloutTone, assetId, imageAlt, videoUrl, taskId, task }) => ({
    kind,
    title,
    body,
    language,
    calloutTone,
    assetId,
    imageAlt,
    videoUrl,
    taskId,
    task: task ? clonePracticeTask(task) : undefined,
  }))
  for (const key of Object.keys(markdownPreviews)) delete markdownPreviews[Number(key)]
  baseRevision.value = draft.revision || 0
  dirty.value = false
}

function clonePracticeTask(task: PracticeTaskDraft): PracticeTaskDraft {
  return {
    id: task.id,
    kind: task.kind,
    title: task.title,
    instructions: task.instructions,
    files: (task.files ?? []).map((file) => ({ ...file })),
    // The admin read contract deliberately omits sealed hidden checks. Restore
    // the editable collection while retaining the preservation marker.
    hiddenChecks: (task.hiddenChecks ?? []).map((check) => ({ ...check })),
    hiddenCheckCount: task.hiddenCheckCount,
    preserveSolutions: task.preserveSolutions,
    preserveHiddenChecks: task.preserveHiddenChecks,
  }
}

function markDirty(blockIndex?: number) {
  dirty.value = true
  feedback.value = ''
  if (blockIndex !== undefined) delete markdownPreviews[blockIndex]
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
  if (kind === 'practice') block.task = defaultPracticeTask('stdout')
  form.blocks.push(block)
  markDirty()
}

function removeBlock(index: number) {
  form.blocks.splice(index, 1)
  markDirty()
}

function moveBlock(index: number, direction: -1 | 1) {
  const target = index + direction
  if (target < 0 || target >= form.blocks.length) return
  const [block] = form.blocks.splice(index, 1)
  if (!block) return
  form.blocks.splice(target, 0, block)
  for (const key of Object.keys(markdownPreviews)) delete markdownPreviews[Number(key)]
  markDirty()
}

function changeBlockKind(index: number) {
  const block = form.blocks[index]
  if (!block) return

  block.language = block.kind === 'code' ? block.language || 'go' : undefined
  block.calloutTone = block.kind === 'callout' ? block.calloutTone || 'info' : undefined
  block.assetId = block.kind === 'image' ? block.assetId : undefined
  block.imageAlt = block.kind === 'image' ? block.imageAlt : undefined
  block.videoUrl = block.kind === 'video' ? block.videoUrl : undefined
  block.task = block.kind === 'practice' ? block.task || defaultPracticeTask('stdout') : undefined
  block.taskId = block.kind === 'practice' ? block.taskId : undefined
  if (block.kind === 'image' || block.kind === 'video' || block.kind === 'practice') block.body = ''
  if (block.kind === 'practice') block.title = undefined
  markDirty(index)
}

function defaultPracticeTask(kind: PracticeTaskDraft['kind']): PracticeTaskDraft {
  return {
    kind,
    title: kind === 'stdout' ? 'Выведите результат' : 'Реализуйте функцию',
    instructions: 'Измените код и отправьте его на проверку.',
    files: [
      {
        path: 'main.go',
        starter: kind === 'stdout' ? 'package main\n\nfunc main() {\n}\n' : 'package task\n',
        solution: kind === 'stdout' ? 'package main\n\nfunc main() {\n}\n' : 'package task\n',
      },
    ],
    hiddenChecks: [
      kind === 'stdout'
        ? { kind: 'stdout', stdin: '', expectedOutput: '', path: '', source: '' }
        : {
            kind: 'go_test',
            stdin: '',
            expectedOutput: '',
            path: 'main_test.go',
            source: 'package task\n\nimport "testing"\n\nfunc TestSolution(t *testing.T) {\n}\n',
          },
    ],
  }
}

function changePracticeKind(index: number) {
  const task = form.blocks[index]?.task
  if (!task) return
  const replacement = defaultPracticeTask(task.kind)
  task.hiddenChecks = replacement.hiddenChecks
  task.preserveHiddenChecks = false
  task.files = task.files.map((file) => ({ ...file, solution: file.starter }))
  task.preserveSolutions = false
  markDirty(index)
}

function addPracticeFile(index: number) {
  const task = form.blocks[index]?.task
  if (!task || task.files.length >= 8) return
  task.files.push({ path: `file${task.files.length + 1}.go`, starter: 'package main\n', solution: 'package main\n' })
  markDirty(index)
}

function removePracticeFile(blockIndex: number, fileIndex: number) {
  const task = form.blocks[blockIndex]?.task
  if (!task || task.files.length <= 1) return
  task.files.splice(fileIndex, 1)
  markDirty(blockIndex)
}

function addPracticeCheck(index: number) {
  const task = form.blocks[index]?.task
  if (!task || task.hiddenChecks.length >= 16) return
  if (task.preserveHiddenChecks) {
    task.hiddenChecks = []
    task.preserveHiddenChecks = false
  }
  const check = defaultPracticeTask(task.kind).hiddenChecks[0]
  if (check) task.hiddenChecks.push({ ...check })
  markDirty(index)
}

function replacePracticeChecks(index: number) {
  const task = form.blocks[index]?.task
  if (!task) return
  task.hiddenChecks = defaultPracticeTask(task.kind).hiddenChecks
  task.preserveHiddenChecks = false
  markDirty(index)
}

function removePracticeCheck(blockIndex: number, checkIndex: number) {
  const task = form.blocks[blockIndex]?.task
  if (!task || task.hiddenChecks.length <= 1) return
  task.hiddenChecks.splice(checkIndex, 1)
  markDirty(blockIndex)
}

function supportsMarkdownPreview(kind: LessonBlockKind) {
  return kind === 'markdown' || kind === 'callout' || kind === 'csharp_comparison' || kind === 'table'
}

async function previewBlock(index: number) {
  const block = form.blocks[index]
  if (!block) return
  previewingBlock.value = index
  operationError.value = ''
  try {
    const result = await previewMarkdown.mutateAsync(block.body)
    markdownPreviews[index] = result.renderedHtml
  } catch (error) {
    captureOperationError(error, 'Не удалось подготовить Markdown preview.')
  } finally {
    previewingBlock.value = -1
  }
}

async function uploadBlockImage(index: number, event: Event) {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  const block = form.blocks[index]
  if (!file || !block) return
  uploadingBlock.value = index
  operationError.value = ''
  try {
    const uploaded = await uploadContentImage.mutateAsync(file)
    block.assetId = uploaded.assetId
    if (!block.imageAlt) block.imageAlt = file.name.replace(/\.[^.]+$/, '')
    markDirty(index)
  } catch (error) {
    captureOperationError(error, 'Не удалось загрузить изображение.')
  } finally {
    uploadingBlock.value = -1
    input.value = ''
  }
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
  <section class="admin-lesson-editor" aria-label="Публикация урока">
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
      <fieldset class="admin-editor__fields" :disabled="pending">
      <div class="version-cartridge" :data-status="draftQuery.data.value?.status">
        <span>WORKING COPY</span>
        <strong>{{ draftQuery.data.value?.status.toUpperCase() }}</strong>
        <small>REV {{ baseRevision }}</small>
      </div>

      <div class="admin-editor__metadata">
        <label>
          <span>Название урока</span>
          <input v-model="form.title" type="text" maxlength="200" required @input="markDirty()" />
        </label>
        <label>
          <span>Краткое описание</span>
          <textarea v-model="form.summary" maxlength="500" rows="2" @input="markDirty()"></textarea>
        </label>
      </div>

      <div class="admin-block-list">
        <article v-for="(block, index) in form.blocks" :key="index" class="admin-block-card" :class="{ 'admin-block-card--practice': block.kind === 'practice' }">
          <header>
            <span>BLOCK {{ String(index + 1).padStart(2, '0') }}</span>
            <select v-model="block.kind" aria-label="Тип блока" @change="changeBlockKind(index)">
              <option value="markdown">Markdown</option>
              <option value="code">Code</option>
              <option value="callout">Callout</option>
              <option value="csharp_comparison">C# comparison</option>
              <option value="table">Table</option>
              <option value="image">Image</option>
              <option value="video">YouTube</option>
              <option value="practice">Practice</option>
            </select>
            <button
              type="button"
              :aria-label="`Переместить блок ${index + 1} выше`"
              :disabled="index === 0"
              @click="moveBlock(index, -1)"
            >
              ВЫШЕ
            </button>
            <button
              type="button"
              :aria-label="`Переместить блок ${index + 1} ниже`"
              :disabled="index === form.blocks.length - 1"
              @click="moveBlock(index, 1)"
            >
              НИЖЕ
            </button>
            <button type="button" aria-label="Удалить блок" @click="removeBlock(index)">УДАЛИТЬ</button>
          </header>
          <label v-if="block.kind !== 'markdown' && block.kind !== 'practice'">
            <span>Заголовок</span>
            <input v-model="block.title" type="text" maxlength="160" @input="markDirty(index)" />
          </label>
          <label v-if="block.kind === 'code'">
            <span>Язык</span>
            <input v-model="block.language" type="text" maxlength="32" @input="markDirty(index)" />
          </label>
          <label v-if="block.kind === 'callout'">
            <span>Тон</span>
            <select v-model="block.calloutTone" @change="markDirty(index)">
              <option v-for="tone in toneOptions()" :key="tone.value" :value="tone.value">
                {{ tone.label }}
              </option>
            </select>
          </label>
          <template v-if="block.kind === 'image'">
            <label>
              <span>Файл изображения</span>
              <input
                type="file"
                accept="image/png,image/jpeg,image/webp"
                :disabled="uploadingBlock === index"
                @change="uploadBlockImage(index, $event)"
              />
            </label>
            <label>
              <span>Alt-текст</span>
              <input v-model="block.imageAlt" type="text" maxlength="300" required @input="markDirty(index)" />
            </label>
            <p class="admin-block-card__asset">
              {{ block.assetId ? `ASSET / ${block.assetId}` : 'Изображение ещё не загружено' }}
            </p>
          </template>
          <label v-if="block.kind === 'video'">
            <span>Безопасная YouTube-ссылка</span>
            <input
              v-model="block.videoUrl"
              type="url"
              placeholder="https://www.youtube.com/watch?v=…"
              required
              @input="markDirty(index)"
            />
          </label>
          <section v-if="block.kind === 'practice' && block.task" class="admin-practice-task">
            <label>
              <span>Тип задания</span>
              <select v-model="block.task.kind" @change="changePracticeKind(index)">
                <option value="stdout">Stdout</option>
                <option value="go_test">Hidden Go tests</option>
              </select>
            </label>
            <label>
              <span>Название задания</span>
              <input v-model="block.task.title" type="text" maxlength="200" required @input="markDirty(index)" />
            </label>
            <label>
              <span>Инструкция</span>
              <textarea v-model="block.task.instructions" rows="3" required @input="markDirty(index)"></textarea>
            </label>

            <div class="admin-practice-task__group">
              <header><strong>ФАЙЛЫ СТУДЕНТА</strong><button type="button" @click="addPracticeFile(index)">ДОБАВИТЬ ФАЙЛ</button></header>
              <article v-for="(file, fileIndex) in block.task.files" :key="fileIndex">
                <label><span>Путь</span><input v-model="file.path" required @input="markDirty(index)" /></label>
                <label><span>Starter</span><textarea v-model="file.starter" rows="5" @input="markDirty(index)"></textarea></label>
                <label>
                  <span>Solution (write-only)</span>
                  <textarea
                    v-model="file.solution"
                    rows="5"
                    :placeholder="file.solutionConfigured ? 'Решение уже настроено. Оставьте пустым, чтобы сохранить его.' : 'Введите эталонное решение.'"
                    @input="markDirty(index)"
                  ></textarea>
                </label>
                <button type="button" :disabled="block.task.files.length <= 1" @click="removePracticeFile(index, fileIndex)">УДАЛИТЬ ФАЙЛ</button>
              </article>
            </div>

            <div class="admin-practice-task__group">
              <header><strong>СКРЫТЫЕ ПРОВЕРКИ</strong><button type="button" @click="addPracticeCheck(index)">ДОБАВИТЬ ПРОВЕРКУ</button></header>
              <div v-if="block.task.preserveHiddenChecks" class="admin-practice-task__sealed">
                <span>Настроено скрытых проверок: {{ block.task.hiddenCheckCount || 0 }}. Их содержимое не возвращается в браузер.</span>
                <button type="button" @click="replacePracticeChecks(index)">ЗАМЕНИТЬ ПРОВЕРКИ</button>
              </div>
              <template v-else>
              <article v-for="(check, checkIndex) in block.task.hiddenChecks" :key="checkIndex">
                <template v-if="block.task.kind === 'stdout'">
                  <label><span>Stdin</span><textarea v-model="check.stdin" rows="2" @input="markDirty(index)"></textarea></label>
                  <label><span>Ожидаемый stdout</span><textarea v-model="check.expectedOutput" rows="2" @input="markDirty(index)"></textarea></label>
                </template>
                <template v-else>
                  <label><span>Имя _test.go</span><input v-model="check.path" required @input="markDirty(index)" /></label>
                  <label><span>Скрытый test source</span><textarea v-model="check.source" rows="7" required @input="markDirty(index)"></textarea></label>
                </template>
                <button type="button" :disabled="block.task.hiddenChecks.length <= 1" @click="removePracticeCheck(index, checkIndex)">УДАЛИТЬ ПРОВЕРКУ</button>
              </article>
              </template>
            </div>
          </section>
          <label v-if="block.kind !== 'image' && block.kind !== 'video' && block.kind !== 'practice'">
            <span>{{ block.kind === 'code' ? 'Код' : block.kind === 'table' ? 'Таблица (Markdown)' : 'Содержимое' }}</span>
            <textarea v-model="block.body" rows="6" required @input="markDirty(index)"></textarea>
          </label>
          <div v-if="supportsMarkdownPreview(block.kind)" class="admin-markdown-preview">
            <button type="button" :disabled="previewingBlock === index" @click="previewBlock(index)">
              {{ previewingBlock === index ? 'ГОТОВИМ PREVIEW…' : 'ОБНОВИТЬ MARKDOWN PREVIEW' }}
            </button>
            <div
              v-if="markdownPreviews[index]"
              class="lesson-markdown"
              v-html="markdownPreviews[index]"
            ></div>
          </div>
        </article>
      </div>

      <div class="admin-block-tools" role="group" aria-label="Добавить блок">
        <span>ДОБАВИТЬ:</span>
        <button type="button" @click="addBlock('markdown')">Markdown</button>
        <button type="button" @click="addBlock('code')">Code</button>
        <button type="button" @click="addBlock('callout')">Callout</button>
        <button type="button" @click="addBlock('csharp_comparison')">C# comparison</button>
        <button type="button" @click="addBlock('table')">Table</button>
        <button type="button" @click="addBlock('image')">Image</button>
        <button type="button" @click="addBlock('video')">YouTube</button>
        <button type="button" @click="addBlock('practice')">Practice</button>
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
      </fieldset>
    </form>
  </BevelPanel>

  <BevelPanel v-if="previewDocument" tone="inset">
    <PanelHeader label="Preview" icon="theory" :meta="`rev ${previewDocument.revision}`" />
    <div class="admin-preview">
      <h2>{{ previewDocument.title }}</h2>
      <p>{{ previewDocument.summary }}</p>
      <LessonBlocks :blocks="previewDocument.blocks" :auto-expand-c-sharp="true" :interactive-practice="false" />
    </div>
  </BevelPanel>
  </section>
</template>
