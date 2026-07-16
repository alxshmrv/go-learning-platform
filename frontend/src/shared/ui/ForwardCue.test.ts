import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'

import ForwardCue from './ForwardCue.vue'

describe('ForwardCue', () => {
  it.each(['round', 'chip', 'segment'] as const)(
    'renders the %s cue with the shared vector chevron',
    (surface) => {
      const wrapper = mount(ForwardCue, { props: { surface } })

      expect(wrapper.attributes('aria-hidden')).toBe('true')
      expect(wrapper.text()).toBe('')
      expect(wrapper.get('svg').attributes('focusable')).toBe('false')
      expect(wrapper.get('path').attributes('d')).toMatch(/\S/)
    },
  )
})
