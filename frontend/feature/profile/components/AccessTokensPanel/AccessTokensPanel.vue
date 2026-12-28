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
import { Copy, Plus, Trash2 } from 'lucide-vue-next'
import { storeToRefs } from 'pinia'
import { onMounted, ref } from 'vue'
import type { AccessToken } from '../../../../client'
import { useAccessTokensStore } from '../../store/accessTokens'

// Lists, creates and revokes access tokens, of the signed-in user or, with a
// service account id, of that service account.
const props = defineProps<{ serviceAccountId?: string }>()

const store = useAccessTokensStore()
const { tokens, isLoading, error } = storeToRefs(store)

const isCreating = ref(false)
const isSubmitting = ref(false)
const name = ref('')
const scope = ref<'read' | 'write'>('write')
const expiresAt = ref('')
const secret = ref('')
const revoking = ref<AccessToken | null>(null)

function formatDate(value?: string) {
  if (!value) {
    return '—'
  }

  return new Intl.DateTimeFormat('en-US', { dateStyle: 'medium' }).format(
    new Date(value)
  )
}

function openCreate() {
  name.value = ''
  scope.value = 'write'
  expiresAt.value = ''
  secret.value = ''
  isCreating.value = true
}

async function submit() {
  if (!name.value.trim()) {
    return
  }

  isSubmitting.value = true

  try {
    const created = await store.create(
      {
        name: name.value.trim(),
        scope: scope.value,
        expires_at: expiresAt.value
          ? new Date(expiresAt.value).toISOString()
          : undefined,
      },
      props.serviceAccountId
    )

    secret.value = created.token
  } catch (failure) {
    console.error(failure)

    toast({
      title: 'An error occurred',
      description:
        'The token could not be created. Check the name and the expiry.',
      variant: 'destructive',
    })
  } finally {
    isSubmitting.value = false
  }
}

async function copy() {
  try {
    await navigator.clipboard.writeText(secret.value)

    toast({ title: 'Copied', description: 'The token is in the clipboard.' })
  } catch (failure) {
    console.error(failure)

    toast({
      title: 'Copy failed',
      description: 'Select the token and copy it by hand.',
      variant: 'destructive',
    })
  }
}

function closeCreate() {
  // The secret is gone with the dialog, it cannot be shown again.
  secret.value = ''
  isCreating.value = false
}

async function revoke() {
  const token = revoking.value

  if (!token) {
    return
  }

  try {
    await store.revoke(token.id, props.serviceAccountId)

    toast({ title: 'Success', description: 'Token successfully revoked.' })
  } catch (failure) {
    console.error(failure)

    toast({
      title: 'An error occurred',
      description: 'The token could not be revoked. Try again later.',
      variant: 'destructive',
    })
  } finally {
    revoking.value = null
  }
}

onMounted(() => {
  store.reset()
  void store.load(props.serviceAccountId)
})
</script>

<template>
  <section class="w-full" aria-labelledby="access-tokens-title">
    <div class="flex items-center justify-between py-2">
      <div>
        <h2 id="access-tokens-title" class="text-base font-semibold">
          Access tokens
        </h2>
        <p class="text-sm text-muted-foreground">
          Tokens work like the account they belong to, never beyond it. A token
          is shown once when it is created.
        </p>
      </div>
      <Button size="sm" @click="openCreate">
        <Plus class="mr-1 h-4 w-4" /> New token
      </Button>
    </div>

    <div
      v-if="error"
      role="alert"
      class="mb-2 rounded-md border border-destructive p-3 text-sm text-destructive"
    >
      The tokens could not be loaded.
    </div>

    <div class="rounded-md border">
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>Name</TableHead>
            <TableHead>Token</TableHead>
            <TableHead>Scope</TableHead>
            <TableHead>Expires</TableHead>
            <TableHead>Last used</TableHead>
            <TableHead class="text-end">Actions</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          <template v-if="tokens.length">
            <TableRow v-for="token in tokens" :key="token.id">
              <TableCell>{{ token.name }}</TableCell>
              <TableCell class="font-mono text-xs"
                >{{ token.prefix }}…</TableCell
              >
              <TableCell>{{ token.scope }}</TableCell>
              <TableCell>{{ formatDate(token.expires_at) }}</TableCell>
              <TableCell>{{ formatDate(token.last_used_at) }}</TableCell>
              <TableCell class="text-end">
                <Button
                  variant="ghost"
                  size="icon"
                  aria-label="Revoke token"
                  @click="revoking = token"
                >
                  <Trash2 class="h-4 w-4" />
                </Button>
              </TableCell>
            </TableRow>
          </template>
          <TableRow v-else>
            <TableCell :colspan="6" class="h-20 text-center">
              {{ isLoading ? 'Loading...' : 'No access tokens yet.' }}
            </TableCell>
          </TableRow>
        </TableBody>
      </Table>
    </div>

    <Dialog :open="isCreating" @update:open="(open) => !open && closeCreate()">
      <DialogContent class="max-w-md">
        <template v-if="!secret">
          <DialogHeader>
            <DialogTitle>New access token</DialogTitle>
            <DialogDescription>
              Name the token after where it is used. A read only token can never
              change anything.
            </DialogDescription>
          </DialogHeader>

          <form class="grid gap-4" @submit.prevent="submit">
            <div class="grid gap-2">
              <Label for="token-name">Name</Label>
              <Input id="token-name" v-model="name" required />
            </div>
            <div class="grid gap-2">
              <Label for="token-scope">Scope</Label>
              <select
                id="token-scope"
                v-model="scope"
                class="h-9 rounded-md border bg-transparent px-3 text-sm"
              >
                <option value="write">Read and write</option>
                <option value="read">Read only</option>
              </select>
            </div>
            <div class="grid gap-2">
              <Label for="token-expires">Expires</Label>
              <Input id="token-expires" v-model="expiresAt" type="date" />
              <p class="text-xs text-muted-foreground">
                Without a date the longest lifetime the server allows applies.
              </p>
            </div>

            <DialogFooter>
              <Button type="button" variant="secondary" @click="closeCreate"
                >Cancel</Button
              >
              <Button type="submit" :disabled="isSubmitting">Create</Button>
            </DialogFooter>
          </form>
        </template>

        <template v-else>
          <DialogHeader>
            <DialogTitle>Copy your token</DialogTitle>
            <DialogDescription>
              This is the only time the token is shown. Store it somewhere safe,
              it cannot be displayed again.
            </DialogDescription>
          </DialogHeader>

          <div class="flex items-center gap-2">
            <Input :model-value="secret" readonly aria-label="Token" />
            <Button
              variant="outline"
              size="icon"
              aria-label="Copy token"
              @click="copy"
            >
              <Copy class="h-4 w-4" />
            </Button>
          </div>

          <DialogFooter>
            <Button @click="closeCreate">Done</Button>
          </DialogFooter>
        </template>
      </DialogContent>
    </Dialog>

    <Dialog
      :open="!!revoking"
      @update:open="(open) => !open && (revoking = null)"
    >
      <DialogContent class="max-w-sm">
        <DialogHeader>
          <DialogTitle>Revoke token</DialogTitle>
          <DialogDescription>
            Are you sure you want to revoke
            <strong>{{ revoking?.name }}</strong>? Everything that uses it stops
            working at once.
          </DialogDescription>
        </DialogHeader>
        <DialogFooter>
          <Button variant="secondary" @click="revoking = null">Cancel</Button>
          <Button variant="destructive" @click="revoke">Revoke</Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  </section>
</template>
