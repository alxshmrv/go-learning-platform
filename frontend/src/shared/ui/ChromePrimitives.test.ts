import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'

import ChromeIcon from './ChromeIcon.vue'
import PageTitlePlate from './PageTitlePlate.vue'
import StatusLight from './StatusLight.vue'

const iconNames = [
  'activity',
  'admin',
  'comments',
  'course',
  'error',
  'home',
  'info',
  'panel',
  'play',
  'practice',
  'profile',
  'projects',
  'search',
  'theory',
] as const

describe('ChromeIcon', () => {
  it.each(iconNames)('renders %s through the shared vector vocabulary', (name) => {
    const wrapper = mount(ChromeIcon, { props: { name } })

    expect(wrapper.attributes('aria-hidden')).toBe('true')
    expect(wrapper.text()).toBe('')
    expect(wrapper.get('svg').attributes('focusable')).toBe('false')
    expect(wrapper.findAll('path').length).toBeGreaterThan(0)
  })
})

describe('PageTitlePlate', () => {
  it('owns the shared title and decorative mascot semantics', () => {
    const wrapper = mount(PageTitlePlate, {
      props: {
        eyebrow: 'COURSE MAP // 00',
        title: 'Учебный маршрут',
        description: 'Описание маршрута',
        mascotSrc: '/mascot.png',
        mascotPlacement: 'course',
      },
      slots: { aside: '<span class="aside-probe">000</span>' },
    })

    expect(wrapper.get('h1').text()).toBe('Учебный маршрут')
    expect(wrapper.get('.page-title-plate__description').text()).toBe('Описание маршрута')
    expect(wrapper.get('img').attributes()).toMatchObject({ alt: '', 'aria-hidden': 'true' })
    expect(wrapper.get('.aside-probe').text()).toBe('000')
  })
})

describe('StatusLight', () => {
  it.each(['ready', 'idle', 'error'] as const)('renders the %s semantic tone', (tone) => {
    const wrapper = mount(StatusLight, { props: { tone } })

    expect(wrapper.attributes('aria-hidden')).toBe('true')
    expect(wrapper.classes()).toContain(`status-light--${tone}`)
  })
})
