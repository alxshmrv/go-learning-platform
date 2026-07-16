<script setup lang="ts">
import { computed, defineAsyncComponent, onBeforeUnmount, ref, toRef, watch } from 'vue'
import { onBeforeRouteLeave } from 'vue-router'

import SignalButton from '@/shared/ui/SignalButton.vue'
import StatusLight from '@/shared/ui/StatusLight.vue'

import {
  type PracticeFile,
  type PracticeResult,
  practiceRunErrorMessage,
  useFormatPracticeTask,
  usePracticeTask,
  useRunPracticeTask,
  useSavePracticeDraft,
  useTestPracticeTask,
  useViewPracticeSolution,
} from './api'
import { loadMonacoCodeEditor } from './loadMonaco'

const MonacoCodeEditor = defineAsyncComponent(loadMonacoCodeEditor)

const props = defineProps<{ taskId: string }>()
const taskId = toRef(props, 'taskId')
const task = usePracticeTask(taskId)
const saveDraft = useSavePracticeDraft(taskId)
const runTask = useRunPracticeTask(taskId)
const testTask = useTestPracticeTask(taskId)
const formatTask = useFormatPracticeTask(taskId)
const viewSolution = useViewPracticeSolution(taskId)

const files = ref<PracticeFile[]>([])
const selectedPath = ref('')
const stdin = ref('')
const result = ref<PracticeResult>()
const solutionFiles = ref<PracticeFile[]>([])
const localError = ref('')
const dirty = ref(false)
const editGeneration = ref(0)
const loadedVersion = ref('')
let saveTimer: ReturnType<typeof setTimeout> | undefined
let saveChain: Promise<void> = Promise.resolve()

const selectedFile = computed(() => files.value.find((file) => file.path === selectedPath.value))
const editorValue = computed({
  get: () => selectedFile.value?.content || '',
  set: (value: string) => {
    const file = selectedFile.value
    if (!file || file.content === value) return
    file.content = value
    dirty.value = true
    editGeneration.value += 1
    scheduleSave()
  },
})
const busy = computed(
  () =>
    runTask.isPending.value ||
    testTask.isPending.value ||
    formatTask.isPending.value ||
    viewSolution.isPending.value,
)
const state = computed(() => task.data.value?.state)
const executionPending = computed(() => runTask.isPending.value || testTask.isPending.value)
const saveState = computed(() => {
  if (saveDraft.isPending.value) return 'saving'
  if (dirty.value) return 'dirty'
  return 'saved'
})
const saveLabel = computed(() => {
  if (saveState.value === 'saving') return 'СОХРАНЯЕМ'
  if (saveState.value === 'dirty') return 'НЕ СОХРАНЕНО'
  return 'СОХРАНЕНО'
})
const output = computed(() => {
  if (executionPending.value) return 'Выполняем код в изолированном Runner…'
  if (!result.value) return 'Запустите код или отправьте его на проверку.'
  return (
    result.value.stdout ||
    result.value.compileOutput ||
    result.value.stderr ||
    result.value.message ||
    result.value.description
  )
})

watch(
  () => task.data.value,
  (current) => {
    if (!current || current.versionId === loadedVersion.value) return
    loadedVersion.value = current.versionId
    files.value = current.files.map((file) => ({ ...file }))
    selectedPath.value = files.value[0]?.path || ''
    result.value = current.state.lastResult
    solutionFiles.value = []
    dirty.value = false
    editGeneration.value = 0
  },
  { immediate: true },
)

function scheduleSave() {
  if (saveTimer) clearTimeout(saveTimer)
  saveTimer = setTimeout(() => void flushDraft(), 700)
}

async function flushDraft() {
  if (saveTimer) clearTimeout(saveTimer)
  saveTimer = undefined
  const current = task.data.value
  if (!current || !dirty.value) {
    await saveChain
    return
  }

  const generation = editGeneration.value
  const snapshot = files.value.map((file) => ({ ...file }))
  saveChain = saveChain
    .catch(() => undefined)
    .then(async () => {
      await saveDraft.mutateAsync({ versionId: current.versionId, files: snapshot })
      if (editGeneration.value === generation) dirty.value = false
    })
  try {
    await saveChain
  } catch (error) {
    dirty.value = true
    localError.value = practiceRunErrorMessage(error)
    throw error
  }
  if (dirty.value) scheduleSave()
}

async function execute(operation: 'run' | 'test') {
  const current = task.data.value
  if (!current) return
  localError.value = ''
  try {
    await flushDraft()
    const input = { versionId: current.versionId, files: files.value.map((file) => ({ ...file })) }
    const response =
      operation === 'run'
        ? await runTask.mutateAsync({ ...input, stdin: stdin.value })
        : await testTask.mutateAsync(input)
    result.value = response.result
  } catch (error) {
    localError.value = practiceRunErrorMessage(error)
  }
}

async function formatFiles() {
  const current = task.data.value
  if (!current) return
  localError.value = ''
  try {
    await flushDraft()
    const response = await formatTask.mutateAsync({
      versionId: current.versionId,
      files: files.value.map((file) => ({ ...file })),
    })
    files.value = response.files.map((file) => ({ ...file }))
    dirty.value = false
  } catch (error) {
    localError.value = practiceRunErrorMessage(error)
  }
}

async function revealSolution() {
  const current = task.data.value
  if (!current) return
  localError.value = ''
  try {
    const response = await viewSolution.mutateAsync(current.versionId)
    solutionFiles.value = response.files
  } catch (error) {
    localError.value = practiceRunErrorMessage(error)
  }
}

onBeforeRouteLeave(async () => {
  try {
    await flushDraft()
    return true
  } catch {
    return false
  }
})

onBeforeUnmount(() => {
  if (saveTimer) clearTimeout(saveTimer)
  if (dirty.value) void flushDraft()
})
</script>

<template>
  <section class="practice-console practice-task" :aria-labelledby="`practice-${taskId}`">
    <div v-if="task.isPending.value" class="content-state" role="status">Загружаем практику…</div>
    <div v-else-if="task.isError.value" class="content-state content-state--error" role="alert">
      <p>{{ practiceRunErrorMessage(task.error.value) }}</p>
      <SignalButton label="Повторить" kind="utility" @click="task.refetch()" />
    </div>

    <template v-else-if="task.data.value">
      <header class="practice-console__header">
        <div>
          <span class="practice-index">PRACTICE / V{{ task.data.value.versionNumber }}</span>
          <h2 :id="`practice-${taskId}`">{{ task.data.value.title }}</h2>
        </div>
        <span class="prototype-badge" :class="{ 'is-complete': state?.completed }">
          {{ state?.completed ? 'ВЫПОЛНЕНО' : task.data.value.kind === 'stdout' ? 'STDOUT' : 'GO TEST' }}
        </span>
      </header>

      <div class="task-brief">
        <p>{{ task.data.value.instructions }}</p>
        <span>Попытки: {{ state?.attempts || 0 }}</span>
      </div>

      <div class="editor-chassis">
        <div class="file-tabs">
          <div class="file-tab-list" role="tablist" aria-label="Файлы задания">
            <button
              v-for="file in files"
              :key="file.path"
              role="tab"
              type="button"
              :aria-selected="selectedPath === file.path"
              @click="selectedPath = file.path"
            >
              {{ file.path }}
            </button>
          </div>
          <span class="editor-state" :data-save-state="saveState" aria-live="polite">
            <StatusLight />{{ saveLabel }}
          </span>
        </div>
        <MonacoCodeEditor
          v-if="selectedFile"
          :key="selectedPath"
          v-model="editorValue"
          :path="selectedPath"
          :task-id="taskId"
        />
        <label v-if="task.data.value.kind === 'stdout'" class="practice-stdin">
          <span>STDIN ДЛЯ RUN</span>
          <textarea v-model="stdin" rows="2"></textarea>
        </label>
        <div class="editor-toolbar">
          <span>GO // JUDGE0 // UTF-8</span>
          <div>
            <SignalButton label="Решение" kind="dark" :disabled="busy" @click="revealSolution" />
            <SignalButton label="Format" kind="utility" :disabled="busy" @click="formatFiles" />
            <SignalButton label="Run" kind="utility" :disabled="busy" @click="execute('run')" />
            <SignalButton label="Test" :disabled="busy" @click="execute('test')" />
          </div>
        </div>
      </div>

      <div v-if="localError" class="form-feedback form-feedback--error" role="alert">
        {{ localError }}
      </div>

      <div class="output-console" aria-live="polite">
        <div class="output-console__title">
          <span>OUTPUT</span>
          <span>{{ executionPending ? 'RUNNING' : result?.description || 'READY' }}</span>
        </div>
        <pre>{{ output }}</pre>
      </div>

      <details v-if="solutionFiles.length" class="practice-solution" open>
        <summary>Эталонное решение</summary>
        <section v-for="file in solutionFiles" :key="file.path">
          <strong>{{ file.path }}</strong>
          <pre><code>{{ file.content }}</code></pre>
        </section>
      </details>
    </template>
  </section>
</template>
