import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

const monaco = vi.hoisted(() => {
  const state: { value: string; onChange?: () => void } = { value: '' }
  const changeSubscription = { dispose: vi.fn() }
  const model = {
    getValue: vi.fn(() => state.value),
    setValue: vi.fn((value: string) => {
      state.value = value
    }),
    onDidChangeContent: vi.fn((callback: () => void) => {
      state.onChange = callback
      return changeSubscription
    }),
    dispose: vi.fn(),
  }
  const editor = { layout: vi.fn(), dispose: vi.fn() }
  const createModel = vi.fn((value: string) => {
    state.value = value
    return model
  })
  return {
    state,
    model,
    editor,
    changeSubscription,
    createModel,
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
vi.mock('monaco-editor/esm/vs/basic-languages/go/go.contribution.js', () => ({}))
vi.mock('monaco-editor/esm/vs/editor/editor.worker?worker', () => ({
  default: class EditorWorker {},
}))

import MonacoCodeEditor from './MonacoCodeEditor.vue'

const resizeObserver = {
  observe: vi.fn(),
  disconnect: vi.fn(),
}

describe('MonacoCodeEditor', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    monaco.state.value = ''
    monaco.state.onChange = undefined
    vi.stubGlobal(
      'ResizeObserver',
      class ResizeObserverMock {
        observe = resizeObserver.observe
        disconnect = resizeObserver.disconnect
      },
    )
  })

  afterEach(() => vi.unstubAllGlobals())

  it('owns a task/file-specific model and disposes every Monaco resource', async () => {
    const wrapper = mount(MonacoCodeEditor, {
      props: {
        modelValue: 'package task\n',
        taskId: 'task/one',
        path: 'main file.go',
      },
    })
    await flushPromises()

    expect(monaco.parse).toHaveBeenCalledWith(
      expect.stringMatching(/^inmemory:\/\/practice\/task%2Fone\/\d+-main%20file\.go$/),
    )
    expect(monaco.createModel).toHaveBeenCalledWith(
      'package task\n',
      'go',
      expect.anything(),
    )
    expect(resizeObserver.observe).toHaveBeenCalledOnce()

    await wrapper.setProps({ modelValue: 'package updated\n' })
    expect(monaco.model.setValue).toHaveBeenCalledWith('package updated\n')

    monaco.state.value = 'package student\n'
    monaco.state.onChange?.()
    expect(wrapper.emitted('update:modelValue')?.at(-1)).toEqual(['package student\n'])

    wrapper.unmount()
    expect(resizeObserver.disconnect).toHaveBeenCalledOnce()
    expect(monaco.changeSubscription.dispose).toHaveBeenCalledOnce()
    expect(monaco.editor.dispose).toHaveBeenCalledOnce()
    expect(monaco.model.dispose).toHaveBeenCalledOnce()
  })
})
