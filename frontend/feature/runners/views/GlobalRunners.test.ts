import { mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'

vi.mock('../providers/GlobalRunnersProvider', () => ({
  default: {
    template: '<div data-provider="GlobalRunnersProvider"><slot /></div>',
  },
}))

vi.mock('../components/GlobalRunnersList', () => ({
  default: { template: '<div data-list="GlobalRunnersList">list</div>' },
}))

import GlobalRunners from './GlobalRunners.vue'

describe('GlobalRunners', () => {
  it('renders the list', () => {
    const wrapper = mount(GlobalRunners)

    expect(wrapper.find('[data-list="GlobalRunnersList"]').exists()).toBe(true)
  })

  it('nests the list inside its providers in order', () => {
    const wrapper = mount(GlobalRunners)

    expect(
      wrapper
        .find(
          '[data-provider="GlobalRunnersProvider"] [data-list="GlobalRunnersList"]'
        )
        .exists()
    ).toBe(true)
  })
})
