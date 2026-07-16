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
  })

  it('applies the profile preference to C# comparison blocks', () => {
    const wrapper = mount(LessonBlocks, { props: { blocks, autoExpandCSharp: true } })

    expect(wrapper.get('details').attributes('open')).toBe('')
    expect(wrapper.get('summary').text()).toBe('Если вы пришли из C#')
  })
})
