import { mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'

vi.mock('@/feature/templates/providers/TemplatesProvider', () => ({
  default: {
    template: '<div data-provider="TemplatesProvider"><slot /></div>',
  },
}))

vi.mock('../providers/SchedulesProvider', () => ({
  default: {
    template: '<div data-provider="SchedulesProvider"><slot /></div>',
  },
}))

vi.mock('../components/SchedulesList', () => ({
  default: { template: '<div data-list="SchedulesList">list</div>' },
}))

import Schedules from './Schedules.vue'

describe('Schedules', () => {
  it('renders the list', () => {
    const wrapper = mount(Schedules)

    expect(wrapper.find('[data-list="SchedulesList"]').exists()).toBe(true)
  })

  it('nests the list inside its providers in order', () => {
    const wrapper = mount(Schedules)

    expect(
      wrapper
        .find(
          '[data-provider="TemplatesProvider"] [data-provider="SchedulesProvider"] [data-list="SchedulesList"]'
        )
        .exists()
    ).toBe(true)
  })
})
