<script setup lang="ts">
import type { Runner } from '../../../../client'
import { ref } from 'vue'
import { provideRunnersContext } from './context'
import { useProjectsStore } from '@/feature/projects/store/projects'
import { listProjectRunners, type Notification } from '../../../../client'

const projectsStore = useProjectsStore()

const runners = ref<Runner[]>([])
const loadingError = ref<Notification | null>(null)
const isLoading = ref(false)

async function loadRunners() {
  if (!projectsStore.selectedProject?.id) {
    loadingError.value = {
      status: 400,
      message: 'No project selected',
    }

    return
  }

  isLoading.value = true

  const { data, error } = await listProjectRunners({
    path: { project_id: projectsStore.selectedProject.id },
  })

  if (error) {
    loadingError.value = error
    isLoading.value = false
    return
  }

  runners.value = data.runners
  isLoading.value = false
}

function addRunner(runner: Runner) {
  runners.value = [runner, ...runners.value]
}

function updateRunner(runner: Runner) {
  runners.value = runners.value.map((existing) =>
    existing.id === runner.id ? runner : existing
  )
}

function removeRunner(id: string) {
  runners.value = runners.value.filter((runner) => runner.id !== id)
}

provideRunnersContext({
  runners,
  isLoading,
  loadRunners,
  addRunner,
  updateRunner,
  removeRunner,
})
</script>

<template>
  <slot />
</template>
