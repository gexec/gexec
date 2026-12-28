<script setup lang="ts">
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { toast } from '@/components/ui/toast'
import { ArrowDown, ArrowUp, KeyRound, Plus, Trash2 } from 'lucide-vue-next'
import { storeToRefs } from 'pinia'
import { computed, onMounted, ref } from 'vue'
import type { ServiceAccount } from '../../../client'
import AccessTokensPanel from '../../profile/components/AccessTokensPanel'
import { useServiceAccountsStore } from '../store/serviceAccounts'

const store = useServiceAccountsStore()
const { serviceAccounts, total, limit, offset, sort, order, isLoading, error } =
  storeToRefs(store)

const isCreating = ref(false)
const username = ref('')
const fullname = ref('')
const deleting = ref<ServiceAccount | null>(null)
const managing = ref<ServiceAccount | null>(null)

const hasPrevious = computed(() => offset.value > 0)
const hasNext = computed(() => offset.value + limit.value < total.value)

async function create() {
  try {
    await store.create(
      username.value.trim(),
      fullname.value.trim() || undefined
    )

    isCreating.value = false
    username.value = ''
    fullname.value = ''

    toast({ title: 'Success', description: 'Service account created.' })
  } catch (failure) {
    console.error(failure)

    toast({
      title: 'An error occurred',
      description:
        'The service account could not be created. The username must be unique.',
      variant: 'destructive',
    })
  }
}

async function toggle(account: ServiceAccount) {
  try {
    await store.setActive(account, !account.active)
  } catch (failure) {
    console.error(failure)

    toast({
      title: 'An error occurred',
      description: 'The service account could not be changed.',
      variant: 'destructive',
    })
  }
}

async function remove() {
  const account = deleting.value

  if (!account) {
    return
  }

  try {
    await store.remove(account)

    toast({ title: 'Success', description: 'Service account deleted.' })
  } catch (failure) {
    console.error(failure)

    toast({
      title: 'An error occurred',
      description: 'The service account could not be deleted.',
      variant: 'destructive',
    })
  } finally {
    deleting.value = null
  }
}

onMounted(() => {
  void store.load()
})
</script>

<template>
  <div class="w-full">
    <div class="flex items-center justify-between py-4">
      <div>
        <h1 class="text-lg font-semibold">Service accounts</h1>
        <p class="text-sm text-muted-foreground">
          Non-interactive accounts for automation. They cannot sign in, they use
          access tokens and have the access you give them.
        </p>
      </div>
      <Button size="sm" @click="isCreating = true">
        <Plus class="mr-1 h-4 w-4" /> New service account
      </Button>
    </div>

    <div
      v-if="error"
      role="alert"
      class="mb-4 rounded-md border border-destructive p-3 text-sm text-destructive"
    >
      The service accounts could not be loaded.
    </div>

    <div class="rounded-md border">
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead
              :aria-sort="
                sort === 'username'
                  ? order === 'asc'
                    ? 'ascending'
                    : 'descending'
                  : 'none'
              "
            >
              <Button
                variant="ghost"
                size="sm"
                class="-ml-3"
                aria-label="Sort by username"
                @click="store.sortBy('username')"
              >
                Username
                <template v-if="sort === 'username'">
                  <ArrowUp v-if="order === 'asc'" class="ml-1 h-4 w-4" />
                  <ArrowDown v-else class="ml-1 h-4 w-4" />
                </template>
              </Button>
            </TableHead>
            <TableHead>Name</TableHead>
            <TableHead>State</TableHead>
            <TableHead class="text-end">Actions</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          <template v-if="serviceAccounts.length">
            <TableRow v-for="account in serviceAccounts" :key="account.id">
              <TableCell>{{ account.username }}</TableCell>
              <TableCell>{{ account.fullname || '—' }}</TableCell>
              <TableCell>{{
                account.active ? 'Active' : 'Disabled'
              }}</TableCell>
              <TableCell>
                <div class="flex items-center justify-end gap-1">
                  <Button
                    variant="ghost"
                    size="icon"
                    aria-label="Manage tokens"
                    @click="managing = account"
                  >
                    <KeyRound class="h-4 w-4" />
                  </Button>
                  <Button
                    variant="ghost"
                    size="sm"
                    :aria-label="account.active ? 'Disable' : 'Enable'"
                    @click="toggle(account)"
                  >
                    {{ account.active ? 'Disable' : 'Enable' }}
                  </Button>
                  <Button
                    variant="ghost"
                    size="icon"
                    aria-label="Delete service account"
                    @click="deleting = account"
                  >
                    <Trash2 class="h-4 w-4" />
                  </Button>
                </div>
              </TableCell>
            </TableRow>
          </template>
          <TableRow v-else>
            <TableCell :colspan="4" class="h-24 text-center">
              {{ isLoading ? 'Loading...' : 'No service accounts yet.' }}
            </TableCell>
          </TableRow>
        </TableBody>
      </Table>
    </div>

    <div class="flex items-center justify-between gap-4 py-4">
      <div class="text-sm text-muted-foreground">
        {{ total }} service account(s) total
      </div>
      <div class="flex items-center gap-2">
        <Button
          variant="outline"
          size="sm"
          :disabled="!hasPrevious"
          @click="store.setOffset(offset - limit)"
        >
          Previous
        </Button>
        <Button
          variant="outline"
          size="sm"
          :disabled="!hasNext"
          @click="store.setOffset(offset + limit)"
        >
          Next
        </Button>
      </div>
    </div>

    <Dialog v-model:open="isCreating">
      <DialogContent class="max-w-sm">
        <DialogHeader>
          <DialogTitle>New service account</DialogTitle>
          <DialogDescription>
            Give it access to projects afterwards like to any other user.
          </DialogDescription>
        </DialogHeader>
        <form class="grid gap-4" @submit.prevent="create">
          <div class="grid gap-2">
            <Label for="sa-username">Username</Label>
            <Input id="sa-username" v-model="username" required minlength="3" />
          </div>
          <div class="grid gap-2">
            <Label for="sa-fullname">Name</Label>
            <Input id="sa-fullname" v-model="fullname" />
          </div>
          <DialogFooter>
            <Button
              type="button"
              variant="secondary"
              @click="isCreating = false"
              >Cancel</Button
            >
            <Button type="submit">Create</Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>

    <Dialog
      :open="!!deleting"
      @update:open="(open) => !open && (deleting = null)"
    >
      <DialogContent class="max-w-sm">
        <DialogHeader>
          <DialogTitle>Delete service account</DialogTitle>
          <DialogDescription>
            Are you sure you want to delete
            <strong>{{ deleting?.username }}</strong>? Its tokens stop working
            and this cannot be undone.
          </DialogDescription>
        </DialogHeader>
        <DialogFooter>
          <Button variant="secondary" @click="deleting = null">Cancel</Button>
          <Button variant="destructive" @click="remove">Delete</Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>

    <Dialog
      :open="!!managing"
      @update:open="(open) => !open && (managing = null)"
    >
      <DialogContent class="max-w-3xl">
        <DialogHeader>
          <DialogTitle>Tokens of {{ managing?.username }}</DialogTitle>
        </DialogHeader>
        <AccessTokensPanel v-if="managing" :service-account-id="managing.id" />
      </DialogContent>
    </Dialog>
  </div>
</template>
