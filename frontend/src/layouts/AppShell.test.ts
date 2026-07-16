import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'
import { flushPromises, mount } from '@vue/test-utils'
import { createMemoryHistory, createRouter } from 'vue-router'
import { describe, expect, it } from 'vitest'
import { defineComponent } from 'vue'

import { authKey, type AuthClient } from '@/app/auth'
import { platformRoutes } from '@/app/navigation'
import { apiKey, type APIClient } from '@/shared/api/client'

import AppShell from './AppShell.vue'

const EmptyPage = defineComponent({ template: '<div>Страница</div>' })

async function mountShell(initialRoute = '/') {
  const auth: AuthClient = {
    state: {
      ready: true,
      error: '',
      authenticated: true,
      subject: 'student-sub',
      displayName: 'student',
      roles: ['student'],
    },
    initialize: async () => {},
    accessToken: async () => 'token',
    login: async () => {},
    logout: async () => {},
    hasRole: (role) => role === 'student',
  }
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { ...platformRoutes.dashboard, component: EmptyPage },
      { ...platformRoutes.course, component: EmptyPage },
      { ...platformRoutes.lesson, component: EmptyPage },
      { ...platformRoutes.practicePrototype, component: EmptyPage },
      { ...platformRoutes.projects, component: EmptyPage },
      { ...platformRoutes.profile, component: EmptyPage },
      { ...platformRoutes.admin, component: EmptyPage },
    ],
  })
  await router.push(initialRoute)
  await router.isReady()
  const api: APIClient = {
    json: async <T>() =>
      ({
        subject: 'student-sub',
        displayName: 'Application Profile',
        autoExpandCSharp: false,
        hasAvatar: false,
      }) as T,
    blob: async () => new Blob(),
  }
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })

  const wrapper = mount(AppShell, {
    global: {
      plugins: [router, [VueQueryPlugin, { queryClient }]],
      provide: { [authKey as symbol]: auth, [apiKey as symbol]: api },
    },
  })

  return { queryClient, router, wrapper }
}

describe('AppShell', () => {
  it('provides the main navigation and content landmark', async () => {
    const { queryClient, wrapper } = await mountShell()
    try {
      await flushPromises()

      expect(wrapper.get('nav[aria-label="Основная навигация"]').text()).toContain('Курс')
      expect(wrapper.get('nav[aria-label="Основная навигация"]').text()).not.toContain('Админ')
      expect(wrapper.find('main#main-content').exists()).toBe(true)
      expect(wrapper.get('.skip-link').attributes('href')).toBe('#main-content')
      expect(wrapper.get('.system-readout').text()).toContain('Application Profile')
    } finally {
      wrapper.unmount()
      queryClient.clear()
    }
  })

  it('returns to the dashboard through the brand lockup', async () => {
    const { queryClient, router, wrapper } = await mountShell('/course')
    try {
      const brandLink = wrapper.get('a.brand-lockup')

      expect(brandLink.attributes('aria-label')).toBe('Go Backend — на главную')
      expect(brandLink.attributes('href')).toBe('/')
      expect(brandLink.find('.masthead-gopher').exists()).toBe(true)

      await brandLink.trigger('click')
      await flushPromises()

      expect(router.currentRoute.value.path).toBe('/')
    } finally {
      wrapper.unmount()
      queryClient.clear()
    }
  })
})
