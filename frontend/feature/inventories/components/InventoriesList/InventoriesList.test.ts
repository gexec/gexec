import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { h, ref } from 'vue'

const listProjectInventoriesMock = vi.fn()
const createProjectInventoryMock = vi.fn()
const updateProjectInventoryMock = vi.fn()
const deleteProjectInventoryMock = vi.fn()

vi.mock('@/feature/projects/store/projects', () => ({
  useProjectsStore: () => ({ selectedProject: { id: 'p1' } }),
}))

vi.mock('@/feature/repositories/providers/RepositoriesProvider', () => ({
  useRepositories: () => ({
    repositories: ref([{ id: 'r1', name: 'Repo 1' }]),
    loadRepositories: vi.fn(),
  }),
}))

vi.mock('@/feature/credentials/providers/CredentialsProvider', () => ({
  useCredentials: () => ({
    credentials: ref([{ id: 'c1', name: 'Cred 1' }]),
    isLoading: ref(false),
    loadCredentials: vi.fn(),
  }),
}))

vi.mock('../../../../client', () => ({
  listProjectInventories: (...args: unknown[]) =>
    listProjectInventoriesMock(...args),
  createProjectInventory: (...args: unknown[]) =>
    createProjectInventoryMock(...args),
  updateProjectInventory: (...args: unknown[]) =>
    updateProjectInventoryMock(...args),
  deleteProjectInventory: (...args: unknown[]) =>
    deleteProjectInventoryMock(...args),
}))

import InventoriesProvider from '../../providers/InventoriesProvider'
import InventoriesList from './InventoriesList.vue'

function mountInventoriesList() {
  return mount(InventoriesProvider, {
    attachTo: document.body,
    slots: {
      default: () => h(InventoriesList),
    },
  })
}

describe('InventoriesList', () => {
  beforeEach(() => {
    listProjectInventoriesMock.mockReset()
    createProjectInventoryMock.mockReset()
    updateProjectInventoryMock.mockReset()
    deleteProjectInventoryMock.mockReset()

    listProjectInventoriesMock.mockResolvedValue({
      data: {
        inventories: [
          {
            id: '1',
            name: 'Production',
            slug: 'production',
            kind: 'static',
            updated_at: '2026-01-01T00:00:00Z',
          },
        ],
        total: 1,
      },
      error: undefined,
    })
    deleteProjectInventoryMock.mockResolvedValue({
      data: { message: 'ok' },
      error: undefined,
    })
  })

  afterEach(() => {
    document.body.innerHTML = ''
    vi.restoreAllMocks()
  })

  it('renders inventories loaded from the provider', async () => {
    const wrapper = mountInventoriesList()
    await flushPromises()

    expect(wrapper.text()).toContain('Production')

    wrapper.unmount()
  })

  it('removes an inventory from the list after deletion', async () => {
    const wrapper = mountInventoriesList()
    await flushPromises()

    await wrapper
      .find('button[aria-label="Delete inventory"]')
      .trigger('click')
    await flushPromises()

    const deleteButton = Array.from(document.querySelectorAll('button')).find(
      (button) => button.textContent === 'Delete'
    )
    deleteButton!.dispatchEvent(new MouseEvent('click', { bubbles: true }))
    await flushPromises()

    expect(deleteProjectInventoryMock).toHaveBeenCalledWith({
      path: { project_id: 'p1', inventory_id: '1' },
    })
    expect(wrapper.text()).not.toContain('Production')

    wrapper.unmount()
  })
})
