import { mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'

import { authKey, type AuthClient } from '@/app/auth'

import App from './App.vue'

describe('App session boundary', () => {
  it('keeps the shell closed and offers a retry after authentication failure', async () => {
    const login = vi.fn().mockResolvedValue(undefined)
    const auth: AuthClient = {
      state: {
        ready: false,
        error: 'Identity provider unavailable',
        authenticated: false,
        subject: '',
        displayName: '',
        roles: [],
      },
      initialize: async () => {},
      accessToken: async () => '',
      login,
      logout: async () => {},
      hasRole: () => false,
    }

    const wrapper = mount(App, {
      global: {
        provide: { [authKey as symbol]: auth },
        stubs: { AppShell: true },
      },
    })

    expect(wrapper.findComponent({ name: 'AppShell' }).exists()).toBe(false)
    expect(wrapper.get('[role="alert"]').text()).toContain('Identity provider unavailable')

    await wrapper.get('button').trigger('click')

    expect(login).toHaveBeenCalledOnce()
  })
})
