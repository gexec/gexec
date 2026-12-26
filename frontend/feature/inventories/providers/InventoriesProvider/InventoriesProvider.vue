<script setup lang="ts">
import type { Inventory } from '../../../../client'
import { ref } from 'vue'
import { provideInventoriesContext } from './context'
import { useProjectsStore } from '@/feature/projects/store/projects'
import { listProjectInventories, type Notification } from '../../../../client'

const projectsStore = useProjectsStore()

const inventories = ref<Inventory[]>([])
const loadingError = ref<Notification | null>(null)
const isLoading = ref(false)

async function loadInventories() {
  if (!projectsStore.selectedProject?.id) {
    loadingError.value = {
      status: 400,
      message: 'No project selected',
    }

    return
  }

  isLoading.value = true

  const { data, error } = await listProjectInventories({
    path: { project_id: projectsStore.selectedProject.id },
  })

  if (error) {
    loadingError.value = error
    isLoading.value = false
    return
  }

  inventories.value = data.inventories
  isLoading.value = false
}

function addInventory(inventory: Inventory) {
  inventories.value = [inventory, ...inventories.value]
}

function updateInventory(inventory: Inventory) {
  inventories.value = inventories.value.map((existing) =>
    existing.id === inventory.id ? inventory : existing
  )
}

function removeInventory(id: string) {
  inventories.value = inventories.value.filter(
    (inventory) => inventory.id !== id
  )
}

provideInventoriesContext({
  inventories,
  isLoading,
  loadInventories,
  addInventory,
  updateInventory,
  removeInventory,
})
</script>

<template>
  <slot />
</template>
