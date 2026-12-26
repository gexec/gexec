<script setup lang="ts">
import GlobalRunnersList from '../components/GlobalRunnersList'
import GlobalRunnersProvider from '../providers/GlobalRunnersProvider'
</script>

<template>
  <GlobalRunnersProvider>
    <GlobalRunnersList />
  </GlobalRunnersProvider>
</template>
