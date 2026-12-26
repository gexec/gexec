<script setup lang="ts">
import TemplatesProvider from '@/feature/templates/providers/TemplatesProvider'
import SchedulesList from '../components/SchedulesList'
import SchedulesProvider from '../providers/SchedulesProvider'
</script>

<template>
  <TemplatesProvider>
    <SchedulesProvider>
      <SchedulesList />
    </SchedulesProvider>
  </TemplatesProvider>
</template>
