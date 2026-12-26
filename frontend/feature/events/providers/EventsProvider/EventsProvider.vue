<script setup lang="ts">
import type { Event, ListProjectEventsData } from '../../../../client'
import { ref } from 'vue'
import { provideEventsContext } from './context'
import { useProjectsStore } from '@/feature/projects/store/projects'
import { listProjectEvents, type Notification } from '../../../../client'

const projectsStore = useProjectsStore()

const events = ref<Event[]>([])
const total = ref(0)
const loadingError = ref<Notification | null>(null)
const isLoading = ref(false)

async function loadEvents(query: ListProjectEventsData['query'] = {}) {
  if (!projectsStore.selectedProject?.id) {
    loadingError.value = {
      status: 400,
      message: 'No project selected',
    }

    return
  }

  isLoading.value = true

  const { data, error } = await listProjectEvents({
    path: { project_id: projectsStore.selectedProject.id },
    query,
  })

  if (error) {
    loadingError.value = error
    isLoading.value = false
    return
  }

  events.value = data.events
  total.value = data.total
  isLoading.value = false
}

provideEventsContext({ events, total, isLoading, loadEvents })
</script>

<template>
  <slot />
</template>
