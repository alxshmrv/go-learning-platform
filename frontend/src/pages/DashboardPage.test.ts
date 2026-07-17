import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'
import { flushPromises, mount } from '@vue/test-utils'
import { createMemoryHistory, createRouter } from 'vue-router'
import { describe, expect, it } from 'vitest'

import { platformRoutes } from '@/app/navigation'
import type { ProgressOverview } from '@/features/progress/api'
import { apiKey, type APIClient } from '@/shared/api/client'

import DashboardPage from './DashboardPage.vue'

const activityCalendar = Array.from({ length: 42 }, (_, index) => {
  const date = new Date(Date.UTC(2026, 5, 5 + index)).toISOString().slice(0, 10)
  return { date, activeSeconds: index === 41 ? 1800 : 0 }
})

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
  activity: {
    totalActiveSeconds: 3720,
    lastActivityAt: '2026-07-16T12:00:00Z',
    currentStreakDays: 3,
    longestStreakDays: 5,
    todayActive: true,
    calendar: activityCalendar,
  },
  achievements: [
    { code: 'first_task', unlocked: true, current: 1, target: 1 },
    { code: 'first_lesson', unlocked: true, current: 1, target: 1 },
    { code: 'three_day_streak', unlocked: true, current: 3, target: 3 },
    { code: 'active_hour', unlocked: true, current: 3720, target: 3600 },
  ],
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
        expect(path).toMatch(/^\/api\/v1\/progress\?timezoneOffsetMinutes=-?\d+$/)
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
    expect(wrapper.text()).toContain('самостоятельно 1')
    expect(wrapper.text()).toContain('1 ч 2 мин')
    expect(wrapper.text()).toContain('CURRENT STREAK')
    expect(wrapper.text()).toContain('3 дн.')
    expect(wrapper.text()).toContain('Первая задача')
    expect(wrapper.text()).toContain('Час практики')
    expect(wrapper.findAll('.activity-calendar li')).toHaveLength(42)
    expect(wrapper.findAll('.achievement-grid li[data-unlocked="true"]')).toHaveLength(4)
    expect(wrapper.get('.hero-copy a').attributes('href')).toBe('/course/lessons/first-go-file')

    wrapper.unmount()
    queryClient.clear()
  })
})
