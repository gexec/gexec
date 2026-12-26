import type { Inventory } from '../../../../client'
import { createContext } from 'radix-vue'
import type { Ref } from 'vue'

export const [useInventories, provideInventoriesContext] = createContext<{
  inventories: Ref<Inventory[]>
  isLoading: Ref<boolean>
  loadInventories: () => Promise<void>
  addInventory: (inventory: Inventory) => void
  updateInventory: (inventory: Inventory) => void
  removeInventory: (id: string) => void
}>('inventories')
