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
  attachProjectToUser,
  deleteProjectFromUser,
  listProjectUsers,
  listUsers,
  permitProjectUser,
  type User,
  type UserProject,
} from '../../../../client'

const props = defineProps<{ projectId: string }>()

const perms: Perm[] = ['owner', 'admin', 'user']

const { items, isLoading, load, attachTarget, changePerm, dropTarget } =
  usePermAttachments<UserProject>({
    list: async (projectId) => {
      const { data, error } = await listProjectUsers({
        path: { project_id: projectId },
      })

      if (error) {
        return { error }
      }

      return { data: { total: data.total, items: data.users } }
    },
    attach: async (projectId, targetId, perm) => {
      return attachProjectToUser({
        path: { project_id: projectId },
        body: { user: targetId, perm },
      })
    },
    permit: async (projectId, targetId, perm) => {
      return permitProjectUser({
        path: { project_id: projectId },
        body: { user: targetId, perm },
      })
    },
    drop: async (projectId, targetId) => {
      return deleteProjectFromUser({
        path: { project_id: projectId },
        body: { user: targetId },
      })
    },
  })

const allUsers = ref<User[]>([])
const selectedUserId = ref('')
const selectedPerm = ref<Perm>('user')

async function loadAllUsers() {
  const { data, error } = await listUsers({ query: { limit: 100 } })

  if (error) {
    console.error(error)
    return
  }

  allUsers.value = data.users
}

const availableUsers = computed(() =>
  allUsers.value.filter(
    (user) => !items.value.some((item) => item.user_id === user.id)
  )
)

function userLabel(user?: User) {
  return user?.fullname || user?.username || ''
}

async function onAttach() {
  if (!selectedUserId.value) {
    return
  }

  await attachTarget(props.projectId, selectedUserId.value, selectedPerm.value)
  selectedUserId.value = ''
  selectedPerm.value = 'user'
}

onMounted(() => {
  load(props.projectId)
  loadAllUsers()
})
</script>

<template>
  <div class="flex flex-col gap-4">
    <div class="rounded-md border">
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>User</TableHead>
            <TableHead>Permission</TableHead>
            <TableHead class="text-end">Actions</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          <template v-if="items.length">
            <TableRow v-for="item in items" :key="item.user_id">
              <TableCell>{{ userLabel(item.user) || item.user_id }}</TableCell>
              <TableCell>
                <Select
                  :model-value="item.perm"
                  @update:model-value="
                    (value) =>
                      changePerm(projectId, item.user_id, value as Perm)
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
                  aria-label="Detach user"
                  @click="dropTarget(projectId, item.user_id)"
                >
                  <Trash2 class="h-4 w-4" />
                </Button>
              </TableCell>
            </TableRow>
          </template>
          <TableRow v-else>
            <TableCell :colspan="3" class="h-16 text-center">
              {{ isLoading ? 'Loading...' : 'No users attached' }}
            </TableCell>
          </TableRow>
        </TableBody>
      </Table>
    </div>

    <div class="flex flex-wrap items-center gap-2">
      <Select v-model="selectedUserId">
        <SelectTrigger class="w-[220px]">
          <SelectValue placeholder="Select a user" />
        </SelectTrigger>
        <SelectContent>
          <SelectItem
            v-for="user in availableUsers"
            :key="user.id"
            :value="user.id!"
          >
            {{ userLabel(user) }}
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

      <Button variant="outline" :disabled="!selectedUserId" @click="onAttach">
        Attach
      </Button>
    </div>
  </div>
</template>
