import type * as Monaco from 'monaco-editor/esm/vs/editor/editor.api.js'
import EditorWorker from 'monaco-editor/esm/vs/editor/editor.worker?worker'

interface MonacoGlobal {
  MonacoEnvironment?: {
    getWorker: () => Worker
  }
}

export function configurePlatformMonaco(monaco: typeof Monaco) {
  ;(globalThis as MonacoGlobal).MonacoEnvironment = {
    getWorker: () => new EditorWorker(),
  }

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
}
