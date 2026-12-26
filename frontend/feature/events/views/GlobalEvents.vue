<script setup lang="ts">
import GlobalEventsList from '../components/GlobalEventsList'
import GlobalEventsProvider from '../providers/GlobalEventsProvider'
</script>

<template>
  <GlobalEventsProvider>
    <GlobalEventsList />
  </GlobalEventsProvider>
</template>
