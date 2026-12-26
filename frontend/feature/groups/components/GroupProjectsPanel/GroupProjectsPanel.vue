<script setup lang="ts">
import { Button } from '@/components/ui/button'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { usePermAttachments, type Perm } from '@/composables/usePermAttachments'
import { Trash2 } from 'lucide-vue-next'
import { computed, onMounted, ref } from 'vue'
import {
  attachGroupToProject,
  deleteGroupFromProject,
  listGroupProjects,
  listProjects,
  permitGroupProject,
  type GroupProject,
  type Project,
} from '../../../../client'

const props = defineProps<{ groupId: string }>()

const perms: Perm[] = ['owner', 'admin', 'user']

const { items, isLoading, load, attachTarget, changePerm, dropTarget } =
  usePermAttachments<GroupProject>({
    list: async (groupId) => {
      const { data, error } = await listGroupProjects({
        path: { group_id: groupId },
      })

      if (error) {
        return { error }
      }

      return { data: { total: data.total, items: data.projects } }
    },
    attach: async (groupId, targetId, perm) => {
      return attachGroupToProject({
        path: { group_id: groupId },
        body: { project: targetId, perm },
      })
    },
    permit: async (groupId, targetId, perm) => {
      return permitGroupProject({
        path: { group_id: groupId },
        body: { project: targetId, perm },
      })
    },
    drop: async (groupId, targetId) => {
      return deleteGroupFromProject({
        path: { group_id: groupId },
        body: { project: targetId },
      })
    },
  })

const allProjects = ref<Project[]>([])
const selectedProjectId = ref('')
const selectedPerm = ref<Perm>('user')

async function loadAllProjects() {
  const { data, error } = await listProjects({ query: { limit: 100 } })

  if (error) {
    console.error(error)
    return
  }

  allProjects.value = data.projects
}

const availableProjects = computed(() =>
  allProjects.value.filter(
    (project) => !items.value.some((item) => item.project_id === project.id)
  )
)

async function onAttach() {
  if (!selectedProjectId.value) {
    return
  }

  await attachTarget(
    props.groupId,
    selectedProjectId.value,
    selectedPerm.value
  )
  selectedProjectId.value = ''
  selectedPerm.value = 'user'
}

onMounted(() => {
  load(props.groupId)
  loadAllProjects()
})
</script>

<template>
  <div class="flex flex-col gap-4">
    <div class="rounded-md border">
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>Project</TableHead>
            <TableHead>Permission</TableHead>
            <TableHead class="text-end">Actions</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          <template v-if="items.length">
            <TableRow v-for="item in items" :key="item.project_id">
              <TableCell>{{ item.project?.name || item.project_id }}</TableCell>
              <TableCell>
                <Select
                  :model-value="item.perm"
                  @update:model-value="
                    (value) =>
                      changePerm(groupId, item.project_id, value as Perm)
                  "
                >
                  <SelectTrigger class="w-[140px]">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem v-for="perm in perms" :key="perm" :value="perm">
                      {{ perm }}
                    </SelectItem>
                  </SelectContent>
                </Select>
              </TableCell>
              <TableCell class="text-end">
                <Button
                  variant="ghost"
                  size="icon"
                  aria-label="Detach project"
                  @click="dropTarget(groupId, item.project_id)"
                >
                  <Trash2 class="h-4 w-4" />
                </Button>
              </TableCell>
            </TableRow>
          </template>
          <TableRow v-else>
            <TableCell :colspan="3" class="h-16 text-center">
              {{ isLoading ? 'Loading...' : 'No projects attached' }}
            </TableCell>
          </TableRow>
        </TableBody>
      </Table>
    </div>

    <div class="flex flex-wrap items-center gap-2">
      <Select v-model="selectedProjectId">
        <SelectTrigger class="w-[220px]">
          <SelectValue placeholder="Select a project" />
        </SelectTrigger>
        <SelectContent>
          <SelectItem
            v-for="project in availableProjects"
            :key="project.id"
            :value="project.id!"
          >
            {{ project.name }}
          </SelectItem>
        </SelectContent>
      </Select>

      <Select v-model="selectedPerm">
        <SelectTrigger class="w-[140px]">
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          <SelectItem v-for="perm in perms" :key="perm" :value="perm">
            {{ perm }}
          </SelectItem>
        </SelectContent>
      </Select>

      <Button
        variant="outline"
        :disabled="!selectedProjectId"
        @click="onAttach"
      >
        Attach
      </Button>
    </div>
  </div>
</template>
