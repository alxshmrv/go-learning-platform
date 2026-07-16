<script setup lang="ts">
import * as monaco from 'monaco-editor/esm/vs/editor/editor.api.js'
import 'monaco-editor/esm/vs/basic-languages/go/go.contribution.js'
import EditorWorker from 'monaco-editor/esm/vs/editor/editor.worker?worker'
import { onBeforeUnmount, onMounted, ref, watch } from 'vue'

const props = defineProps<{
  modelValue: string
  path?: string
  taskId?: string
}>()

const emit = defineEmits<{
  'update:modelValue': [value: string]
}>()

interface MonacoGlobal {
  MonacoEnvironment?: {
    getWorker: () => Worker
  }
}

;(globalThis as MonacoGlobal).MonacoEnvironment = {
  getWorker: () => new EditorWorker(),
}

const editorHost = ref<HTMLElement>()
let editor: monaco.editor.IStandaloneCodeEditor | undefined
let model: monaco.editor.ITextModel | undefined
let resizeObserver: ResizeObserver | undefined
let changeSubscription: monaco.IDisposable | undefined
let editorSequence = 0

onMounted(() => {
  if (!editorHost.value) return

  monaco.editor.defineTheme('platform-carbon', {
    base: 'vs-dark',
    inherit: true,
    rules: [
      { token: 'keyword', foreground: 'F68D1F', fontStyle: 'bold' },
      { token: 'string', foreground: 'ECAB37' },
      { token: 'comment', foreground: '9FBEE7', fontStyle: 'italic' },
      { token: 'type', foreground: 'C0D5E6' },
    ],
    colors: {
      'editor.background': '#151820',
      'editor.foreground': '#F4F6FF',
      'editorLineNumber.foreground': '#60619C',
      'editorLineNumber.activeForeground': '#ECAB37',
      'editorCursor.foreground': '#F68D1F',
      'editor.selectionBackground': '#3D4F9788',
      'editor.lineHighlightBackground': '#21242E',
      'editorGutter.background': '#151820',
    },
  })

  model = monaco.editor.createModel(
    props.modelValue,
    'go',
    monaco.Uri.parse(
      `inmemory://practice/${encodeURIComponent(props.taskId || 'prototype')}/${editorSequence++}-${encodeURIComponent(props.path || 'main.go')}`,
    ),
  )
  editor = monaco.editor.create(editorHost.value, {
    model,
    theme: 'platform-carbon',
    automaticLayout: false,
    fontFamily: 'ui-monospace, SFMono-Regular, Menlo, Consolas, monospace',
    fontSize: 13,
    lineHeight: 20,
    minimap: { enabled: false },
    scrollBeyondLastLine: false,
    renderLineHighlight: 'all',
    padding: { top: 12, bottom: 12 },
    tabSize: 4,
    insertSpaces: false,
    accessibilitySupport: 'auto',
  })

  changeSubscription = model.onDidChangeContent(() => {
    emit('update:modelValue', model?.getValue() ?? '')
  })

  resizeObserver = new ResizeObserver(() => editor?.layout())
  resizeObserver.observe(editorHost.value)
})

watch(
  () => props.modelValue,
  (value) => {
    if (model && model.getValue() !== value) model.setValue(value)
  },
)

onBeforeUnmount(() => {
  resizeObserver?.disconnect()
  changeSubscription?.dispose()
  editor?.dispose()
  model?.dispose()
})
</script>

<template>
  <div
    ref="editorHost"
    class="monaco-host"
    :aria-label="`Редактор файла ${path || 'main.go'}`"
  ></div>
</template>
