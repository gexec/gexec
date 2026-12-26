<script setup lang="ts">
import type { Runner } from '../../../../client'
import { ref } from 'vue'
import { provideGlobalRunnersContext } from './context'
import { listGlobalRunners } from '../../../../client'

const runners = ref<Runner[]>([])
const isLoading = ref(false)

async function loadRunners() {
  isLoading.value = true

  const { data, error } = await listGlobalRunners({})

  if (error) {
    isLoading.value = false
    throw error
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

provideGlobalRunnersContext({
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
