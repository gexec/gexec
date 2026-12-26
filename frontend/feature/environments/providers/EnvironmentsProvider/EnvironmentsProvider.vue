<script setup lang="ts">
import type { Environment } from '../../../../client'
import { ref } from 'vue'
import { provideEnvironmentsContext } from './context'
import { useProjectsStore } from '@/feature/projects/store/projects'
import { listProjectEnvironments, type Notification } from '../../../../client'

const projectsStore = useProjectsStore()

const environments = ref<Environment[]>([])
const loadingError = ref<Notification | null>(null)
const isLoading = ref(false)

async function loadEnvironments() {
  if (!projectsStore.selectedProject?.id) {
    loadingError.value = {
      status: 400,
      message: 'No project selected',
    }

    return
  }

  isLoading.value = true

  const { data, error } = await listProjectEnvironments({
    path: { project_id: projectsStore.selectedProject.id },
  })

  if (error) {
    loadingError.value = error
    isLoading.value = false
    return
  }

  environments.value = data.environments
  isLoading.value = false
}

function addEnvironment(environment: Environment) {
  environments.value = [environment, ...environments.value]
}

function updateEnvironment(environment: Environment) {
  environments.value = environments.value.map((existing) =>
    existing.id === environment.id ? environment : existing
  )
}

function removeEnvironment(id: string) {
  environments.value = environments.value.filter(
    (environment) => environment.id !== id
  )
}

provideEnvironmentsContext({
  environments,
  isLoading,
  loadEnvironments,
  addEnvironment,
  updateEnvironment,
  removeEnvironment,
})
</script>

<template>
  <slot />
</template>
