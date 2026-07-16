import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'

import { authKey, type AuthClient } from '@/app/auth'
import { apiKey, type APIClient } from '@/shared/api/client'

import ProfilePage from './ProfilePage.vue'

type ProfileRecord = {
  subject: string
  displayName: string
  autoExpandCSharp: boolean
  hasAvatar: boolean
}

type ProfileHarnessOptions = {
  profile?: ProfileRecord
  json?: (path: string, init: RequestInit | undefined, profile: ProfileRecord) => Promise<unknown>
  blob?: () => Promise<Blob>
}

afterEach(() => {
  vi.restoreAllMocks()
})

async function mountProfile(options: ProfileHarnessOptions = {}) {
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
  let profile = options.profile ?? {
    subject: 'student-sub',
    displayName: 'Server Name',
    autoExpandCSharp: false,
    hasAvatar: false,
  }
  const api: APIClient = {
    json: async <T>(path: string, init?: RequestInit) => {
      if (options.json) return (await options.json(path, init, profile)) as T
      if (path === '/api/v1/profile' && init?.method === 'PUT') {
        const input = JSON.parse(String(init.body)) as Pick<
          ProfileRecord,
          'displayName' | 'autoExpandCSharp'
        >
        profile = { ...profile, ...input }
      }
      if (path === '/api/v1/profile/avatar' && init?.method === 'PUT') {
        profile = { ...profile, hasAvatar: true }
      }
      if (path === '/api/v1/profile/avatar' && init?.method === 'DELETE') {
        profile = { ...profile, hasAvatar: false }
      }
      return { ...profile } as T
    },
    blob: options.blob ?? (async () => new Blob(['avatar'], { type: 'image/png' })),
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
  await flushPromises()

  return { queryClient, wrapper }
}

describe('ProfilePage', () => {
  it('preserves an unsaved display name when an avatar mutation updates the profile cache', async () => {
    let avatarLoads = 0
    const { queryClient, wrapper } = await mountProfile({
      blob: async () => {
        avatarLoads += 1
        return new Blob(['avatar'], { type: 'image/png' })
      },
    })

    try {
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

  it('disables submit while saving and publishes the successful cache result', async () => {
    let resolveUpdate!: (profile: ProfileRecord) => void
    const update = new Promise<ProfileRecord>((resolve) => {
      resolveUpdate = resolve
    })
    let updateCalls = 0
    const { queryClient, wrapper } = await mountProfile({
      json: async (path, init, profile) => {
        if (path === '/api/v1/profile' && init?.method === 'PUT') {
          updateCalls += 1
          return update
        }
        return profile
      },
    })

    try {
      const displayName = wrapper.get<HTMLInputElement>('input[type="text"]')
      expect(displayName.element.value).toBe('Server Name')
      await displayName.setValue('Saved Name')
      await wrapper.get('form').trigger('submit')

      const submit = wrapper.get<HTMLButtonElement>('button[type="submit"]')
      expect(submit.element.disabled).toBe(true)
      expect(updateCalls).toBe(1)

      resolveUpdate({
        subject: 'student-sub',
        displayName: 'Saved Name',
        autoExpandCSharp: false,
        hasAvatar: false,
      })
      await flushPromises()

      expect(submit.element.disabled).toBe(false)
      expect(wrapper.get('[role="status"]').text()).toBe('Профиль сохранён.')
      expect(queryClient.getQueryData(['profile'])).toMatchObject({ displayName: 'Saved Name' })
    } finally {
      wrapper.unmount()
      queryClient.clear()
    }
  })

  it('keeps the local draft and exposes a server failure', async () => {
    const { queryClient, wrapper } = await mountProfile({
      json: async (path, init, profile) => {
        if (path === '/api/v1/profile' && init?.method === 'PUT') {
          throw new Error('Профиль конфликтует с новой версией.')
        }
        return profile
      },
    })

    try {
      const displayName = wrapper.get<HTMLInputElement>('input[type="text"]')
      await displayName.setValue('UNSAVED-PROBE')
      await wrapper.get('form').trigger('submit')
      await flushPromises()

      expect(displayName.element.value).toBe('UNSAVED-PROBE')
      expect(wrapper.get('[role="status"]').text()).toBe('Профиль конфликтует с новой версией.')
      expect(wrapper.get<HTMLButtonElement>('button[type="submit"]').element.disabled).toBe(false)
    } finally {
      wrapper.unmount()
      queryClient.clear()
    }
  })

  it('revokes the avatar object URL when the page unmounts', async () => {
    const createObjectURL = vi.spyOn(URL, 'createObjectURL').mockReturnValue('blob:avatar')
    const revokeObjectURL = vi.spyOn(URL, 'revokeObjectURL').mockImplementation(() => {})
    const { queryClient, wrapper } = await mountProfile({
      profile: {
        subject: 'student-sub',
        displayName: 'Server Name',
        autoExpandCSharp: false,
        hasAvatar: true,
      },
    })

    expect(createObjectURL).toHaveBeenCalledOnce()
    expect(wrapper.get('img[alt="Аватар пользователя"]').attributes('src')).toBe('blob:avatar')

    wrapper.unmount()
    queryClient.clear()

    expect(revokeObjectURL).toHaveBeenCalledWith('blob:avatar')
  })
})
