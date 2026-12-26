<script setup lang="ts">
import CredentialsProvider from '@/feature/credentials/providers/CredentialsProvider'
import RepositoriesProvider from '@/feature/repositories/providers/RepositoriesProvider'
import InventoriesProvider from '@/feature/inventories/providers/InventoriesProvider'
import EnvironmentsProvider from '@/feature/environments/providers/EnvironmentsProvider'
import TemplatesList from '../components/TemplatesList'
import TemplatesProvider from '../providers/TemplatesProvider'
</script>

<template>
  <CredentialsProvider>
    <RepositoriesProvider>
      <InventoriesProvider>
        <EnvironmentsProvider>
          <TemplatesProvider>
            <TemplatesList />
          </TemplatesProvider>
        </EnvironmentsProvider>
      </InventoriesProvider>
    </RepositoriesProvider>
  </CredentialsProvider>
</template>
