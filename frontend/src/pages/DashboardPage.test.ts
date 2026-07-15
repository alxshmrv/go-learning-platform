import { mount } from '@vue/test-utils'
import { createMemoryHistory, createRouter } from 'vue-router'
import { describe, expect, it } from 'vitest'

import DashboardPage from './DashboardPage.vue'

describe('DashboardPage', () => {
  it('states that the prototype has no published course content', async () => {
    const router = createRouter({
      history: createMemoryHistory(),
      routes: [
        { path: '/', component: DashboardPage },
        { path: '/course', component: DashboardPage },
        { path: '/course/lessons/prototype', component: DashboardPage },
        { path: '/projects', component: DashboardPage },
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
