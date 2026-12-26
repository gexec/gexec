<script setup lang="ts">
import type { Execution } from '../../../../client'
import { ref } from 'vue'
import { provideExecutionsContext } from './context'
import { useProjectsStore } from '@/feature/projects/store/projects'
import { listProjectExecutions, type Notification } from '../../../../client'

const projectsStore = useProjectsStore()

const executions = ref<Execution[]>([])
const loadingError = ref<Notification | null>(null)
const isLoading = ref(false)

async function loadExecutions() {
  if (!projectsStore.selectedProject?.id) {
    loadingError.value = {
      status: 400,
      message: 'No project selected',
    }

    return
  }

  isLoading.value = true

  const { data, error } = await listProjectExecutions({
    path: { project_id: projectsStore.selectedProject.id },
  })

  if (error) {
    loadingError.value = error
    isLoading.value = false
    return
  }

  executions.value = data.executions
  isLoading.value = false
}

function addExecution(execution: Execution) {
  executions.value = [execution, ...executions.value]
}

function removeExecution(id: string) {
  executions.value = executions.value.filter((execution) => execution.id !== id)
}

provideExecutionsContext({
  executions,
  isLoading,
  loadExecutions,
  addExecution,
  removeExecution,
})
</script>

<template>
  <slot />
</template>
