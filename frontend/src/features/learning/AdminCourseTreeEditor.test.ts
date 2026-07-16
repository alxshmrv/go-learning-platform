import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'
import { flushPromises, mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'

import { APIError, apiKey, type APIClient } from '@/shared/api/client'

import AdminCourseTreeEditor from './AdminCourseTreeEditor.vue'
import type { Course, CourseTreeInput } from './api'

function course(revision = 3): Course {
  return {
    id: 'course',
    slug: 'go-backend',
    title: 'Go Backend',
    revision,
    sections: [
      {
        id: 'section-a',
        title: 'Раздел A',
        position: 0,
        modules: [
          {
            id: 'module-a',
            title: 'Модуль A',
            position: 0,
            lessons: [
              { id: 'lesson-a', slug: 'lesson-a', title: 'Урок A', summary: '', position: 0 },
            ],
          },
        ],
      },
      { id: 'section-b', title: 'Раздел B', position: 1, modules: [] },
    ],
  }
}

async function mountTree(options: { conflict?: boolean; onUpdate?: (input: CourseTreeInput) => Promise<Course> } = {}) {
  const requests: CourseTreeInput[] = []
  const api: APIClient = {
    json: async <T>(_path: string, init?: RequestInit) => {
      const input = JSON.parse(String(init?.body)) as CourseTreeInput
      requests.push(input)
      if (options.onUpdate) return (await options.onUpdate(input)) as T
      if (options.conflict) {
        throw new APIError(409, 'course changed', 'course_revision_conflict')
      }
      return {
        ...course(input.expectedRevision + 1),
        title: input.title,
        sections: input.sections.map((section, sectionIndex) => ({
          ...section,
          id: section.id || `section-new-${sectionIndex}`,
          position: sectionIndex,
          modules: section.modules.map((module, moduleIndex) => ({
            ...module,
            id: module.id || `module-new-${moduleIndex}`,
            position: moduleIndex,
            lessons: module.lessons.map((lesson, lessonIndex) => ({
              ...lesson,
              id: lesson.id || `lesson-new-${lessonIndex}`,
              position: lessonIndex,
            })),
          })),
        })),
      } as T
    },
    blob: async () => new Blob(),
  }
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  })
  const wrapper = mount(AdminCourseTreeEditor, {
    props: { course: course() },
    global: {
      plugins: [[VueQueryPlugin, { queryClient }]],
      provide: { [apiKey as symbol]: api },
    },
  })
  await flushPromises()
  return { queryClient, requests, wrapper }
}

describe('AdminCourseTreeEditor', () => {
  it('saves reorder, move, and create operations as one optimistic command', async () => {
    const { queryClient, requests, wrapper } = await mountTree()
    try {
      const firstSection = wrapper.findAll('.admin-tree-section')[0]!
      const moveSectionDown = firstSection.findAll('button').find((button) => button.text() === 'НИЖЕ')!
      await moveSectionDown.trigger('click')

      await wrapper.get<HTMLSelectElement>('.admin-tree-module select').setValue('section-b')
      await wrapper.get('.admin-tree-module .admin-tree-add').trigger('click')
      await wrapper.get<HTMLInputElement>('.admin-tree-editor__course input').setValue('Go Backend 2B')
      await wrapper.get('form').trigger('submit')
      await flushPromises()

      expect(requests).toHaveLength(1)
      expect(requests[0]).toMatchObject({ expectedRevision: 3, title: 'Go Backend 2B' })
      expect(requests[0]!.sections.map((section) => section.id)).toEqual(['section-b', 'section-a'])
      expect(requests[0]!.sections[0]!.modules[0]!.id).toBe('module-a')
      expect(requests[0]!.sections[0]!.modules[0]!.lessons).toHaveLength(2)
      expect(requests[0]!.sections[1]!.modules).toEqual([])
      expect(wrapper.text()).toContain('Дерево курса сохранено.')
      expect(wrapper.text()).toContain('rev 4')
    } finally {
      wrapper.unmount()
      queryClient.clear()
    }
  })

  it('keeps local changes on conflict and applies the explicitly reloaded tree', async () => {
    const { queryClient, wrapper } = await mountTree({ conflict: true })
    try {
      const title = wrapper.get<HTMLInputElement>('.admin-tree-editor__course input')
      await title.setValue('Локальное дерево')
      await wrapper.get('form').trigger('submit')
      await flushPromises()

      expect(title.element.value).toBe('Локальное дерево')
      expect(wrapper.get('[role="alert"]').text()).toContain('Дерево курса уже изменено')
      expect(wrapper.get<HTMLButtonElement>('button[type="submit"]').element.disabled).toBe(true)

      await wrapper.get('[role="alert"] button').trigger('click')
      expect(wrapper.emitted('reload')).toHaveLength(1)
      await wrapper.setProps({ course: { ...course(4), title: 'Актуальное дерево' } })
      await flushPromises()

      expect(title.element.value).toBe('Актуальное дерево')
      expect(wrapper.text()).toContain('rev 4')
      expect(wrapper.find('[role="alert"]').exists()).toBe(false)
    } finally {
      wrapper.unmount()
      queryClient.clear()
    }
  })

  it('locks the tree command fields while the optimistic save is pending', async () => {
    let resolveUpdate!: (value: Course) => void
    const pending = new Promise<Course>((resolve) => {
      resolveUpdate = resolve
    })
    const { queryClient, wrapper } = await mountTree({ onUpdate: async () => pending })
    try {
      const title = wrapper.get<HTMLInputElement>('.admin-tree-editor__course input')
      await title.setValue('Ожидает сервер')
      void wrapper.get('form').trigger('submit')
      await flushPromises()

      expect(wrapper.get<HTMLFieldSetElement>('.admin-tree-editor__fields').element.disabled).toBe(true)
      expect(title.element.matches(':disabled')).toBe(true)

      resolveUpdate({ ...course(4), title: 'Ожидает сервер' })
      await flushPromises()
      expect(wrapper.text()).toContain('Дерево курса сохранено.')
    } finally {
      wrapper.unmount()
      queryClient.clear()
    }
  })
})
