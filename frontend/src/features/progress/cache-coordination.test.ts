import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'
import { flushPromises, mount } from '@vue/test-utils'
import { defineComponent } from 'vue'
import { describe, expect, it } from 'vitest'

import { usePublishLesson, type LessonDocument } from '@/features/learning/api'
import {
  useRunPracticeTask,
  useSavePracticeDraft,
  useViewPracticeSolution,
  type PracticeTaskState,
} from '@/features/practice/api'
import { apiKey, type APIClient } from '@/shared/api/client'

import { browserTimezoneOffsetMinutes, progressQueryKeys, type ProgressOverview } from './api'

const overview = { courseId: 'course' } as ProgressOverview
const state: PracticeTaskState = {
  status: 'in_progress',
  attempts: 1,
  solutionViewed: false,
  completed: false,
}

const PracticeHarness = defineComponent({
  setup() {
    return {
      draft: useSavePracticeDraft('task'),
      run: useRunPracticeTask('task'),
      solution: useViewPracticeSolution('task'),
    }
  },
  template: `
    <button data-testid="draft" @click="draft.mutate({ versionId: 'task-v1', files: [] })">draft</button>
    <button data-testid="run" @click="run.mutate({ versionId: 'task-v1', files: [], stdin: '' })">run</button>
    <button data-testid="solution" @click="solution.mutate('task-v1')">solution</button>
  `,
})

const PublishHarness = defineComponent({
  setup() {
    return { publish: usePublishLesson('lesson') }
  },
  template: `<button data-testid="publish" @click="publish.mutate(3)">publish</button>`,
})

function queryClientWithProgress() {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  })
  queryClient.setQueryData(progressQueryKeys.overview(browserTimezoneOffsetMinutes()), overview)
  return queryClient
}

describe('progress cache coordination', () => {
  it('does not refetch for draft autosave but invalidates after run and solution', async () => {
    const api: APIClient = {
      json: async <T>(path: string) => {
        if (path.endsWith('/run')) {
          return { state, result: { operation: 'run', status: 'accepted', passed: false } } as T
        }
        if (path.endsWith('/solution')) {
          return { versionId: 'task-v1', files: [], state: { ...state, solutionViewed: true } } as T
        }
        return { state } as T
      },
      blob: async () => new Blob(),
    }
    const queryClient = queryClientWithProgress()
    const wrapper = mount(PracticeHarness, {
      global: {
        plugins: [[VueQueryPlugin, { queryClient }]],
        provide: { [apiKey as symbol]: api },
      },
    })

    await wrapper.get('[data-testid="draft"]').trigger('click')
    await flushPromises()
    const queryKey = progressQueryKeys.overview(browserTimezoneOffsetMinutes())
    expect(queryClient.getQueryState(queryKey)?.isInvalidated).toBe(false)

    await wrapper.get('[data-testid="run"]').trigger('click')
    await flushPromises()
    expect(queryClient.getQueryState(queryKey)?.isInvalidated).toBe(true)

    queryClient.setQueryData(queryKey, overview)
    expect(queryClient.getQueryState(queryKey)?.isInvalidated).toBe(false)
    await wrapper.get('[data-testid="solution"]').trigger('click')
    await flushPromises()
    expect(queryClient.getQueryState(queryKey)?.isInvalidated).toBe(true)

    wrapper.unmount()
    queryClient.clear()
  })

  it('invalidates progress after publishing a new lesson version', async () => {
    const publishedLesson = {
      lessonId: 'lesson', slug: 'lesson', versionId: 'lesson-v2', status: 'published',
      versionNumber: 2, title: 'Урок', summary: '', blocks: [],
    } satisfies LessonDocument
    const workingDraft = {
      ...publishedLesson, versionId: 'lesson-working', status: 'draft', versionNumber: undefined,
    } satisfies LessonDocument
    const api: APIClient = {
      json: async <T>() => ({ publishedLesson, workingDraft }) as T,
      blob: async () => new Blob(),
    }
    const queryClient = queryClientWithProgress()
    const wrapper = mount(PublishHarness, {
      global: {
        plugins: [[VueQueryPlugin, { queryClient }]],
        provide: { [apiKey as symbol]: api },
      },
    })

    await wrapper.get('[data-testid="publish"]').trigger('click')
    await flushPromises()
    expect(
      queryClient.getQueryState(progressQueryKeys.overview(browserTimezoneOffsetMinutes()))?.isInvalidated,
    ).toBe(true)

    wrapper.unmount()
    queryClient.clear()
  })
})
