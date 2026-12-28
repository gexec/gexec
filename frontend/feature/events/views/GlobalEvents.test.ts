import { mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'

vi.mock('../providers/GlobalEventsProvider', () => ({
  default: {
    template: '<div data-provider="GlobalEventsProvider"><slot /></div>',
  },
}))

vi.mock('../components/GlobalEventsList', () => ({
  default: { template: '<div data-list="GlobalEventsList">list</div>' },
}))

import GlobalEvents from './GlobalEvents.vue'

describe('GlobalEvents', () => {
  it('renders the list', () => {
    const wrapper = mount(GlobalEvents)

    expect(wrapper.find('[data-list="GlobalEventsList"]').exists()).toBe(true)
  })

  it('nests the list inside its providers in order', () => {
    const wrapper = mount(GlobalEvents)

    expect(
      wrapper
        .find(
          '[data-provider="GlobalEventsProvider"] [data-list="GlobalEventsList"]'
        )
        .exists()
    ).toBe(true)
  })
})
