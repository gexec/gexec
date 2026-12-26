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
  attachProjectToGroup,
  deleteProjectFromGroup,
  listGroups,
  listProjectGroups,
  permitProjectGroup,
  type Group,
  type GroupProject,
} from '../../../../client'

const props = defineProps<{ projectId: string }>()

const perms: Perm[] = ['owner', 'admin', 'user']

const { items, isLoading, load, attachTarget, changePerm, dropTarget } =
  usePermAttachments<GroupProject>({
    list: async (projectId) => {
      const { data, error } = await listProjectGroups({
        path: { project_id: projectId },
      })

      if (error) {
        return { error }
      }

      return { data: { total: data.total, items: data.groups } }
    },
    attach: async (projectId, targetId, perm) => {
      return attachProjectToGroup({
        path: { project_id: projectId },
        body: { group: targetId, perm },
      })
    },
    permit: async (projectId, targetId, perm) => {
      return permitProjectGroup({
        path: { project_id: projectId },
        body: { group: targetId, perm },
      })
    },
    drop: async (projectId, targetId) => {
      return deleteProjectFromGroup({
        path: { project_id: projectId },
        body: { group: targetId },
      })
    },
  })

const allGroups = ref<Group[]>([])
const selectedGroupId = ref('')
const selectedPerm = ref<Perm>('user')

async function loadAllGroups() {
  const { data, error } = await listGroups({ query: { limit: 100 } })

  if (error) {
    console.error(error)
    return
  }

  allGroups.value = data.groups
}

const availableGroups = computed(() =>
  allGroups.value.filter(
    (group) => !items.value.some((item) => item.group_id === group.id)
  )
)

async function onAttach() {
  if (!selectedGroupId.value) {
    return
  }

  await attachTarget(
    props.projectId,
    selectedGroupId.value,
    selectedPerm.value
  )
  selectedGroupId.value = ''
  selectedPerm.value = 'user'
}

onMounted(() => {
  load(props.projectId)
  loadAllGroups()
})
</script>

<template>
  <div class="flex flex-col gap-4">
    <div class="rounded-md border">
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>Group</TableHead>
            <TableHead>Permission</TableHead>
            <TableHead class="text-end">Actions</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          <template v-if="items.length">
            <TableRow v-for="item in items" :key="item.group_id">
              <TableCell>{{ item.group?.name || item.group_id }}</TableCell>
              <TableCell>
                <Select
                  :model-value="item.perm"
                  @update:model-value="
                    (value) =>
                      changePerm(projectId, item.group_id, value as Perm)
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
                  aria-label="Detach group"
                  @click="dropTarget(projectId, item.group_id)"
                >
                  <Trash2 class="h-4 w-4" />
                </Button>
              </TableCell>
            </TableRow>
          </template>
          <TableRow v-else>
            <TableCell :colspan="3" class="h-16 text-center">
              {{ isLoading ? 'Loading...' : 'No groups attached' }}
            </TableCell>
          </TableRow>
        </TableBody>
      </Table>
    </div>

    <div class="flex flex-wrap items-center gap-2">
      <Select v-model="selectedGroupId">
        <SelectTrigger class="w-[220px]">
          <SelectValue placeholder="Select a group" />
        </SelectTrigger>
        <SelectContent>
          <SelectItem
            v-for="group in availableGroups"
            :key="group.id"
            :value="group.id!"
          >
            {{ group.name }}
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

      <Button variant="outline" :disabled="!selectedGroupId" @click="onAttach">
        Attach
      </Button>
    </div>
  </div>
</template>
