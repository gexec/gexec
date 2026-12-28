import { mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'

vi.mock('@/feature/credentials/providers/CredentialsProvider', () => ({
  default: {
    template: '<div data-provider="CredentialsProvider"><slot /></div>',
  },
}))

vi.mock('@/feature/repositories/providers/RepositoriesProvider', () => ({
  default: {
    template: '<div data-provider="RepositoriesProvider"><slot /></div>',
  },
}))

vi.mock('@/feature/inventories/providers/InventoriesProvider', () => ({
  default: {
    template: '<div data-provider="InventoriesProvider"><slot /></div>',
  },
}))

vi.mock('@/feature/environments/providers/EnvironmentsProvider', () => ({
  default: {
    template: '<div data-provider="EnvironmentsProvider"><slot /></div>',
  },
}))

vi.mock('../providers/TemplatesProvider', () => ({
  default: {
    template: '<div data-provider="TemplatesProvider"><slot /></div>',
  },
}))

vi.mock('../components/TemplatesList', () => ({
  default: { template: '<div data-list="TemplatesList">list</div>' },
}))

import Templates from './Templates.vue'

describe('Templates', () => {
  it('renders the list', () => {
    const wrapper = mount(Templates)

    expect(wrapper.find('[data-list="TemplatesList"]').exists()).toBe(true)
  })

  it('nests the list inside its providers in order', () => {
    const wrapper = mount(Templates)

    expect(
      wrapper
        .find(
          '[data-provider="CredentialsProvider"] [data-provider="RepositoriesProvider"] [data-provider="InventoriesProvider"] [data-provider="EnvironmentsProvider"] [data-provider="TemplatesProvider"] [data-list="TemplatesList"]'
        )
        .exists()
    ).toBe(true)
  })
})
