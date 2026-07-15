import { flushPromises, mount } from '@vue/test-utils'
import { createMemoryHistory, createRouter } from 'vue-router'
import { describe, expect, it } from 'vitest'
import { defineComponent } from 'vue'

import { authKey, type AuthClient } from '@/app/auth'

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
      { path: '/', component: EmptyPage },
      { path: '/course', component: EmptyPage },
      { path: '/course/lessons/prototype', component: EmptyPage },
      { path: '/projects', component: EmptyPage },
      { path: '/profile', component: EmptyPage },
      { path: '/admin', component: EmptyPage },
    ],
  })
  await router.push(initialRoute)
  await router.isReady()

  const wrapper = mount(AppShell, {
    global: {
      plugins: [router],
      provide: { [authKey as symbol]: auth },
    },
  })

  return { router, wrapper }
}

describe('AppShell', () => {
  it('provides the main navigation and content landmark', async () => {
    const { wrapper } = await mountShell()

    expect(wrapper.get('nav[aria-label="Основная навигация"]').text()).toContain('Курс')
    expect(wrapper.get('nav[aria-label="Основная навигация"]').text()).not.toContain('Админ')
    expect(wrapper.find('main#main-content').exists()).toBe(true)
    expect(wrapper.get('.skip-link').attributes('href')).toBe('#main-content')
  })

  it('returns to the dashboard through the brand lockup', async () => {
    const { router, wrapper } = await mountShell('/course')
    const brandLink = wrapper.get('a.brand-lockup')

    expect(brandLink.attributes('aria-label')).toBe('Go Backend — на главную')
    expect(brandLink.attributes('href')).toBe('/')
    expect(brandLink.find('.masthead-gopher').exists()).toBe(true)

    await brandLink.trigger('click')
    await flushPromises()

    expect(router.currentRoute.value.path).toBe('/')
  })
})
