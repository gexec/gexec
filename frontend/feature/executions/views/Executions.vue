<script setup lang="ts">
import TemplatesProvider from '@/feature/templates/providers/TemplatesProvider'
import ExecutionsList from '../components/ExecutionsList'
import ExecutionsProvider from '../providers/ExecutionsProvider'
</script>

<template>
  <TemplatesProvider>
    <ExecutionsProvider>
      <ExecutionsList />
    </ExecutionsProvider>
  </TemplatesProvider>
</template>
