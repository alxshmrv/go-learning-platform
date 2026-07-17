import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'
import { flushPromises, mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'

import { apiKey, type APIClient } from '@/shared/api/client'

import type { ProjectDetail } from './api'
import ProjectViewer from './ProjectViewer.vue'

vi.mock('./loadProjectMonaco', () => ({
  loadProjectCodeViewer: async () => ({
    props: ['content', 'path', 'language', 'snapshotId'],
    template: '<pre data-test="code-viewer">{{ snapshotId }} / {{ path }} / {{ language }}\n{{ content }}</pre>',
  }),
}))

const detail: ProjectDetail = {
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
    currentSnapshotId: 'snapshot-2',
    createdAt: '2026-07-17T08:00:00Z',
  },
  snapshot: { id: 'snapshot-2', ordinal: 2, commitSha: 'b'.repeat(40), createdAt: '2026-07-17T09:00:00Z' },
  snapshots: [
    { id: 'snapshot-2', ordinal: 2, commitSha: 'b'.repeat(40), createdAt: '2026-07-17T09:00:00Z' },
    { id: 'snapshot-1', ordinal: 1, commitSha: 'a'.repeat(40), createdAt: '2026-07-17T08:00:00Z' },
  ],
  files: [
    { path: 'README.md', size: 8, sha256: 'readme', language: 'markdown', lineCount: 1, viewable: true, readme: true },
    { path: 'cmd/api/main.go', size: 13, sha256: 'go', language: 'go', lineCount: 2, viewable: true, readme: false },
    { path: 'assets/logo.bin', size: 3, sha256: 'bin', language: 'plaintext', lineCount: 1, viewable: false, readme: false },
  ],
  annotations: [
    { id: 'project-note', kind: 'project', body: 'Start from README', createdAt: '2026-07-17T09:00:00Z' },
    { id: 'line-note', kind: 'line', snapshotId: 'snapshot-2', path: 'cmd/api/main.go', lineStart: 1, lineEnd: 2, body: 'Composition root', createdAt: '2026-07-17T09:00:00Z' },
  ],
  readmeHtml: '<h1>Safe README</h1>',
}

describe('ProjectViewer', () => {
  it('opens viewable text lazily, never requests opaque files and exposes exact history', async () => {
    const calls: string[] = []
    const api: APIClient = {
      json: async <T>(path: string) => {
        calls.push(path)
        return { path: 'cmd/api/main.go', language: 'go', content: 'package main\n', lineCount: 2 } as T
      },
      blob: async () => new Blob(),
    }
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    const wrapper = mount(ProjectViewer, {
      props: { detail },
      global: {
        plugins: [[VueQueryPlugin, { queryClient: client }]],
        provide: { [apiKey as symbol]: api },
        stubs: { RouterLink: { props: ['to'], template: '<a :data-to="JSON.stringify(to)"><slot /></a>' } },
      },
    })

    expect(wrapper.text()).toContain('Start from README')
    expect(wrapper.html()).toContain('<h1>Safe README</h1>')
    expect(wrapper.findAll('.snapshot-history a')).toHaveLength(2)

    const fileButtons = wrapper.findAll('.project-file-tree button')
    await fileButtons.find((button) => button.text().includes('logo.bin'))!.trigger('click')
    expect(wrapper.text()).toContain('не возвращается browser как text')
    expect(calls).toEqual([])

    await fileButtons.find((button) => button.text().includes('main.go'))!.trigger('click')
    await flushPromises()
    expect(calls).toEqual([
      '/api/v1/projects/project-1/snapshots/snapshot-2/file?path=cmd%2Fapi%2Fmain.go',
    ])
    expect(wrapper.get('[data-test="code-viewer"]').text()).toContain('package main')
    expect(wrapper.text()).toContain('Composition root')

    wrapper.unmount()
    client.clear()
  })
})
