import { mount } from '@vue/test-utils'
import { createMemoryHistory, createRouter } from 'vue-router'
import { describe, expect, it } from 'vitest'

import { platformRoutes } from '@/app/navigation'

import DashboardPage from './DashboardPage.vue'

describe('DashboardPage', () => {
  it('states that the prototype has no published course content', async () => {
    const router = createRouter({
      history: createMemoryHistory(),
      routes: [
        { ...platformRoutes.dashboard, component: DashboardPage },
        { ...platformRoutes.course, component: DashboardPage },
        { ...platformRoutes.lessonPrototype, component: DashboardPage },
        { ...platformRoutes.projects, component: DashboardPage },
      ],
    })
    await router.push('/')
    await router.isReady()

    const wrapper = mount(DashboardPage, {
      global: { plugins: [router] },
    })

    expect(wrapper.get('h1').attributes('aria-label')).toBe('Go Backend')
    expect(wrapper.find('.hero-gopher').exists()).toBe(true)
    expect(wrapper.text()).toContain('КУРС ПОКА ПУСТ')
    expect(wrapper.text()).toContain('0 уроков')
  })
})
