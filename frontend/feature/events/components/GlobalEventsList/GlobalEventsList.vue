<script setup lang="ts">
import { Input } from '@/components/ui/input'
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
import { Button } from '@/components/ui/button'
import { refDebounced } from '@vueuse/core'
import { computed, ref, watch } from 'vue'
import type { Event } from '../../../../client'
import { useGlobalEvents } from '../../providers/GlobalEventsProvider'

const { events, total, isLoading, loadEvents } = useGlobalEvents()

const objectTypes = [
  'credential',
  'environment',
  'execution',
  'group_project',
  'group_user',
  'group',
  'inventory',
  'project_group',
  'project_user',
  'project',
  'repository',
  'runner',
  'schedule',
  'template',
  'user_group',
  'user_project',
  'user',
] as const

const actions = ['create', 'update', 'delete'] as const

const pageSize = 50

const search = ref('')
const debouncedSearch = refDebounced(search, 300)
const objectTypeFilter = ref('all')
const actionFilter = ref('all')
const offset = ref(0)

function formatDate(value?: string) {
  if (!value) {
    return ''
  }

  return new Intl.DateTimeFormat('en-US').format(new Date(value))
}

function fetchEvents() {
  loadEvents({
    search: debouncedSearch.value || undefined,
    limit: pageSize,
    offset: offset.value,
  })
}

watch(debouncedSearch, () => {
  offset.value = 0
  fetchEvents()
})

watch(offset, fetchEvents, { immediate: true })

const filteredEvents = computed(() =>
  events.value.filter((event) => {
    if (
      objectTypeFilter.value !== 'all' &&
      event.object_type !== objectTypeFilter.value
    ) {
      return false
    }

    if (actionFilter.value !== 'all' && event.action !== actionFilter.value) {
      return false
    }

    return true
  })
)

function objectLabel(event: Event) {
  return event.object_display || event.object_id || ''
}

function userLabel(event: Event) {
  return event.user_display || event.user_handle || event.user_id || ''
}

function projectLabel(event: Event) {
  return event.project_display || '—'
}

function nextPage() {
  offset.value += pageSize
}

function prevPage() {
  offset.value = Math.max(0, offset.value - pageSize)
}
</script>

<template>
  <div class="w-full">
    <div class="flex flex-wrap items-center gap-2 py-4">
      <Input v-model="search" class="max-w-sm" placeholder="Search events..." />

      <Select v-model="objectTypeFilter">
        <SelectTrigger class="w-[180px]">
          <SelectValue placeholder="Object type" />
        </SelectTrigger>
        <SelectContent>
          <SelectItem value="all">All object types</SelectItem>
          <SelectItem v-for="type in objectTypes" :key="type" :value="type">
            {{ type }}
          </SelectItem>
        </SelectContent>
      </Select>

      <Select v-model="actionFilter">
        <SelectTrigger class="w-[140px]">
          <SelectValue placeholder="Action" />
        </SelectTrigger>
        <SelectContent>
          <SelectItem value="all">All actions</SelectItem>
          <SelectItem v-for="action in actions" :key="action" :value="action">
            {{ action }}
          </SelectItem>
        </SelectContent>
      </Select>
    </div>

    <div class="rounded-md border">
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>Action</TableHead>
            <TableHead>Object type</TableHead>
            <TableHead>Object</TableHead>
            <TableHead>Project</TableHead>
            <TableHead>User</TableHead>
            <TableHead class="text-end">Created</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          <template v-if="filteredEvents.length">
            <TableRow v-for="(event, index) in filteredEvents" :key="index">
              <TableCell>{{ event.action }}</TableCell>
              <TableCell>{{ event.object_type }}</TableCell>
              <TableCell>{{ objectLabel(event) }}</TableCell>
              <TableCell>{{ projectLabel(event) }}</TableCell>
              <TableCell>{{ userLabel(event) }}</TableCell>
              <TableCell class="text-end">
                {{ formatDate(event.created_at) }}
              </TableCell>
            </TableRow>
          </template>

          <TableRow v-else>
            <TableCell :colspan="6" class="h-24 text-center">
              {{ isLoading ? 'Loading...' : 'No events found.' }}
            </TableCell>
          </TableRow>
        </TableBody>
      </Table>
    </div>

    <div class="flex items-center justify-between gap-4 py-4">
      <div class="text-sm text-muted-foreground">
        {{ total }} event(s) total
      </div>

      <div class="flex items-center gap-2">
        <Button
          variant="outline"
          size="sm"
          :disabled="offset === 0"
          @click="prevPage"
        >
          Previous
        </Button>
        <Button
          variant="outline"
          size="sm"
          :disabled="offset + pageSize >= total"
          @click="nextPage"
        >
          Next
        </Button>
      </div>
    </div>
  </div>
</template>
