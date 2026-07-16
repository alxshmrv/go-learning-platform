import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'
import { flushPromises, mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'

import { APIError, apiKey, type APIClient } from '@/shared/api/client'

import AdminLessonEditor from './AdminLessonEditor.vue'
import {
  learningQueryKeys,
  type LessonDocument,
  type PublishLessonResult,
  type UpdateLessonDraftInput,
} from './api'

function initialDraft(): LessonDocument {
  return {
    lessonId: 'lesson-demo',
    slug: 'first-go-file',
    versionId: 'lesson-demo-working',
    status: 'draft',
    publishedVersionNumber: 1,
    revision: 1,
    title: 'Первый Go-файл',
    summary: 'Demo',
    blocks: [
      { id: 'block-1', position: 0, kind: 'markdown', body: 'Исходный текст' },
      { id: 'block-2', position: 1, kind: 'code', body: 'package main', language: 'go' },
    ],
  }
}

async function mountEditor(options: {
  onUpdate?: (input: UpdateLessonDraftInput) => Promise<LessonDocument>
  onPreview?: (expectedRevision: number) => Promise<LessonDocument>
  onPublish?: (expectedRevision: number) => Promise<PublishLessonResult>
} = {}) {
  let draft = initialDraft()
  const requests: Array<{ path: string; init?: RequestInit }> = []
  const api: APIClient = {
    json: async <T>(path: string, init?: RequestInit) => {
      requests.push({ path, init })
      if (!init?.method) return structuredClone(draft) as T
      if (path.endsWith('/draft') && init.method === 'PUT') {
        const input = JSON.parse(String(init.body)) as UpdateLessonDraftInput
        if (options.onUpdate) return (await options.onUpdate(input)) as T
        draft = {
          ...draft,
          status: 'draft',
          revision: draft.revision! + 1,
          title: input.title,
          summary: input.summary,
          blocks: input.blocks.map((block, index) => ({ ...block, id: `saved-${index}`, position: index })),
        }
        return structuredClone(draft) as T
      }
      if (path.endsWith('/preview')) {
        const input = JSON.parse(String(init.body)) as { expectedRevision: number }
        if (options.onPreview) return (await options.onPreview(input.expectedRevision)) as T
        draft = {
          ...draft,
          status: 'preview',
          revision: draft.revision! + 1,
          blocks: draft.blocks.map((block) => ({
            ...block,
            renderedHtml: block.kind === 'code' ? undefined : `<p>${block.body}</p>`,
          })),
        }
        return structuredClone(draft) as T
      }
      if (path.endsWith('/publish')) {
        const input = JSON.parse(String(init.body)) as { expectedRevision: number }
        if (options.onPublish) return (await options.onPublish(input.expectedRevision)) as T
        const publishedLesson: LessonDocument = {
          ...draft,
          versionId: 'lesson-demo-v2',
          status: 'published',
          versionNumber: 2,
          revision: undefined,
        }
        draft = { ...draft, status: 'draft', revision: draft.revision! + 1, publishedVersionNumber: 2 }
        return { publishedLesson, workingDraft: structuredClone(draft) } as T
      }
      throw new Error(`Unexpected request: ${path}`)
    },
    blob: async () => new Blob(),
  }
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  })
  const wrapper = mount(AdminLessonEditor, {
    props: { lessonId: 'lesson-demo' },
    global: {
      plugins: [[VueQueryPlugin, { queryClient }]],
      provide: { [apiKey as symbol]: api },
    },
  })
  await flushPromises()
  return {
    queryClient,
    requests,
    setServerDraft: (nextDraft: LessonDocument) => {
      draft = structuredClone(nextDraft)
    },
    wrapper,
  }
}

describe('AdminLessonEditor', () => {
  it('preserves a dirty local title during a background cache update and saves with revision', async () => {
    const { queryClient, requests, wrapper } = await mountEditor()
    try {
      const title = wrapper.get<HTMLInputElement>('.admin-editor__metadata input')
      await title.setValue('Несохранённый заголовок')

      queryClient.setQueryData(learningQueryKeys.draft('lesson-demo'), {
        ...initialDraft(),
        title: 'Фоновое значение',
      })
      await flushPromises()
      expect(title.element.value).toBe('Несохранённый заголовок')

      await wrapper.get('form').trigger('submit')
      await flushPromises()

      const update = requests.find((request) => request.init?.method === 'PUT')
      const body = JSON.parse(String(update?.init?.body)) as UpdateLessonDraftInput
      expect(body).toMatchObject({ expectedRevision: 1, title: 'Несохранённый заголовок' })
      expect(wrapper.text()).toContain('Черновик сохранён.')
      expect(wrapper.text()).toContain('REV 2')
    } finally {
      wrapper.unmount()
      queryClient.clear()
    }
  })

  it('enforces save then preview then publish through observable controls', async () => {
    const { queryClient, wrapper } = await mountEditor()
    try {
      const buttons = () => wrapper.findAll('button')
      const byText = (text: string) => buttons().find((button) => button.text().includes(text))!

      expect(byText('Открыть preview').attributes('disabled')).toBeUndefined()
      expect(byText('Опубликовать').attributes('disabled')).toBeDefined()

      await byText('Открыть preview').trigger('click')
      await flushPromises()
      expect(wrapper.text()).toContain('Preview готов.')
      expect(wrapper.get('.version-cartridge strong').text()).toBe('PREVIEW')
      expect(byText('Опубликовать').attributes('disabled')).toBeUndefined()

      await byText('Опубликовать').trigger('click')
      await flushPromises()
      expect(wrapper.text()).toContain('Опубликована версия 2.')
      expect(wrapper.get('.version-cartridge strong').text()).toBe('DRAFT')
      expect(byText('Опубликовать').attributes('disabled')).toBeDefined()
    } finally {
      wrapper.unmount()
      queryClient.clear()
    }
  })

  it('disables transition controls while a draft save is pending', async () => {
    let resolveUpdate!: (draft: LessonDocument) => void
    const update = new Promise<LessonDocument>((resolve) => {
      resolveUpdate = resolve
    })
    const { queryClient, wrapper } = await mountEditor({ onUpdate: async () => update })
    try {
      await wrapper.get<HTMLInputElement>('.admin-editor__metadata input').setValue('Ожидает сервер')
      void wrapper.get('form').trigger('submit')
      await flushPromises()

      const actions = wrapper.get('.admin-editor__actions')
      expect(actions.get<HTMLButtonElement>('button[type="submit"]').element.disabled).toBe(true)
      expect(actions.findAll<HTMLButtonElement>('button').every((button) => button.element.disabled)).toBe(true)

      resolveUpdate({ ...initialDraft(), revision: 2, title: 'Ожидает сервер' })
      await flushPromises()
      expect(wrapper.text()).toContain('Черновик сохранён.')
    } finally {
      wrapper.unmount()
      queryClient.clear()
    }
  })

  it('keeps a conflicting local draft and offers an explicit reload of the current revision', async () => {
    const { queryClient, setServerDraft, wrapper } = await mountEditor({
      onUpdate: async () => {
        throw new APIError(409, 'lesson draft was changed by another request', 'lesson_revision_conflict')
      },
    })
    try {
      const title = wrapper.get<HTMLInputElement>('.admin-editor__metadata input')
      await title.setValue('Несохранённая версия')
      await wrapper.get('form').trigger('submit')
      await flushPromises()

      expect(title.element.value).toBe('Несохранённая версия')
      expect(wrapper.get('[role="alert"]').text()).toContain(
        'Черновик уже изменён другим запросом. Загрузите актуальную версию.',
      )
      expect(wrapper.get<HTMLButtonElement>('button[type="submit"]').element.disabled).toBe(true)

      setServerDraft({ ...initialDraft(), revision: 2, title: 'Актуальная серверная версия' })
      await wrapper.get('[role="alert"] button').trigger('click')
      await flushPromises()

      expect(title.element.value).toBe('Актуальная серверная версия')
      expect(wrapper.text()).toContain('REV 2')
      expect(wrapper.find('[role="alert"]').exists()).toBe(false)
    } finally {
      wrapper.unmount()
      queryClient.clear()
    }
  })

  it('clears an earlier transition failure after a later operation succeeds', async () => {
    const { queryClient, wrapper } = await mountEditor({
      onPreview: async () => {
        throw new APIError(409, 'lesson must be previewed before publishing', 'lesson_state_conflict')
      },
    })
    try {
      const byText = (text: string) =>
        wrapper.findAll('button').find((button) => button.text().includes(text))!

      await byText('Открыть preview').trigger('click')
      await flushPromises()
      expect(wrapper.get('[role="alert"]').text()).toContain(
        'Сначала откройте актуальный preview, затем повторите публикацию.',
      )

      await wrapper.get<HTMLInputElement>('.admin-editor__metadata input').setValue('После ошибки')
      await wrapper.get('form').trigger('submit')
      await flushPromises()

      expect(wrapper.find('[role="alert"]').exists()).toBe(false)
      expect(wrapper.text()).toContain('Черновик сохранён.')
    } finally {
      wrapper.unmount()
      queryClient.clear()
    }
  })

  it('clears fields that do not belong to a newly selected block type', async () => {
    const { queryClient, requests, wrapper } = await mountEditor()
    try {
      const typeSelects = wrapper.findAll<HTMLSelectElement>('select[aria-label="Тип блока"]')
      await typeSelects[1]!.setValue('markdown')
      await wrapper.get('form').trigger('submit')
      await flushPromises()

      const update = requests.find((request) => request.init?.method === 'PUT')
      const body = JSON.parse(String(update?.init?.body)) as UpdateLessonDraftInput
      expect(body.blocks[1]).toEqual({ kind: 'markdown', body: 'package main' })
      expect(wrapper.text()).toContain('Черновик сохранён.')
    } finally {
      wrapper.unmount()
      queryClient.clear()
    }
  })
})
