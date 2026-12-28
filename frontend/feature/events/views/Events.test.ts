import { mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'

vi.mock('../providers/EventsProvider', () => ({
  default: { template: '<div data-provider="EventsProvider"><slot /></div>' },
}))

vi.mock('../components/EventsList', () => ({
  default: { template: '<div data-list="EventsList">list</div>' },
}))

import Events from './Events.vue'

describe('Events', () => {
  it('renders the list', () => {
    const wrapper = mount(Events)

    expect(wrapper.find('[data-list="EventsList"]').exists()).toBe(true)
  })

  it('nests the list inside its providers in order', () => {
    const wrapper = mount(Events)

    expect(
      wrapper
        .find('[data-provider="EventsProvider"] [data-list="EventsList"]')
        .exists()
    ).toBe(true)
  })
})
