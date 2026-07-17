import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'

import ProjectAnnotationPanel from '@/features/projects/ProjectAnnotationPanel.vue'
import type { ProjectDetail, ProjectSummary } from '@/features/projects/api'
import { apiKey, type APIClient } from '@/shared/api/client'

import AdminProjectsPage from './AdminProjectsPage.vue'
import ProjectsPage from './ProjectsPage.vue'

const summary: ProjectSummary = {
  project: {
    id: 'project-1',
    title: 'HTTP service',
    description: 'Reference implementation',
    difficulty: 'intermediate',
    topics: ['HTTP'],
    technologies: ['PostgreSQL'],
    practices: ['Testing'],
    sourceKind: 'github',
    sourceUrl: 'https://github.com/acme/service',
    currentSnapshotId: 'snapshot-1',
    createdAt: '2026-07-17T08:00:00Z',
  },
  snapshot: {
    id: 'snapshot-1',
    ordinal: 1,
    commitSha: 'a'.repeat(40),
    createdAt: '2026-07-17T08:00:00Z',
  },
}

const detail: ProjectDetail = {
  ...summary,
  snapshots: [summary.snapshot],
  files: [
    { path: 'main.go', size: 12, sha256: 'hash', language: 'go', lineCount: 3, viewable: true, readme: false },
  ],
  annotations: [
    { id: 'annotation-old', kind: 'project', body: 'Existing note', createdAt: '2026-07-17T08:00:00Z' },
  ],
  readmeHtml: '',
}

function client() {
  return new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  })
}

function mountWithAPI(component: typeof ProjectsPage | typeof AdminProjectsPage | typeof ProjectAnnotationPanel, api: APIClient, props = {}) {
  const queryClient = client()
  const wrapper = mount(component, {
    props,
    global: {
      plugins: [[VueQueryPlugin, { queryClient }]],
      provide: { [apiKey as symbol]: api },
      stubs: {
        RouterLink: { props: ['to'], template: '<a :data-to="JSON.stringify(to)"><slot /></a>' },
      },
    },
  })
  return { queryClient, wrapper }
}

function dispose(wrapper: VueWrapper, queryClient: QueryClient) {
  wrapper.unmount()
  queryClient.clear()
}

function control(wrapper: VueWrapper, label: string) {
  const match = wrapper.findAll('label').find((entry) => entry.text().startsWith(label))
  if (!match) throw new Error(`Missing control ${label}`)
  return match.find('input, textarea, select')
}

describe('project pages', () => {
  it('applies server-owned catalog search/filter parameters and renders immutable snapshot cards', async () => {
    const calls: string[] = []
    const api: APIClient = {
      json: async <T>(path: string) => {
        calls.push(path)
        return { projects: [summary] } as T
      },
      blob: async () => new Blob(),
    }
    const { queryClient, wrapper } = mountWithAPI(ProjectsPage, api)
    try {
      await flushPromises()
      expect(wrapper.text()).toContain('HTTP service')
      expect(wrapper.text()).toContain('SNAPSHOT')
      expect(wrapper.get('.project-card__open').attributes('data-to')).toContain('project-1')

      await control(wrapper, 'ПОИСК').setValue(' HTTP API ')
      await control(wrapper, 'СЛОЖНОСТЬ').setValue('intermediate')
      await control(wrapper, 'ТЕМА').setValue('web')
      await control(wrapper, 'ТЕХНОЛОГИЯ').setValue('PostgreSQL')
      await control(wrapper, 'ПРАКТИКА').setValue('Testing')
      await wrapper.get('form[role="search"]').trigger('submit')
      await flushPromises()

      expect(calls.at(-1)).toBe('/api/v1/projects?query=HTTP+API&difficulty=intermediate&topic=web&technology=PostgreSQL&practice=Testing')
    } finally {
      dispose(wrapper, queryClient)
    }
  })

  it('submits a canonical GitHub import with normalized metadata and exposes the new snapshot', async () => {
    const calls: Array<{ path: string; init?: RequestInit }> = []
    const api: APIClient = {
      json: async <T>(path: string, init?: RequestInit) => {
        calls.push({ path, init })
        if (init?.method === 'POST') return detail as T
        return { projects: [summary] } as T
      },
      blob: async () => new Blob(),
    }
    const { queryClient, wrapper } = mountWithAPI(AdminProjectsPage, api)
    try {
      await flushPromises()
      await control(wrapper, 'SOURCE').setValue('github')
      await control(wrapper, 'TITLE').setValue('Reference API')
      await control(wrapper, 'DESCRIPTION').setValue('Bounded source')
      await control(wrapper, 'DIFFICULTY').setValue('advanced')
      await control(wrapper, 'TOPICS').setValue(' Go, HTTP, Go ')
      await control(wrapper, 'TECHNOLOGIES').setValue('PostgreSQL, Docker')
      await control(wrapper, 'PRACTICES').setValue('Testing')
      await control(wrapper, 'PUBLIC GITHUB URL').setValue('https://github.com/acme/service.git')
      await wrapper.get('.project-import-form').trigger('submit')
      await flushPromises()

      const importCall = calls.find((call) => call.path.endsWith('/import/github'))
      expect(importCall?.path).toBe('/api/v1/admin/projects/import/github')
      expect(JSON.parse(String(importCall?.init?.body))).toEqual({
        title: 'Reference API',
        description: 'Bounded source',
        difficulty: 'advanced',
        topics: ['Go', 'HTTP'],
        technologies: ['PostgreSQL', 'Docker'],
        practices: ['Testing'],
        sourceUrl: 'https://github.com/acme/service.git',
      })
      expect(wrapper.get('.project-import-success').text()).toContain('SNAPSHOT #1 СОХРАНЁН')

      await wrapper.findAll('button').find((button) => button.text() === 'REFRESH')!.trigger('click')
      await flushPromises()
      expect(calls.some((call) => call.path === '/api/v1/admin/projects/project-1/refresh' && call.init?.method === 'POST')).toBe(true)
    } finally {
      dispose(wrapper, queryClient)
    }
  })

  it('creates exact line annotations and deletes existing annotations through admin endpoints', async () => {
    const jsonCalls: Array<{ path: string; init?: RequestInit }> = []
    const blobCalls: Array<{ path: string; init?: RequestInit }> = []
    const api: APIClient = {
      json: async <T>(path: string, init?: RequestInit) => {
        jsonCalls.push({ path, init })
        return { id: 'annotation-new', kind: 'line', body: 'Composition root', createdAt: '2026-07-17T09:00:00Z' } as T
      },
      blob: async (path, init) => {
        blobCalls.push({ path, init })
        return new Blob()
      },
    }
    const { queryClient, wrapper } = mountWithAPI(ProjectAnnotationPanel, api, { detail })
    try {
      await flushPromises()
      await control(wrapper, 'TARGET').setValue('line')
      await control(wrapper, 'LINE START').setValue('2')
      await control(wrapper, 'LINE END').setValue('3')
      await control(wrapper, 'PLAIN TEXT').setValue('Composition root')
      await wrapper.get('.project-annotation-console form').trigger('submit')
      await flushPromises()

      expect(jsonCalls[0].path).toBe('/api/v1/admin/projects/project-1/annotations')
      expect(JSON.parse(String(jsonCalls[0].init?.body))).toEqual({
        kind: 'line',
        body: 'Composition root',
        snapshotId: 'snapshot-1',
        path: 'main.go',
        lineStart: 2,
        lineEnd: 3,
      })

      await wrapper.get('.project-annotation-admin-list button').trigger('click')
      await flushPromises()
      expect(blobCalls).toEqual([{
        path: '/api/v1/admin/projects/project-1/annotations/annotation-old',
        init: { method: 'DELETE' },
      }])
    } finally {
      dispose(wrapper, queryClient)
    }
  })
})
