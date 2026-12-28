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

vi.mock('../providers/InventoriesProvider', () => ({
  default: {
    template: '<div data-provider="InventoriesProvider"><slot /></div>',
  },
}))

vi.mock('../components/InventoriesList', () => ({
  default: { template: '<div data-list="InventoriesList">list</div>' },
}))

import Inventories from './Inventories.vue'

describe('Inventories', () => {
  it('renders the list', () => {
    const wrapper = mount(Inventories)

    expect(wrapper.find('[data-list="InventoriesList"]').exists()).toBe(true)
  })

  it('nests the list inside its providers in order', () => {
    const wrapper = mount(Inventories)

    expect(
      wrapper
        .find(
          '[data-provider="CredentialsProvider"] [data-provider="RepositoriesProvider"] [data-provider="InventoriesProvider"] [data-list="InventoriesList"]'
        )
        .exists()
    ).toBe(true)
  })
})
