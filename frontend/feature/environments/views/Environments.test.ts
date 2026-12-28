import { mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'

vi.mock('../providers/EnvironmentsProvider', () => ({
  default: {
    template: '<div data-provider="EnvironmentsProvider"><slot /></div>',
  },
}))

vi.mock('../components/EnvironmentsList', () => ({
  default: { template: '<div data-list="EnvironmentsList">list</div>' },
}))

import Environments from './Environments.vue'

describe('Environments', () => {
  it('renders the list', () => {
    const wrapper = mount(Environments)

    expect(wrapper.find('[data-list="EnvironmentsList"]').exists()).toBe(true)
  })

  it('nests the list inside its providers in order', () => {
    const wrapper = mount(Environments)

    expect(
      wrapper
        .find(
          '[data-provider="EnvironmentsProvider"] [data-list="EnvironmentsList"]'
        )
        .exists()
    ).toBe(true)
  })
})
