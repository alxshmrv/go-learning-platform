import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'
import { flushPromises, mount } from '@vue/test-utils'
import { createMemoryHistory, createRouter } from 'vue-router'
import { describe, expect, it } from 'vitest'

import { platformRoutes } from '@/app/navigation'
import { apiKey, type APIClient } from '@/shared/api/client'

import DashboardPage from './DashboardPage.vue'

describe('DashboardPage', () => {
  it('shows the real published lesson count without inventing progress', async () => {
    const router = createRouter({
      history: createMemoryHistory(),
      routes: [
        { ...platformRoutes.dashboard, component: DashboardPage },
        { ...platformRoutes.course, component: DashboardPage },
        { ...platformRoutes.practicePrototype, component: DashboardPage },
        { ...platformRoutes.projects, component: DashboardPage },
      ],
    })
    await router.push('/')
    await router.isReady()

    const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    const api: APIClient = {
      json: async <T>() =>
        ({
          id: 'course',
          slug: 'go-backend',
          title: 'Go Backend',
          sections: [{ id: 'section', title: 'Раздел', position: 0, modules: [{ id: 'module', title: 'Модуль', position: 0, lessons: [{ id: 'lesson', slug: 'first-go-file', position: 0, title: 'Урок', summary: '', publishedVersionNumber: 1 }] }] }],
        }) as T,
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
    expect(wrapper.text()).toContain('CONTENT SPINE ГОТОВ')
    expect(wrapper.text()).toContain('1 опубликовано')
    expect(wrapper.text()).toContain('Progress ещё не подключён')

    wrapper.unmount()
    queryClient.clear()
  })
})
