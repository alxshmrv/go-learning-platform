<script setup lang="ts">
import * as monaco from 'monaco-editor/esm/vs/editor/editor.api.js'
import 'monaco-editor/esm/vs/basic-languages/go/go.contribution.js'
import { onBeforeUnmount, onMounted, ref, watch } from 'vue'

import { configurePlatformMonaco } from '@/shared/ui/monaco-platform'

const props = defineProps<{
  modelValue: string
  path?: string
  taskId?: string
}>()

const emit = defineEmits<{
  'update:modelValue': [value: string]
}>()

const editorHost = ref<HTMLElement>()
let editor: monaco.editor.IStandaloneCodeEditor | undefined
let model: monaco.editor.ITextModel | undefined
let resizeObserver: ResizeObserver | undefined
let changeSubscription: monaco.IDisposable | undefined
let editorSequence = 0

onMounted(() => {
  if (!editorHost.value) return

  configurePlatformMonaco(monaco)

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
