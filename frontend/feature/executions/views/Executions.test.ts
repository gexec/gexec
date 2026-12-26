import { mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'

vi.mock('@/feature/templates/providers/TemplatesProvider', () => ({
  default: {
    template: '<div data-provider="TemplatesProvider"><slot /></div>',
  },
}))

vi.mock('../providers/ExecutionsProvider', () => ({
  default: {
    template: '<div data-provider="ExecutionsProvider"><slot /></div>',
  },
}))

vi.mock('../components/ExecutionsList', () => ({
  default: { template: '<div data-list="ExecutionsList">list</div>' },
}))

import Executions from './Executions.vue'

describe('Executions', () => {
  it('renders the list', () => {
    const wrapper = mount(Executions)

    expect(wrapper.find('[data-list="ExecutionsList"]').exists()).toBe(true)
  })

  it('nests the list inside its providers in order', () => {
    const wrapper = mount(Executions)

    expect(
      wrapper
        .find(
          '[data-provider="TemplatesProvider"] [data-provider="ExecutionsProvider"] [data-list="ExecutionsList"]'
        )
        .exists()
    ).toBe(true)
  })
})
