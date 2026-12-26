<script setup lang="ts">
import type { Event, ListGlobalEventsData } from '../../../../client'
import { ref } from 'vue'
import { provideGlobalEventsContext } from './context'
import { listGlobalEvents } from '../../../../client'

const events = ref<Event[]>([])
const total = ref(0)
const isLoading = ref(false)

async function loadEvents(query: ListGlobalEventsData['query'] = {}) {
  isLoading.value = true

  const { data, error } = await listGlobalEvents({ query })

  if (error) {
    isLoading.value = false
    throw error
  }

  events.value = data.events
  total.value = data.total
  isLoading.value = false
}

provideGlobalEventsContext({ events, total, isLoading, loadEvents })
</script>

<template>
  <slot />
</template>
