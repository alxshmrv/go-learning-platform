import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { createMemoryHistory, createRouter } from 'vue-router'
import { describe, expect, it } from 'vitest'

import { platformRoutes } from '@/app/navigation'
import type { Course, LessonDocument } from '@/features/learning/api'
import { apiKey, type APIClient } from '@/shared/api/client'

import CoursePage from './CoursePage.vue'
import AdminPage from './AdminPage.vue'
import LessonPage from './LessonPage.vue'

const course: Course = {
  id: 'course-go-backend',
  slug: 'go-backend',
  title: 'Go Backend',
  sections: [
    {
      id: 'section-demo',
      title: 'Стартовая секция',
      position: 0,
      modules: [
        {
          id: 'module-demo',
          title: 'Демонстрационный модуль',
          position: 0,
          lessons: [
            {
              id: 'lesson-demo',
              slug: 'first-go-file',
              position: 0,
              title: 'Первый Go-файл',
              summary: 'Опубликованный материал',
              publishedVersionNumber: 1,
            },
          ],
        },
      ],
    },
  ],
}

const lesson: LessonDocument = {
  lessonId: 'lesson-demo',
  slug: 'first-go-file',
  versionId: 'lesson-demo-v1',
  status: 'published',
  versionNumber: 1,
  title: 'Первый Go-файл',
  summary: 'Опубликованный материал',
  blocks: [
    {
      id: 'comparison',
      position: 0,
      kind: 'csharp_comparison',
      title: 'Если вы пришли из C#',
      body: 'Сравнение',
      renderedHtml: '<p>Сравнение</p>',
    },
  ],
}

async function mountPage(
  component: typeof CoursePage | typeof LessonPage,
  path: string,
  json: APIClient['json'],
) {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { ...platformRoutes.course, component: CoursePage },
      { ...platformRoutes.lesson, component: LessonPage },
    ],
  })
  await router.push(path)
  await router.isReady()
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  })
  const api: APIClient = { json, blob: async () => new Blob() }
  const wrapper = mount(component, {
    global: {
      plugins: [router, [VueQueryPlugin, { queryClient }]],
      provide: { [apiKey as symbol]: api },
    },
  })
  return { queryClient, wrapper }
}

function dispose(wrapper: VueWrapper, queryClient: QueryClient) {
  wrapper.unmount()
  queryClient.clear()
}

describe('learning pages', () => {
  it('shows the course loading state and then links only the published lesson', async () => {
    let resolveCourse!: (value: Course) => void
    const response = new Promise<Course>((resolve) => {
      resolveCourse = resolve
    })
    const { queryClient, wrapper } = await mountPage(
      CoursePage,
      '/course',
      async <T>() => response as Promise<T>,
    )
    try {
      expect(wrapper.get('[role="status"]').text()).toContain('Загружаем опубликованный маршрут')
      resolveCourse(course)
      await flushPromises()

      expect(wrapper.get('h1').text()).toBe('Go Backend')
      expect(wrapper.text()).toContain('Первый Go-файл')
      expect(wrapper.get('a.signal-link').attributes('href')).toBe('/course/lessons/first-go-file')
    } finally {
      dispose(wrapper, queryClient)
    }
  })

  it('exposes a retryable course error without inventing successful content', async () => {
    const { queryClient, wrapper } = await mountPage(CoursePage, '/course', async () => {
      throw new Error('Course API unavailable')
    })
    try {
      await flushPromises()
      expect(wrapper.get('[role="alert"]').text()).toContain(
        'Не удалось загрузить опубликованный маршрут.',
      )
		expect(wrapper.get('[role="alert"]').text()).not.toContain('Course API unavailable')
      expect(wrapper.get('[role="alert"] button').text()).toContain('Повторить')
      expect(wrapper.find('.course-tree').exists()).toBe(false)
    } finally {
      dispose(wrapper, queryClient)
    }
  })

	it('cancels the course request when the page unmounts', async () => {
		let requestSignal: AbortSignal | undefined
		const { queryClient, wrapper } = await mountPage(
			CoursePage,
			'/course',
			async <T>(_path: string, init?: RequestInit) =>
				new Promise<T>((_resolve, reject) => {
					requestSignal = init?.signal || undefined
					requestSignal?.addEventListener('abort', () => {
						reject(new DOMException('Aborted', 'AbortError'))
					})
				}),
		)
		await flushPromises()
		expect(requestSignal?.aborted).toBe(false)

		wrapper.unmount()
		await flushPromises()
		expect(requestSignal?.aborted).toBe(true)
		queryClient.clear()
	})

  it('renders the published lesson and applies the stored C# preference', async () => {
    const { queryClient, wrapper } = await mountPage(
      LessonPage,
      '/course/lessons/first-go-file',
      async <T>(path: string) => {
        if (path === '/api/v1/profile') {
          return {
            subject: 'student-sub',
            displayName: 'Student',
            autoExpandCSharp: true,
            hasAvatar: false,
          } as T
        }
        return lesson as T
      },
    )
    try {
      await flushPromises()
      expect(wrapper.get('h1').text()).toBe('Первый Go-файл')
      expect(wrapper.get('.version-cartridge strong').text()).toBe('V1')
      expect(wrapper.get('details').attributes('open')).toBe('')
    } finally {
      dispose(wrapper, queryClient)
    }
  })
})

async function mountAdminPage(json: APIClient['json']) {
	const queryClient = new QueryClient({
		defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
	})
	const api: APIClient = { json, blob: async () => new Blob() }
	const wrapper = mount(AdminPage, {
		global: {
			plugins: [[VueQueryPlugin, { queryClient }]],
			provide: { [apiKey as symbol]: api },
			stubs: {
				AdminLessonEditor: {
					props: ['lessonId'],
					template: '<div data-testid="admin-editor">{{ lessonId }}</div>',
				},
			},
		},
	})
	return { queryClient, wrapper }
}

describe('AdminPage', () => {
	it('shows loading and then composes the editor for the first working lesson', async () => {
		let resolveCourse!: (value: Course) => void
		const pendingCourse = new Promise<Course>((resolve) => {
			resolveCourse = resolve
		})
		const { queryClient, wrapper } = await mountAdminPage(async <T>(path: string) => {
			if (path === '/api/v1/admin/course') return pendingCourse as Promise<T>
			if (path === '/api/v1/admin/session') return { subject: 'admin', roles: ['admin'] } as T
			if (path === '/health/ready') return { status: 'ready' } as T
			throw new Error(`Unexpected request: ${path}`)
		})
		try {
			expect(wrapper.get('[role="status"]').text()).toContain('Загружаем дерево курса')
			resolveCourse(course)
			await flushPromises()

			expect(wrapper.get('[data-testid="admin-editor"]').text()).toBe('lesson-demo')
			expect(wrapper.text()).toContain('Go Backend')
		} finally {
			dispose(wrapper, queryClient)
		}
	})

	it('shows a Russian retryable error and recovers on refetch', async () => {
		let courseAttempts = 0
		const { queryClient, wrapper } = await mountAdminPage(async <T>(path: string) => {
			if (path === '/api/v1/admin/course') {
				courseAttempts++
				if (courseAttempts === 1) throw new Error('database unavailable')
				return course as T
			}
			if (path === '/api/v1/admin/session') return { subject: 'admin', roles: ['admin'] } as T
			if (path === '/health/ready') return { status: 'ready' } as T
			throw new Error(`Unexpected request: ${path}`)
		})
		try {
			await flushPromises()
			expect(wrapper.get('[role="alert"]').text()).toContain('Не удалось загрузить content spine.')
			expect(wrapper.get('[role="alert"]').text()).not.toContain('database unavailable')

			await wrapper.get('[role="alert"] button').trigger('click')
			await flushPromises()
			expect(courseAttempts).toBe(2)
			expect(wrapper.get('[data-testid="admin-editor"]').text()).toBe('lesson-demo')
		} finally {
			dispose(wrapper, queryClient)
		}
	})

	it('shows an honest empty state when the content spine has no lesson', async () => {
		const emptyCourse: Course = { ...course, sections: [] }
		const { queryClient, wrapper } = await mountAdminPage(async <T>(path: string) => {
			if (path === '/api/v1/admin/course') return emptyCourse as T
			if (path === '/api/v1/admin/session') return { subject: 'admin', roles: ['admin'] } as T
			if (path === '/health/ready') return { status: 'ready' } as T
			throw new Error(`Unexpected request: ${path}`)
		})
		try {
			await flushPromises()
			expect(wrapper.get('[role="status"]').text()).toContain(
				'В content spine пока нет рабочей копии урока.',
			)
			expect(wrapper.find('[data-testid="admin-editor"]').exists()).toBe(false)
		} finally {
			dispose(wrapper, queryClient)
		}
	})
})
