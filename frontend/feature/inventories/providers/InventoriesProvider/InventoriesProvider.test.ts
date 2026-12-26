import { mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h } from 'vue'

const listProjectInventoriesMock = vi.fn()

vi.mock('@/feature/projects/store/projects', () => ({
  useProjectsStore: () => ({ selectedProject: { id: 'p1' } }),
}))

vi.mock('../../../../client', () => ({
  listProjectInventories: (...args: unknown[]) =>
    listProjectInventoriesMock(...args),
}))

import InventoriesProvider from './InventoriesProvider.vue'
import { useInventories } from './context'

function mountWithContext() {
  let context!: NonNullable<ReturnType<typeof useInventories>>

  const Consumer = defineComponent({
    setup() {
      context = useInventories()
      return () => h('div')
    },
  })

  mount(InventoriesProvider, {
    slots: {
      default: () => h(Consumer),
    },
  })

  return context
}

describe('InventoriesProvider', () => {
  beforeEach(() => {
    listProjectInventoriesMock.mockReset()
  })

  it('starts with an empty inventories list', () => {
    const { inventories } = mountWithContext()

    expect(inventories.value).toEqual([])
  })

  it('loads inventories for the selected project', async () => {
    listProjectInventoriesMock.mockResolvedValue({
      data: { inventories: [{ id: '1', name: 'Main' }], total: 1 },
      error: undefined,
    })

    const { inventories, loadInventories } = mountWithContext()

    await loadInventories()

    expect(listProjectInventoriesMock).toHaveBeenCalledWith({
      path: { project_id: 'p1' },
    })
    expect(inventories.value).toHaveLength(1)
  })

  it('prepends a new inventory', () => {
    const { inventories, addInventory } = mountWithContext()

    addInventory({ id: '1', name: 'Main' })

    expect(inventories.value).toEqual([{ id: '1', name: 'Main' }])
  })

  it('updates an existing inventory by id', () => {
    const { inventories, addInventory, updateInventory } = mountWithContext()

    addInventory({ id: '1', name: 'Main' })
    updateInventory({ id: '1', name: 'Renamed' })

    expect(inventories.value).toEqual([{ id: '1', name: 'Renamed' }])
  })

  it('removes an inventory by id', () => {
    const { inventories, addInventory, removeInventory } = mountWithContext()

    addInventory({ id: '1', name: 'Main' })
    removeInventory('1')

    expect(inventories.value).toEqual([])
  })
})
