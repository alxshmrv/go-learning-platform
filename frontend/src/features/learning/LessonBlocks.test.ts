import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'

import LessonBlocks from './LessonBlocks.vue'
import type { LessonBlock } from './api'

const blocks: LessonBlock[] = [
  {
    id: 'markdown',
    position: 0,
    kind: 'markdown',
    body: '# Заголовок',
    renderedHtml: '<h1>Заголовок</h1><p><a href="https://go.dev" rel="noopener noreferrer">Go</a></p>',
  },
  {
    id: 'code',
    position: 1,
    kind: 'code',
    title: 'main.go',
    body: 'package main',
    language: 'go',
  },
  {
    id: 'comparison',
    position: 2,
    kind: 'csharp_comparison',
    title: 'Если вы пришли из C#',
    body: 'Сравнение',
    renderedHtml: '<p>Сравнение</p>',
  },
  {
    id: 'table',
    position: 3,
    kind: 'table',
    body: '| Go | C# |',
    renderedHtml: '<table><thead><tr><th>Go</th><th>C#</th></tr></thead></table>',
  },
  {
    id: 'video',
    position: 4,
    kind: 'video',
    title: 'Разбор',
    body: '',
    videoProvider: 'youtube',
    videoId: 'dQw4w9WgXcQ',
    videoUrl: 'https://www.youtube.com/watch?v=dQw4w9WgXcQ',
    embedUrl: 'https://www.youtube-nocookie.com/embed/dQw4w9WgXcQ',
  },
]

describe('LessonBlocks', () => {
  it('renders server-sanitized lesson content and code as text', () => {
    const wrapper = mount(LessonBlocks, { props: { blocks } })

    expect(wrapper.get('h1').text()).toBe('Заголовок')
    expect(wrapper.get('a').attributes()).toMatchObject({
      href: 'https://go.dev',
      rel: 'noopener noreferrer',
    })
    expect(wrapper.get('pre').text()).toBe('package main')
    expect(wrapper.get('details').attributes('open')).toBeUndefined()
    expect(wrapper.get('table th').text()).toBe('Go')
    expect(wrapper.get('iframe').attributes()).toMatchObject({
      src: 'https://www.youtube-nocookie.com/embed/dQw4w9WgXcQ',
      sandbox: 'allow-scripts allow-same-origin allow-presentation',
      referrerpolicy: 'strict-origin-when-cross-origin',
    })
    expect(wrapper.html()).not.toContain('<iframe src="https://www.youtube.com')
  })

  it('applies the profile preference to C# comparison blocks', () => {
    const wrapper = mount(LessonBlocks, { props: { blocks, autoExpandCSharp: true } })

    expect(wrapper.get('details').attributes('open')).toBe('')
    expect(wrapper.get('summary').text()).toBe('Если вы пришли из C#')
  })

  it('renders published practice interactively by default and allows an explicit admin preview', () => {
    const practiceBlock: LessonBlock = {
      id: 'practice',
      position: 0,
      kind: 'practice',
      body: '',
      taskId: 'task-1',
      task: {
        kind: 'stdout',
        title: 'Напечатайте приветствие',
        instructions: 'Выведите строку.',
        files: [],
        hiddenChecks: [],
      },
    }
    const global = {
      stubs: {
        PracticeTask: {
          props: ['taskId'],
          template: '<div data-test="interactive-practice">{{ taskId }}</div>',
        },
        CommentsPanel: {
          props: ['targetType', 'targetId'],
          template: '<div data-test="task-comments">{{ targetType }} / {{ targetId }}</div>',
        },
      },
    }

    const published = mount(LessonBlocks, { props: { blocks: [practiceBlock] }, global })
    expect(published.get('[data-test="interactive-practice"]').text()).toBe('task-1')
    expect(published.get('[data-test="task-comments"]').text()).toBe('task / task-1')

    const preview = mount(LessonBlocks, {
      props: { blocks: [practiceBlock], interactivePractice: false },
      global,
    })
    expect(preview.find('[data-test="interactive-practice"]').exists()).toBe(false)
    expect(preview.find('[data-test="task-comments"]').exists()).toBe(false)
    expect(preview.text()).toContain('Напечатайте приветствие')
  })
})
