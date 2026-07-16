import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'
import { flushPromises, mount } from '@vue/test-utils'
import { createMemoryHistory, createRouter } from 'vue-router'
import { describe, expect, it } from 'vitest'

import { platformRoutes } from '@/app/navigation'
import type { ProgressOverview } from '@/features/progress/api'
import { apiKey, type APIClient } from '@/shared/api/client'

import DashboardPage from './DashboardPage.vue'

const overview: ProgressOverview = {
  courseId: 'course',
  courseSlug: 'go-backend',
  courseTitle: 'Go Backend',
  aggregate: { status: 'in_progress', progressPercent: 50, completedLessons: 1, totalLessons: 2 },
  tasks: {
    required: 3,
    completed: 2,
    inProgress: 0,
    attempts: 4,
    completedIndependently: 1,
    completedAfterSolution: 1,
  },
  sections: [
    {
      id: 'section',
      title: 'Раздел',
      position: 0,
      aggregate: { status: 'in_progress', progressPercent: 50, completedLessons: 1, totalLessons: 2 },
      modules: [
        {
          id: 'module',
          title: 'Модуль',
          position: 0,
          aggregate: { status: 'in_progress', progressPercent: 50, completedLessons: 1, totalLessons: 2 },
          lessons: [],
        },
      ],
    },
  ],
  recommended: { id: 'lesson', slug: 'first-go-file', title: 'Первый Go-файл' },
}

describe('DashboardPage', () => {
  it('renders the real progress projection and recommended lesson', async () => {
    const router = createRouter({
      history: createMemoryHistory(),
      routes: [
        { ...platformRoutes.dashboard, component: DashboardPage },
        { ...platformRoutes.course, component: DashboardPage },
        { ...platformRoutes.lesson, component: DashboardPage },
        { ...platformRoutes.practicePrototype, component: DashboardPage },
        { ...platformRoutes.projects, component: DashboardPage },
      ],
    })
    await router.push('/')
    await router.isReady()

    const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    const api: APIClient = {
      json: async <T>(path: string) => {
        expect(path).toBe('/api/v1/progress')
        return overview as T
      },
      blob: async () => new Blob(),
    }
    const wrapper = mount(DashboardPage, {
      global: {
        plugins: [router, [VueQueryPlugin, { queryClient }]],
        provide: { [apiKey as symbol]: api },
      },
    })
    await flushPromises()

    expect(wrapper.get('h1').attributes('aria-label')).toBe('Go Backend')
    expect(wrapper.find('.hero-gopher').exists()).toBe(true)
    expect(wrapper.text()).toContain('МАРШРУТ АКТИВЕН')
    expect(wrapper.text()).toContain('050%')
    expect(wrapper.text()).toContain('Завершено 1 из 2')
    expect(wrapper.text()).toContain('Самостоятельно завершено 1')
    expect(wrapper.get('.hero-copy a').attributes('href')).toBe('/course/lessons/first-go-file')

    wrapper.unmount()
    queryClient.clear()
  })
})
