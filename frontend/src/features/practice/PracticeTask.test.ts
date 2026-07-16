import { flushPromises, mount } from '@vue/test-utils'
import { nextTick, ref } from 'vue'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import type * as PracticeAPI from './api'
import type { PracticeTask } from './api'
import PracticeTaskComponent from './PracticeTask.vue'

const routeLeave = vi.hoisted(() => ({ guard: undefined as (() => Promise<boolean>) | undefined }))
const mocks = vi.hoisted(() => ({
  save: vi.fn(),
  run: vi.fn(),
  test: vi.fn(),
  format: vi.fn(),
  solution: vi.fn(),
}))
const fakeEditor = vi.hoisted(() => ({
  props: { modelValue: { type: String, required: true }, path: String },
  emits: ['update:modelValue'],
  template:
    '<textarea class="fake-editor" :aria-label="path" :value="modelValue" @input="$emit(\'update:modelValue\', $event.target.value)"></textarea>',
}))

const taskData = ref<PracticeTask>()

vi.mock('vue-router', () => ({
  onBeforeRouteLeave: (guard: () => Promise<boolean>) => {
    routeLeave.guard = guard
  },
}))

vi.mock('./loadMonaco', () => ({ loadMonacoCodeEditor: () => Promise.resolve(fakeEditor) }))

function mutation(mock: ReturnType<typeof vi.fn>) {
  return { isPending: ref(false), mutateAsync: mock }
}

vi.mock('./api', async (importOriginal) => {
  const original = await importOriginal<typeof PracticeAPI>()
  return {
    ...original,
    practiceRunErrorMessage: () => 'Ошибка практики',
    usePracticeTask: () => ({
      data: taskData,
      isPending: ref(false),
      isError: ref(false),
      error: ref(undefined),
      refetch: vi.fn(),
    }),
    useSavePracticeDraft: () => mutation(mocks.save),
    useRunPracticeTask: () => mutation(mocks.run),
    useTestPracticeTask: () => mutation(mocks.test),
    useFormatPracticeTask: () => mutation(mocks.format),
    useViewPracticeSolution: () => mutation(mocks.solution),
  }
})

function task(): PracticeTask {
  return {
    id: 'task-1',
    versionId: 'version-1',
    versionNumber: 1,
    kind: 'stdout',
    title: 'Выведите ответ',
    instructions: 'Напечатайте 42.',
    files: [
      { path: 'main.go', content: 'package main\n' },
      { path: 'helper.go', content: 'package main\n' },
    ],
    state: {
      status: 'not_started',
      attempts: 0,
      solutionViewed: false,
      completed: false,
    },
  }
}

describe('PracticeTask', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    vi.clearAllMocks()
    taskData.value = task()
    mocks.save.mockResolvedValue({ state: taskData.value.state })
    mocks.run.mockResolvedValue({
      result: { operation: 'run', status: 'accepted', passed: false, description: 'Accepted', stdout: '42\n', stderr: '', compileOutput: '', message: '', time: '0.01' },
      state: taskData.value.state,
    })
    mocks.test.mockResolvedValue({
      result: { operation: 'test', status: 'accepted', passed: true, description: 'Проверки пройдены.', stdout: '', stderr: '', compileOutput: '', message: '', time: '0.01' },
      state: { ...taskData.value.state, status: 'completed', completed: true, attempts: 1 },
    })
    mocks.format.mockResolvedValue({ files: taskData.value.files, state: taskData.value.state })
    mocks.solution.mockResolvedValue({
      versionId: 'version-1',
      files: [{ path: 'main.go', content: 'package main\nfunc main() {}\n' }],
      state: { ...taskData.value.state, solutionViewed: true },
    })
  })

  afterEach(() => vi.useRealTimers())

  it('debounces the single latest snapshot and flushes it before Run', async () => {
    const wrapper = mount(PracticeTaskComponent, { props: { taskId: 'task-1' } })
    await flushPromises()
    const editor = wrapper.get('textarea.fake-editor')
    await editor.setValue('package main\nfunc main() {}\n')
    expect(wrapper.get('[data-save-state]').attributes('data-save-state')).toBe('dirty')

    await vi.advanceTimersByTimeAsync(699)
    expect(mocks.save).not.toHaveBeenCalled()
    await vi.advanceTimersByTimeAsync(1)
    await flushPromises()
    expect(mocks.save).toHaveBeenCalledTimes(1)
    expect(wrapper.get('[data-save-state]').attributes('data-save-state')).toBe('saved')
    expect(mocks.save).toHaveBeenLastCalledWith({
      versionId: 'version-1',
      files: [
        { path: 'main.go', content: 'package main\nfunc main() {}\n' },
        { path: 'helper.go', content: 'package main\n' },
      ],
    })

    await editor.setValue('package main\nfunc main() { println(42) }\n')
    await wrapper.findAll('button').find((button) => button.text() === 'Run')!.trigger('click')
    await flushPromises()
    expect(mocks.save).toHaveBeenCalledTimes(2)
    expect(mocks.run).toHaveBeenCalledTimes(1)
    expect(mocks.save.mock.invocationCallOrder[1]).toBeLessThan(mocks.run.mock.invocationCallOrder[0]!)
  })

  it('switches files, keeps solution separate, and flushes on route leave', async () => {
    const wrapper = mount(PracticeTaskComponent, { props: { taskId: 'task-1' } })
    await flushPromises()
    await wrapper.findAll('[role="tab"]')[1]!.trigger('click')
    await nextTick()
    expect(wrapper.get('textarea.fake-editor').attributes('aria-label')).toBe('helper.go')
    await wrapper.get('textarea.fake-editor').setValue('package main\nconst answer = 42\n')

    expect(routeLeave.guard).toBeTypeOf('function')
    await expect(routeLeave.guard?.()).resolves.toBe(true)
    expect(mocks.save).toHaveBeenCalledTimes(1)

    await wrapper.findAll('button').find((button) => button.text() === 'Решение')!.trigger('click')
    await flushPromises()
    expect(wrapper.text()).toContain('Эталонное решение')
    expect((wrapper.get('textarea.fake-editor').element as HTMLTextAreaElement).value).toContain(
      'const answer = 42',
    )
  })
})
