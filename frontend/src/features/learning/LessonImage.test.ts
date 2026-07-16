import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'

import { apiKey, type APIClient } from '@/shared/api/client'

import LessonImage from './LessonImage.vue'

afterEach(() => {
  vi.restoreAllMocks()
})

describe('LessonImage', () => {
  it('loads the private image through the API and revokes its object URL', async () => {
    const createObjectURL = vi.fn(() => 'blob:lesson-image')
    const revokeObjectURL = vi.fn()
    Object.defineProperty(URL, 'createObjectURL', { configurable: true, value: createObjectURL })
    Object.defineProperty(URL, 'revokeObjectURL', { configurable: true, value: revokeObjectURL })
    const api: APIClient = {
      json: async <T>() => ({}) as T,
      blob: vi.fn(async () => new Blob(['image'], { type: 'image/png' })),
    }
    const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    const wrapper = mount(LessonImage, {
      props: { assetId: 'asset-1', alt: 'Схема потока', title: 'Схема' },
      global: {
        plugins: [[VueQueryPlugin, { queryClient }]],
        provide: { [apiKey as symbol]: api },
      },
    })

    await flushPromises()
    expect(api.blob).toHaveBeenCalledWith('/api/v1/content/images/asset-1', expect.objectContaining({ signal: expect.any(AbortSignal) }))
    expect(wrapper.get('img').attributes()).toMatchObject({ src: 'blob:lesson-image', alt: 'Схема потока' })
    expect(wrapper.get('figcaption').text()).toBe('Схема')

    wrapper.unmount()
    expect(revokeObjectURL).toHaveBeenCalledWith('blob:lesson-image')
    queryClient.clear()
  })

  it('shows a stable error state when the private image cannot be read', async () => {
    const api: APIClient = {
      json: async <T>() => ({}) as T,
      blob: async () => {
        throw new Error('proxy unavailable')
      },
    }
    const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    const wrapper = mount(LessonImage, {
      props: { assetId: 'missing', alt: 'Недоступная схема' },
      global: {
        plugins: [[VueQueryPlugin, { queryClient }]],
        provide: { [apiKey as symbol]: api },
      },
    })

    await flushPromises()
    expect(wrapper.get('[role="alert"]').text()).toBe('Изображение недоступно.')

    wrapper.unmount()
    queryClient.clear()
  })
})
