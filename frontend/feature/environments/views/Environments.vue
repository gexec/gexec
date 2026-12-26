<script setup lang="ts">
import EnvironmentsList from '../components/EnvironmentsList'
import EnvironmentsProvider from '../providers/EnvironmentsProvider'
</script>

<template>
  <EnvironmentsProvider>
    <EnvironmentsList />
  </EnvironmentsProvider>
</template>
