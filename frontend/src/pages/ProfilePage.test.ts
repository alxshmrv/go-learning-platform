import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'
import { flushPromises, mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'

import { authKey, type AuthClient } from '@/app/auth'
import { apiKey, type APIClient } from '@/shared/api/client'

import ProfilePage from './ProfilePage.vue'

describe('ProfilePage', () => {
  it('preserves an unsaved display name when an avatar mutation updates the profile cache', async () => {
    const auth: AuthClient = {
      state: {
        ready: true,
        error: '',
        authenticated: true,
        subject: 'student-sub',
        displayName: 'Token Name',
        roles: ['student'],
      },
      initialize: async () => {},
      accessToken: async () => 'token',
      login: async () => {},
      logout: async () => {},
      hasRole: (role) => role === 'student',
    }
    const profile = {
      subject: 'student-sub',
      displayName: 'Server Name',
      autoExpandCSharp: false,
      hasAvatar: false,
    }
    let avatarLoads = 0
    const api: APIClient = {
      json: async <T>(_path: string, init?: RequestInit) =>
        ({ ...profile, hasAvatar: init?.method === 'PUT' }) as T,
      blob: async () => {
        avatarLoads += 1
        return new Blob(['avatar'], { type: 'image/png' })
      },
    }
    const queryClient = new QueryClient({
      defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
    })
    const wrapper = mount(ProfilePage, {
      global: {
        plugins: [[VueQueryPlugin, { queryClient }]],
        provide: { [authKey as symbol]: auth, [apiKey as symbol]: api },
      },
    })

    try {
      await flushPromises()
      const displayName = wrapper.get<HTMLInputElement>('input[type="text"]')
      await displayName.setValue('UNSAVED-PROBE')

      const fileInput = wrapper.get<HTMLInputElement>('input[type="file"]')
      Object.defineProperty(fileInput.element, 'files', {
        configurable: true,
        value: [new File(['avatar'], 'avatar.png', { type: 'image/png' })],
      })
      await fileInput.trigger('change')
      await flushPromises()

      expect(displayName.element.value).toBe('UNSAVED-PROBE')
      expect(wrapper.text()).toContain('Аватар сохранён.')
      expect(avatarLoads).toBe(1)
    } finally {
      wrapper.unmount()
      queryClient.clear()
    }
  })
})
