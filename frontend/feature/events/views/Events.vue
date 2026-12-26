<script setup lang="ts">
import EventsList from '../components/EventsList'
import EventsProvider from '../providers/EventsProvider'
</script>

<template>
  <EventsProvider>
    <EventsList />
  </EventsProvider>
</template>
