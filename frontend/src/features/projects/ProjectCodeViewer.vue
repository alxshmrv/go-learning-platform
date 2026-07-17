<script setup lang="ts">
import * as monaco from 'monaco-editor/esm/vs/editor/editor.api.js'
import 'monaco-editor/esm/vs/basic-languages/css/css.contribution.js'
import 'monaco-editor/esm/vs/basic-languages/dockerfile/dockerfile.contribution.js'
import 'monaco-editor/esm/vs/basic-languages/go/go.contribution.js'
import 'monaco-editor/esm/vs/basic-languages/html/html.contribution.js'
import 'monaco-editor/esm/vs/basic-languages/javascript/javascript.contribution.js'
import 'monaco-editor/esm/vs/basic-languages/markdown/markdown.contribution.js'
import 'monaco-editor/esm/vs/basic-languages/shell/shell.contribution.js'
import 'monaco-editor/esm/vs/basic-languages/sql/sql.contribution.js'
import 'monaco-editor/esm/vs/basic-languages/typescript/typescript.contribution.js'
import 'monaco-editor/esm/vs/basic-languages/yaml/yaml.contribution.js'
import 'monaco-editor/esm/vs/language/json/monaco.contribution.js'
import { onBeforeUnmount, onMounted, ref } from 'vue'

import { configurePlatformMonaco } from '@/shared/ui/monaco-platform'

const props = defineProps<{
  content: string
  path: string
  language: string
  snapshotId: string
}>()

const editorHost = ref<HTMLElement>()
let editor: monaco.editor.IStandaloneCodeEditor | undefined
let model: monaco.editor.ITextModel | undefined
let resizeObserver: ResizeObserver | undefined

onMounted(() => {
  if (!editorHost.value) return
  configurePlatformMonaco(monaco)
  model = monaco.editor.createModel(
    props.content,
    props.language || 'plaintext',
    monaco.Uri.parse(
      `inmemory://projects/${encodeURIComponent(props.snapshotId)}/${props.path.split('/').map(encodeURIComponent).join('/')}`,
    ),
  )
  editor = monaco.editor.create(editorHost.value, {
    model,
    theme: 'platform-carbon',
    readOnly: true,
    domReadOnly: true,
    automaticLayout: false,
    fontFamily: 'ui-monospace, SFMono-Regular, Menlo, Consolas, monospace',
    fontSize: 13,
    lineHeight: 20,
    minimap: { enabled: false },
    scrollBeyondLastLine: false,
    renderLineHighlight: 'none',
    padding: { top: 12, bottom: 12 },
    accessibilitySupport: 'auto',
  })
  resizeObserver = new ResizeObserver(() => editor?.layout())
  resizeObserver.observe(editorHost.value)
})

onBeforeUnmount(() => {
  resizeObserver?.disconnect()
  editor?.dispose()
  model?.dispose()
})
</script>

<template>
  <div
    ref="editorHost"
    class="monaco-host project-monaco-host"
    :aria-label="`Просмотр файла ${path}`"
  ></div>
</template>
