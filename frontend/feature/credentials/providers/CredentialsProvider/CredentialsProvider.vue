<script setup lang="ts">
import { ref, unref } from 'vue'
import { provideCredentialsContext } from '.'
import { type Credential, listProjectCredentials } from '../../../../client'
import { useProjectsStore } from '@/feature/projects/store/projects'

const projectsStore = useProjectsStore()

const credentials = ref<Credential[]>([])
const isLoading = ref(false)

async function loadCredentials() {
  isLoading.value = true

  const project = unref(projectsStore.selectedProject)

  if (!project?.id) {
    throw new Error('No project selected')
  }

  const { data, error } = await listProjectCredentials({
    path: { project_id: project.id },
  })

  if (error) {
    isLoading.value = false
    throw error
  }

  credentials.value = data.credentials
  isLoading.value = false
}

function addCredentials(credential: Credential) {
  credentials.value = [credential, ...credentials.value]
}

function updateCredentials(credential: Credential) {
  credentials.value = credentials.value.map((existing) =>
    existing.id === credential.id ? credential : existing
  )
}

function removeCredentials(id: string) {
  credentials.value = credentials.value.filter(
    (credential) => credential.id !== id
  )
}

provideCredentialsContext({
  credentials,
  isLoading,
  loadCredentials,
  addCredentials,
  updateCredentials,
  removeCredentials,
})
</script>

<template>
  <slot />
</template>
