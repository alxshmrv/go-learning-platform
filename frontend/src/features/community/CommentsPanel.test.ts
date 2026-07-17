import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'
import { flushPromises, mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'

import { apiKey, type APIClient } from '@/shared/api/client'

import CommentsPanel from './CommentsPanel.vue'
import CommunityModerationPanel from './CommunityModerationPanel.vue'

function queryClient() {
  return new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  })
}

describe('community panels', () => {
  it('uses stable project identity for project discussion reads and creates', async () => {
    const calls: Array<{ path: string; init?: RequestInit }> = []
    const api: APIClient = {
      json: async <T>(path: string, init?: RequestInit) => {
        calls.push({ path, init })
        if (init?.method === 'POST') {
          return {
            id: 'project-comment', targetType: 'project', targetId: 'project-1', authorName: 'Student',
            body: 'Полезный snapshot', state: 'visible', own: true, createdAt: '2026-07-17T08:00:00Z',
          } as T
        }
        return { comments: [] } as T
      },
      blob: async () => new Blob(),
    }
    const client = queryClient()
    const wrapper = mount(CommentsPanel, {
      props: { targetType: 'project', targetId: 'project-1' },
      global: { plugins: [[VueQueryPlugin, { queryClient: client }]], provide: { [apiKey as symbol]: api } },
    })
    await flushPromises()

    expect(wrapper.attributes('aria-label')).toBe('Обсуждение проекта')
    expect(calls[0].path).toBe('/api/v1/comments?targetType=project&targetId=project-1')
    await wrapper.get('textarea').setValue('Полезный snapshot')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(JSON.parse(String(calls.find((call) => call.init?.method === 'POST')?.init?.body))).toEqual({
      targetType: 'project', targetId: 'project-1', body: 'Полезный snapshot',
    })

    wrapper.unmount()
    client.clear()
  })

  it('renders tombstones without protected bodies and sends root, reply and owner-delete commands', async () => {
    const jsonCalls: Array<{ path: string; init?: RequestInit }> = []
    const blobCalls: Array<{ path: string; init?: RequestInit }> = []
    const api: APIClient = {
      json: async <T>(path: string, init?: RequestInit) => {
        jsonCalls.push({ path, init })
        if (init?.method === 'POST') {
          return { id: 'created', targetType: 'lesson', targetId: 'lesson-1', authorName: 'Student', body: 'ok', state: 'visible', own: true, createdAt: '2026-07-17T08:00:00Z' } as T
        }
        return {
          comments: [
            {
              id: 'root', targetType: 'lesson', targetId: 'lesson-1', authorName: 'Student',
              body: 'Корневой текст', state: 'visible', own: true, createdAt: '2026-07-17T08:00:00Z',
              replies: [{ id: 'reply', targetType: 'lesson', targetId: 'lesson-1', parentCommentId: 'root', authorName: 'Other', body: null, state: 'hidden', own: false, createdAt: '2026-07-17T08:01:00Z' }],
            },
            { id: 'deleted', targetType: 'lesson', targetId: 'lesson-1', authorName: 'Other', body: null, state: 'deleted', own: false, createdAt: '2026-07-17T08:02:00Z', replies: [] },
          ],
        } as T
      },
      blob: async (path, init) => { blobCalls.push({ path, init }); return new Blob() },
    }
    const client = queryClient()
    const wrapper = mount(CommentsPanel, {
      props: { targetType: 'lesson', targetId: 'lesson-1' },
      global: { plugins: [[VueQueryPlugin, { queryClient: client }]], provide: { [apiKey as symbol]: api } },
    })
    await flushPromises()

    expect(jsonCalls[0].path).toBe('/api/v1/comments?targetType=lesson&targetId=lesson-1')
    expect(wrapper.text()).toContain('Корневой текст')
    expect(wrapper.text()).toContain('Ответ скрыт модератором.')
    expect(wrapper.text()).toContain('Комментарий удалён.')
    expect(wrapper.text()).not.toContain('secret')

    await wrapper.get('form.comment-form textarea').setValue(' Новый корень ')
    await wrapper.get('form.comment-form').trigger('submit')
    await flushPromises()
    const rootCall = jsonCalls.find((call) => call.init?.method === 'POST')
    expect(rootCall?.path).toBe('/api/v1/comments')
    expect(JSON.parse(String(rootCall?.init?.body))).toEqual({ targetType: 'lesson', targetId: 'lesson-1', body: ' Новый корень ' })

    await wrapper.findAll('button').find((button) => button.text() === 'Ответить')!.trigger('click')
    await wrapper.get('form.comment-form--reply textarea').setValue('Прямой ответ')
    await wrapper.get('form.comment-form--reply').trigger('submit')
    await flushPromises()
    const replyCall = jsonCalls.filter((call) => call.init?.method === 'POST')[1]
    expect(JSON.parse(String(replyCall.init?.body))).toEqual({ targetType: 'lesson', targetId: 'lesson-1', body: 'Прямой ответ', parentCommentId: 'root' })

    await wrapper.findAll('button').find((button) => button.text() === 'Удалить')!.trigger('click')
    await flushPromises()
    expect(blobCalls).toContainEqual({ path: '/api/v1/comments/root', init: { method: 'DELETE' } })

    wrapper.unmount()
    client.clear()
  })

  it('sends admin visibility, deletion and reversible restriction commands', async () => {
    const blobCalls: Array<{ path: string; init?: RequestInit }> = []
    const api: APIClient = {
      json: async <T>() => ({ comments: [{
        id: 'comment-1', targetType: 'task', targetId: 'task-1', authorSub: 'student-sub',
        authorName: 'Student', body: 'Проверьте решение', state: 'visible', authorRestricted: false,
        createdAt: '2026-07-17T08:00:00Z',
      }] }) as T,
      blob: async (path, init) => { blobCalls.push({ path, init }); return new Blob() },
    }
    const client = queryClient()
    const wrapper = mount(CommunityModerationPanel, {
      global: { plugins: [[VueQueryPlugin, { queryClient: client }]], provide: { [apiKey as symbol]: api } },
    })
    await flushPromises()

    for (const label of ['Скрыть', 'Ограничить автора', 'Удалить']) {
      await wrapper.findAll('button').find((button) => button.text() === label)!.trigger('click')
      await flushPromises()
    }
    expect(blobCalls.map((call) => call.path)).toEqual([
      '/api/v1/admin/comments/comment-1/visibility',
      '/api/v1/admin/comment-restrictions',
      '/api/v1/admin/comments/comment-1',
    ])
    expect(JSON.parse(String(blobCalls[0].init?.body))).toEqual({ hidden: true })
    expect(JSON.parse(String(blobCalls[1].init?.body))).toEqual({ userSub: 'student-sub', restricted: true })

    wrapper.unmount()
    client.clear()
  })
})
