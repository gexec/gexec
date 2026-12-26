<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { type Project, showProject } from '../../../client'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import ProjectGroupsPanel from '../components/ProjectGroupsPanel'
import ProjectUsersPanel from '../components/ProjectUsersPanel'

const route = useRoute()
const router = useRouter()

const project = ref<Project | null>(null)
const isLoading = ref(false)

function formatDate(value?: string) {
  if (!value) {
    return ''
  }

  return new Intl.DateTimeFormat('en-US').format(new Date(value))
}

async function loadProject() {
  isLoading.value = true

  const { data, error } = await showProject({
    path: { project_id: String(route.params.project_id) },
  })

  isLoading.value = false

  if (error) {
    throw error
  }

  project.value = data
}

onMounted(loadProject)
</script>

<template>
  <div class="flex flex-col gap-4">
    <Button
      variant="outline"
      class="w-fit"
      @click="router.push({ name: 'projects' })"
    >
      Back to projects
    </Button>

    <template v-if="project">
      <Card>
        <CardHeader>
          <CardTitle>{{ project.name }}</CardTitle>
        </CardHeader>
        <CardContent class="grid gap-2">
          <div><span class="font-medium">Slug:</span> {{ project.slug }}</div>
          <div>
            <span class="font-medium">Created:</span>
            {{ formatDate(project.created_at) }}
          </div>
          <div>
            <span class="font-medium">Updated:</span>
            {{ formatDate(project.updated_at) }}
          </div>
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle>Users</CardTitle>
        </CardHeader>
        <CardContent>
          <ProjectUsersPanel :project-id="project.id!" />
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle>Groups</CardTitle>
        </CardHeader>
        <CardContent>
          <ProjectGroupsPanel :project-id="project.id!" />
        </CardContent>
      </Card>
    </template>

    <p v-else-if="isLoading">Loading...</p>
  </div>
</template>
