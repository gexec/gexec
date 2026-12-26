<script setup lang="ts">
import RunnersList from '../components/RunnersList'
import RunnersProvider from '../providers/RunnersProvider'
</script>

<template>
  <RunnersProvider>
    <RunnersList />
  </RunnersProvider>
</template>
