import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'

import { APIError, apiKey, type APIClient } from '@/shared/api/client'

import LessonPrototypePage from './LessonPrototypePage.vue'

vi.mock('@/features/practice/MonacoCodeEditor.vue', () => ({
  default: {
    name: 'MonacoCodeEditor',
    props: ['modelValue'],
    template: '<textarea aria-label="Редактор файла main.go" :value="modelValue" />',
  },
}))

async function mountPage(json: APIClient['json']) {
  const queryClient = new QueryClient({ defaultOptions: { mutations: { retry: false } } })
  const api: APIClient = { json, blob: async () => new Blob() }
  const wrapper = mount(LessonPrototypePage, {
    global: {
      plugins: [[VueQueryPlugin, { queryClient }]],
      provide: { [apiKey as symbol]: api },
    },
  })
  return { queryClient, wrapper }
}

function dispose(wrapper: VueWrapper, queryClient: QueryClient) {
  wrapper.unmount()
  queryClient.clear()
}

describe('LessonPrototypePage', () => {
  it('runs the ephemeral source through the backend and exposes pending and stdout states', async () => {
    let resolveRun!: (value: unknown) => void
    const response = new Promise((resolve) => {
      resolveRun = resolve
    })
    let request: { path: string; init?: RequestInit } | undefined
    const { queryClient, wrapper } = await mountPage(async <T>(path: string, init?: RequestInit) => {
      request = { path, init }
      return response as Promise<T>
    })
    try {
      await wrapper.get('button.signal-button--forward').trigger('click')
      await flushPromises()

      expect(wrapper.get('button.signal-button--forward').attributes('disabled')).toBeDefined()
      expect(wrapper.get('.output-console').text()).toContain('RUNNING')
      expect(request?.path).toBe('/api/v1/practice/spike/run')
      expect(JSON.parse(String(request?.init?.body))).toEqual({
        source: expect.stringContaining('fmt.Println("Judge0 spike ready")'),
        stdin: '',
      })

      resolveRun({
        status: 'accepted',
        description: 'Accepted',
        stdout: 'Judge0 spike ready\n',
        stderr: '',
        compileOutput: '',
        message: '',
        time: '0.01',
      })
      await flushPromises()

      expect(wrapper.get('.output-console').text()).toContain('ACCEPTED')
      expect(wrapper.get('.output-console pre').text()).toBe('Judge0 spike ready')
      expect(wrapper.get('button.signal-button--forward').attributes('disabled')).toBeUndefined()
    } finally {
      dispose(wrapper, queryClient)
    }
  })

  it('maps a runner failure to stable Russian copy without leaking details', async () => {
    const { queryClient, wrapper } = await mountPage(async () => {
      throw new APIError(503, 'secret upstream failure', 'runner_unavailable')
    })
    try {
      await wrapper.get('button.signal-button--forward').trigger('click')
      await flushPromises()

      expect(wrapper.get('.output-console').text()).toContain(
        'Сервис запуска кода временно недоступен. Повторите позже.',
      )
      expect(wrapper.get('.output-console').text()).not.toContain('secret upstream failure')
    } finally {
      dispose(wrapper, queryClient)
    }
  })

  it('shows a stable rate-limit message without exposing transport details', async () => {
	const { queryClient, wrapper } = await mountPage(async () => {
	  throw new APIError(429, 'Too many code runs. Retry after 5 seconds.', 'practice_rate_limited')
	})
	try {
	  await wrapper.get('button.signal-button--forward').trigger('click')
	  await flushPromises()

	  expect(wrapper.get('.output-console').text()).toContain(
		'Слишком много запусков. Подождите немного и повторите.',
	  )
	  expect(wrapper.get('.output-console').text()).not.toContain('5 seconds')
	} finally {
	  dispose(wrapper, queryClient)
	}
  })
})
