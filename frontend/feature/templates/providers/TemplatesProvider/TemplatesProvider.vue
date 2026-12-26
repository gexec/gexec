<script setup lang="ts">
import type { Template } from '../../../../client'
import { ref } from 'vue'
import { provideTemplatesContext } from './context'
import { useProjectsStore } from '@/feature/projects/store/projects'
import { listProjectTemplates, type Notification } from '../../../../client'

const projectsStore = useProjectsStore()

const templates = ref<Template[]>([])
const loadingError = ref<Notification | null>(null)
const isLoading = ref(false)

async function loadTemplates() {
  if (!projectsStore.selectedProject?.id) {
    loadingError.value = {
      status: 400,
      message: 'No project selected',
    }

    return
  }

  isLoading.value = true

  const { data, error } = await listProjectTemplates({
    path: { project_id: projectsStore.selectedProject.id },
  })

  if (error) {
    loadingError.value = error
    isLoading.value = false
    return
  }

  templates.value = data.templates
  isLoading.value = false
}

function addTemplate(template: Template) {
  templates.value = [template, ...templates.value]
}

function updateTemplate(template: Template) {
  templates.value = templates.value.map((existing) =>
    existing.id === template.id ? template : existing
  )
}

function removeTemplate(id: string) {
  templates.value = templates.value.filter((template) => template.id !== id)
}

provideTemplatesContext({
  templates,
  isLoading,
  loadTemplates,
  addTemplate,
  updateTemplate,
  removeTemplate,
})
</script>

<template>
  <slot />
</template>
