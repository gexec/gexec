<script setup lang="ts">
import type { Schedule } from '../../../../client'
import { ref } from 'vue'
import { provideSchedulesContext } from './context'
import { useProjectsStore } from '@/feature/projects/store/projects'
import { listProjectSchedules, type Notification } from '../../../../client'

const projectsStore = useProjectsStore()

const schedules = ref<Schedule[]>([])
const loadingError = ref<Notification | null>(null)
const isLoading = ref(false)

async function loadSchedules() {
  if (!projectsStore.selectedProject?.id) {
    loadingError.value = {
      status: 400,
      message: 'No project selected',
    }

    return
  }

  isLoading.value = true

  const { data, error } = await listProjectSchedules({
    path: { project_id: projectsStore.selectedProject.id },
  })

  if (error) {
    loadingError.value = error
    isLoading.value = false
    return
  }

  schedules.value = data.schedules
  isLoading.value = false
}

function addSchedule(schedule: Schedule) {
  schedules.value = [schedule, ...schedules.value]
}

function updateSchedule(schedule: Schedule) {
  schedules.value = schedules.value.map((existing) =>
    existing.id === schedule.id ? schedule : existing
  )
}

function removeSchedule(id: string) {
  schedules.value = schedules.value.filter((schedule) => schedule.id !== id)
}

provideSchedulesContext({
  schedules,
  isLoading,
  loadSchedules,
  addSchedule,
  updateSchedule,
  removeSchedule,
})
</script>

<template>
  <slot />
</template>
