import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

const monaco = vi.hoisted(() => {
  const model = { dispose: vi.fn() }
  const editor = { layout: vi.fn(), dispose: vi.fn() }
  return {
    model,
    editor,
    createModel: vi.fn(() => model),
    create: vi.fn(() => editor),
    defineTheme: vi.fn(),
    parse: vi.fn((value: string) => ({ value })),
  }
})

vi.mock('monaco-editor/esm/vs/editor/editor.api.js', () => ({
  editor: {
    create: monaco.create,
    createModel: monaco.createModel,
    defineTheme: monaco.defineTheme,
  },
  Uri: { parse: monaco.parse },
}))
vi.mock('monaco-editor/esm/vs/basic-languages/css/css.contribution.js', () => ({}))
vi.mock('monaco-editor/esm/vs/basic-languages/dockerfile/dockerfile.contribution.js', () => ({}))
vi.mock('monaco-editor/esm/vs/basic-languages/go/go.contribution.js', () => ({}))
vi.mock('monaco-editor/esm/vs/basic-languages/html/html.contribution.js', () => ({}))
vi.mock('monaco-editor/esm/vs/basic-languages/javascript/javascript.contribution.js', () => ({}))
vi.mock('monaco-editor/esm/vs/basic-languages/markdown/markdown.contribution.js', () => ({}))
vi.mock('monaco-editor/esm/vs/basic-languages/shell/shell.contribution.js', () => ({}))
vi.mock('monaco-editor/esm/vs/basic-languages/sql/sql.contribution.js', () => ({}))
vi.mock('monaco-editor/esm/vs/basic-languages/typescript/typescript.contribution.js', () => ({}))
vi.mock('monaco-editor/esm/vs/basic-languages/yaml/yaml.contribution.js', () => ({}))
vi.mock('monaco-editor/esm/vs/language/json/monaco.contribution.js', () => ({}))
vi.mock('monaco-editor/esm/vs/editor/editor.worker?worker', () => ({
  default: class EditorWorker {},
}))

import ProjectCodeViewer from './ProjectCodeViewer.vue'

const resizeObserver = { observe: vi.fn(), disconnect: vi.fn() }

describe('ProjectCodeViewer', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    vi.stubGlobal('ResizeObserver', class ResizeObserverMock {
      observe = resizeObserver.observe
      disconnect = resizeObserver.disconnect
    })
  })

  afterEach(() => vi.unstubAllGlobals())

  it('creates a snapshot/file-specific read-only model and disposes every resource', async () => {
    const wrapper = mount(ProjectCodeViewer, {
      props: {
        content: 'package main\n',
        path: 'cmd/api/main file.go',
        language: 'go',
        snapshotId: 'snapshot/1',
      },
    })
    await flushPromises()

    expect(monaco.parse).toHaveBeenCalledWith(
      'inmemory://projects/snapshot%2F1/cmd/api/main%20file.go',
    )
    expect(monaco.createModel).toHaveBeenCalledWith('package main\n', 'go', expect.anything())
    expect(monaco.create).toHaveBeenCalledWith(expect.any(HTMLElement), expect.objectContaining({
      readOnly: true,
      domReadOnly: true,
      model: monaco.model,
    }))
    expect(resizeObserver.observe).toHaveBeenCalledOnce()

    wrapper.unmount()
    expect(resizeObserver.disconnect).toHaveBeenCalledOnce()
    expect(monaco.editor.dispose).toHaveBeenCalledOnce()
    expect(monaco.model.dispose).toHaveBeenCalledOnce()
  })
})
