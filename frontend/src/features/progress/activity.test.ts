import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'
import { flushPromises, mount } from '@vue/test-utils'
import { defineComponent } from 'vue'
import { afterEach, describe, expect, it, vi } from 'vitest'

import { apiKey, type APIClient } from '@/shared/api/client'

import type { ProgressOverview } from './api'
import {
  activityHeartbeatIntervalMs,
  activityLevel,
  formatActiveTime,
  recentInteractionWindowMs,
  sampledActiveSeconds,
  useLearningActivityHeartbeat,
} from './activity'

const HeartbeatHarness = defineComponent({
  setup() {
    useLearningActivityHeartbeat()
  },
  template: '<div>activity</div>',
})

const heartbeatOverview = {
  courseId: 'course',
  courseSlug: 'course',
  courseTitle: 'Course',
  aggregate: { status: 'not_started', progressPercent: 0, completedLessons: 0, totalLessons: 1 },
  tasks: {
    required: 0,
    completed: 0,
    inProgress: 0,
    attempts: 0,
    completedIndependently: 0,
    completedAfterSolution: 0,
  },
  activity: {
    totalActiveSeconds: 0,
    lastActivityAt: null,
    currentStreakDays: 1,
    longestStreakDays: 1,
    todayActive: true,
    calendar: [],
  },
  achievements: [],
  sections: [],
  recommended: null,
} satisfies ProgressOverview

afterEach(() => {
  vi.useRealTimers()
  Reflect.deleteProperty(document, 'visibilityState')
})

describe('learning activity', () => {
  it('calculates only a visible recent bounded sample', () => {
    expect(sampledActiveSeconds(30_000, 0, 0, true)).toBe(30)
    expect(sampledActiveSeconds(75_000, 0, 0, true)).toBe(60)
    expect(sampledActiveSeconds(30_000, 0, 0, false)).toBe(0)
    expect(sampledActiveSeconds(recentInteractionWindowMs + 1, 0, 0, true)).toBe(0)
    expect(formatActiveTime(0)).toBe('0 мин')
    expect(formatActiveTime(30)).toBe('<1 мин')
    expect(formatActiveTime(3720)).toBe('1 ч 2 мин')
    expect([0, 1, 2, 3].map((level) => activityLevel([0, 60, 900, 1800][level]))).toEqual([
      0, 1, 2, 3,
    ])
  })

  it('owns one heartbeat timer, pauses hidden and idle time, resumes, and cleans up', async () => {
    vi.useFakeTimers()
    Object.defineProperty(document, 'visibilityState', { configurable: true, value: 'visible' })
    const calls: Array<{ path: string; body: { activeSeconds: number; timezoneOffsetMinutes: number } }> = []
    const api: APIClient = {
      json: async <T>(path: string, init?: RequestInit) => {
        calls.push({ path, body: JSON.parse(String(init?.body)) as (typeof calls)[number]['body'] })
        return heartbeatOverview as T
      },
      blob: async () => new Blob(),
    }
    const queryClient = new QueryClient({
      defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
    })
    const wrapper = mount(HeartbeatHarness, {
      global: {
        plugins: [[VueQueryPlugin, { queryClient }]],
        provide: { [apiKey as symbol]: api },
      },
    })
    await flushPromises()
    expect(calls).toHaveLength(1)
    expect(calls[0].path).toBe('/api/v1/progress/activity/heartbeat')
    expect(calls[0].body.activeSeconds).toBe(0)

    await vi.advanceTimersByTimeAsync(activityHeartbeatIntervalMs)
    await flushPromises()
    expect(calls.at(-1)?.body.activeSeconds).toBe(30)

    Object.defineProperty(document, 'visibilityState', { configurable: true, value: 'hidden' })
    document.dispatchEvent(new Event('visibilitychange'))
    const beforeHidden = calls.length
    await vi.advanceTimersByTimeAsync(activityHeartbeatIntervalMs)
    await flushPromises()
    expect(calls).toHaveLength(beforeHidden)

    Object.defineProperty(document, 'visibilityState', { configurable: true, value: 'visible' })
    document.dispatchEvent(new Event('visibilitychange'))
    await flushPromises()
    expect(calls.at(-1)?.body.activeSeconds).toBe(0)

    for (let index = 0; index < 4; index += 1) {
      await vi.advanceTimersByTimeAsync(activityHeartbeatIntervalMs)
      await flushPromises()
    }
    const afterIdle = calls.length
    await vi.advanceTimersByTimeAsync(activityHeartbeatIntervalMs)
    await flushPromises()
    expect(calls).toHaveLength(afterIdle)

    document.dispatchEvent(new Event('pointerdown'))
    await vi.advanceTimersByTimeAsync(activityHeartbeatIntervalMs)
    await flushPromises()
    expect(calls.at(-1)?.body.activeSeconds).toBe(30)

    wrapper.unmount()
    const afterUnmount = calls.length
    await vi.advanceTimersByTimeAsync(activityHeartbeatIntervalMs * 2)
    expect(calls).toHaveLength(afterUnmount)
    queryClient.clear()
  })

  it('flushes the visible tail on hide and restores a failed bounded sample', async () => {
    vi.useFakeTimers()
    Object.defineProperty(document, 'visibilityState', { configurable: true, value: 'visible' })
    const activeSeconds: number[] = []
    let failNext = false
    const api: APIClient = {
      json: async <T>(_path: string, init?: RequestInit) => {
        const body = JSON.parse(String(init?.body)) as { activeSeconds: number }
        activeSeconds.push(body.activeSeconds)
        if (failNext) {
          failNext = false
          throw new Error('temporary heartbeat failure')
        }
        return heartbeatOverview as T
      },
      blob: async () => new Blob(),
    }
    const queryClient = new QueryClient({
      defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
    })
    const wrapper = mount(HeartbeatHarness, {
      global: {
        plugins: [[VueQueryPlugin, { queryClient }]],
        provide: { [apiKey as symbol]: api },
      },
    })
    await flushPromises()

    await vi.advanceTimersByTimeAsync(10_000)
    Object.defineProperty(document, 'visibilityState', { configurable: true, value: 'hidden' })
    document.dispatchEvent(new Event('visibilitychange'))
    await flushPromises()
    expect(activeSeconds).toEqual([0, 10])

    Object.defineProperty(document, 'visibilityState', { configurable: true, value: 'visible' })
    document.dispatchEvent(new Event('visibilitychange'))
    await flushPromises()
    expect(activeSeconds.at(-1)).toBe(0)

    failNext = true
    await vi.advanceTimersByTimeAsync(activityHeartbeatIntervalMs)
    await flushPromises()
    expect(activeSeconds.at(-1)).toBe(20)

    await vi.advanceTimersByTimeAsync(activityHeartbeatIntervalMs)
    await flushPromises()
    expect(activeSeconds.at(-1)).toBe(50)

    wrapper.unmount()
    queryClient.clear()
  })
})
