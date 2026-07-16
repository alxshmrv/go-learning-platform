import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'
import { flushPromises, mount } from '@vue/test-utils'
import { defineComponent } from 'vue'
import { describe, expect, it } from 'vitest'

import { apiKey, type APIClient } from '@/shared/api/client'

import {
  findProgressLesson,
  progressQueryKeys,
  useCompleteLesson,
  useProgressOverview,
  type ProgressOverview,
} from './api'

const initial: ProgressOverview = {
  courseId: 'course',
  courseSlug: 'go-backend',
  courseTitle: 'Go Backend',
  aggregate: { status: 'not_started', progressPercent: 0, completedLessons: 0, totalLessons: 1 },
  tasks: {
    required: 0,
    completed: 0,
    inProgress: 0,
    attempts: 0,
    completedIndependently: 0,
    completedAfterSolution: 0,
  },
  sections: [
    {
      id: 'section',
      title: 'Раздел',
      position: 0,
      aggregate: { status: 'not_started', progressPercent: 0, completedLessons: 0, totalLessons: 1 },
      modules: [
        {
          id: 'module',
          title: 'Модуль',
          position: 0,
          aggregate: { status: 'not_started', progressPercent: 0, completedLessons: 0, totalLessons: 1 },
          lessons: [
            {
              id: 'lesson',
              slug: 'lesson',
              title: 'Урок',
              summary: '',
              position: 0,
              versionId: 'lesson-v1',
              versionNumber: 1,
              status: 'not_started',
              completionAvailable: true,
              requiredTasks: 0,
              completedTasks: 0,
            },
          ],
        },
      ],
    },
  ],
  recommended: { id: 'lesson', slug: 'lesson', title: 'Урок' },
}

const completed: ProgressOverview = {
  ...initial,
  aggregate: { status: 'completed', progressPercent: 100, completedLessons: 1, totalLessons: 1 },
  sections: initial.sections.map((section) => ({
    ...section,
    modules: section.modules.map((module) => ({
      ...module,
      lessons: module.lessons.map((lesson) => ({
        ...lesson,
        status: 'completed',
        completionAvailable: false,
        completedLessonVersionId: 'lesson-v1',
        completedVersionNumber: 1,
      })),
    })),
  })),
  recommended: null,
}

const ProgressHarness = defineComponent({
  setup() {
    return { overview: useProgressOverview(), complete: useCompleteLesson() }
  },
  template: `
    <span data-testid="percent">{{ overview.data.value?.aggregate.progressPercent }}</span>
    <button data-testid="complete" @click="complete.mutate({ lessonId: 'lesson', lessonVersionId: 'lesson-v1' })">
      complete
    </button>
  `,
})

describe('progress API', () => {
  it('loads the overview and replaces its cache with the exact completion response', async () => {
    const calls: Array<{ path: string; init?: RequestInit }> = []
    const api: APIClient = {
      json: async <T>(path: string, init?: RequestInit) => {
        calls.push({ path, init })
        return (init?.method === 'POST' ? completed : initial) as T
      },
      blob: async () => new Blob(),
    }
    const queryClient = new QueryClient({
      defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
    })
    const wrapper = mount(ProgressHarness, {
      global: {
        plugins: [[VueQueryPlugin, { queryClient }]],
        provide: { [apiKey as symbol]: api },
      },
    })
    await flushPromises()
    expect(wrapper.get('[data-testid="percent"]').text()).toBe('0')

    await wrapper.get('[data-testid="complete"]').trigger('click')
    await flushPromises()

    expect(calls.map((call) => call.path)).toEqual([
      '/api/v1/progress',
      '/api/v1/progress/lessons/lesson/complete',
    ])
    expect(JSON.parse(String(calls[1].init?.body))).toEqual({ lessonVersionId: 'lesson-v1' })
    expect(queryClient.getQueryData(progressQueryKeys.overview)).toEqual(completed)
    expect(wrapper.get('[data-testid="percent"]').text()).toBe('100')
    expect(findProgressLesson(completed, 'lesson')?.status).toBe('completed')

    wrapper.unmount()
    queryClient.clear()
  })
})
