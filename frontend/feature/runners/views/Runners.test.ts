import { mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'

vi.mock('../providers/RunnersProvider', () => ({
  default: { template: '<div data-provider="RunnersProvider"><slot /></div>' },
}))

vi.mock('../components/RunnersList', () => ({
  default: { template: '<div data-list="RunnersList">list</div>' },
}))

import Runners from './Runners.vue'

describe('Runners', () => {
  it('renders the list', () => {
    const wrapper = mount(Runners)

    expect(wrapper.find('[data-list="RunnersList"]').exists()).toBe(true)
  })

  it('nests the list inside its providers in order', () => {
    const wrapper = mount(Runners)

    expect(
      wrapper
        .find('[data-provider="RunnersProvider"] [data-list="RunnersList"]')
        .exists()
    ).toBe(true)
  })
})
