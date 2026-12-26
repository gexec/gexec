<script setup lang="ts">
import CredentialsProvider from '@/feature/credentials/providers/CredentialsProvider'
import RepositoriesProvider from '@/feature/repositories/providers/RepositoriesProvider'
import InventoriesList from '../components/InventoriesList'
import InventoriesProvider from '../providers/InventoriesProvider'
</script>

<template>
  <CredentialsProvider>
    <RepositoriesProvider>
      <InventoriesProvider>
        <InventoriesList />
      </InventoriesProvider>
    </RepositoriesProvider>
  </CredentialsProvider>
</template>
