<script setup lang="ts">
import { Button } from '@/components/ui/button'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { toast } from '@/components/ui/toast'
import { ArrowDown, ArrowUp, RotateCw } from 'lucide-vue-next'
import { storeToRefs } from 'pinia'
import { computed, onMounted } from 'vue'
import type { DeadLetter } from '../../../client'
import DialogDiscardDeadLetter from '../components/DialogDiscardDeadLetter'
import { useDeadLettersStore } from '../store/deadLetters'

const store = useDeadLettersStore()
const { deadLetters, total, limit, offset, order, isLoading, error } =
  storeToRefs(store)

const hasPrevious = computed(() => offset.value > 0)
const hasNext = computed(() => offset.value + limit.value < total.value)

function formatDate(value: string) {
  return new Intl.DateTimeFormat('en-US', {
    dateStyle: 'medium',
    timeStyle: 'medium',
  }).format(new Date(value))
}

async function retry(deadLetter: DeadLetter) {
  try {
    await store.retry(deadLetter.sequence)

    toast({
      title: 'Success',
      description: 'Job queued again.',
    })
  } catch (failure) {
    console.error(failure)

    toast({
      title: 'An error occurred',
      description:
        'We have encountered an unexpected issue while retrying the job. Try again later.',
      variant: 'destructive',
    })
  }
}

function toggleOrder() {
  void store.setOrder(order.value === 'desc' ? 'asc' : 'desc')
}

onMounted(() => {
  void store.load()
})
</script>

<template>
  <div class="w-full">
    <div class="flex items-center justify-between py-4">
      <div>
        <h1 class="text-lg font-semibold">Dead letters</h1>
        <p class="text-sm text-muted-foreground">
          Background jobs that could not be worked. Retry them once the cause is
          fixed, or cancel the ones that are obsolete.
        </p>
      </div>
      <Button variant="outline" size="sm" @click="store.load()">Refresh</Button>
    </div>

    <div
      v-if="error"
      role="alert"
      class="mb-4 rounded-md border border-destructive p-3 text-sm text-destructive"
    >
      The dead letters could not be loaded.
    </div>

    <div class="rounded-md border">
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>Queue</TableHead>
            <TableHead>Error</TableHead>
            <TableHead>Attempts</TableHead>
            <TableHead
              :aria-sort="order === 'desc' ? 'descending' : 'ascending'"
            >
              <Button
                variant="ghost"
                size="sm"
                class="-ml-3"
                aria-label="Sort by failure time"
                @click="toggleOrder"
              >
                Failed at
                <ArrowDown v-if="order === 'desc'" class="ml-1 h-4 w-4" />
                <ArrowUp v-else class="ml-1 h-4 w-4" />
              </Button>
            </TableHead>
            <TableHead>Trace</TableHead>
            <TableHead class="text-end">Actions</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          <template v-if="deadLetters.length">
            <TableRow
              v-for="deadLetter in deadLetters"
              :key="deadLetter.sequence"
            >
              <TableCell>{{ deadLetter.queue }}</TableCell>
              <TableCell class="max-w-md truncate" :title="deadLetter.error">
                {{ deadLetter.error }}
              </TableCell>
              <TableCell>{{ deadLetter.attempts }}</TableCell>
              <TableCell>{{ formatDate(deadLetter.failed_at) }}</TableCell>
              <TableCell class="font-mono text-xs">
                {{ deadLetter.trace_id || '—' }}
              </TableCell>
              <TableCell>
                <div class="flex items-center justify-end gap-1">
                  <Button
                    variant="ghost"
                    size="icon"
                    aria-label="Retry job"
                    @click="retry(deadLetter)"
                  >
                    <RotateCw class="h-4 w-4" />
                  </Button>
                  <DialogDiscardDeadLetter :dead-letter="deadLetter" />
                </div>
              </TableCell>
            </TableRow>
          </template>

          <TableRow v-else>
            <TableCell :colspan="6" class="h-24 text-center">
              {{
                isLoading ? 'Loading...' : 'No dead letters, all jobs are fine.'
              }}
            </TableCell>
          </TableRow>
        </TableBody>
      </Table>
    </div>

    <div class="flex items-center justify-between gap-4 py-4">
      <div class="text-sm text-muted-foreground">
        {{ total }} dead letter(s) total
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
  </div>
</template>
