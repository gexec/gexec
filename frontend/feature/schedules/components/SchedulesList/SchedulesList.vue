<script setup lang="ts">
import {
  columnFilteringFeature,
  createFilteredRowModel,
  FlexRender,
  tableFeatures,
  useTable,
  type ColumnDef,
  type ColumnFiltersState,
} from '@tanstack/vue-table'
import type { Schedule, Template } from '../../../../client'
import { Input } from '@/components/ui/input'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { computed, h, ref, unref } from 'vue'
import { formatDateTime, valueUpdater } from '@/lib/utils'
import { useSchedules } from '../../providers/SchedulesProvider'
import DialogNewSchedule from '../DialogNewSchedule'
import DialogEditSchedule from '../DialogEditSchedule'
import DialogDeleteSchedule from '../DialogDeleteSchedule'

const { schedules, loadSchedules, updateSchedule, removeSchedule } =
  useSchedules()

const features = tableFeatures({
  columnFilteringFeature,
  filteredRowModel: createFilteredRowModel(),
})

const columns: ColumnDef<typeof features, Schedule>[] = [
  {
    accessorKey: 'name',
    header: 'Name',
    cell: ({ row }) => row.getValue('name'),
  },
  {
    accessorKey: 'slug',
    header: 'Slug',
    cell: ({ row }) => row.getValue('slug'),
  },
  {
    accessorKey: 'template',
    header: 'Template',
    cell: ({ row }) => {
      const template = row.getValue<Template>('template')

      if (!template) {
        return h('span', {}, '—')
      }

      return h('span', {}, template.name)
    },
  },
  {
    accessorKey: 'cron',
    header: 'Cron',
    cell: ({ row }) => row.getValue('cron'),
  },
  {
    accessorKey: 'active',
    header: 'Active',
    cell: ({ row }) => (row.getValue('active') ? 'Yes' : 'No'),
  },
  {
    accessorKey: 'next_run_at',
    header: 'Next run',
    cell: ({ row }) => formatDateTime(row.getValue('next_run_at')),
  },
  {
    accessorKey: 'last_run_at',
    header: 'Last run',
    cell: ({ row }) => formatDateTime(row.getValue('last_run_at'), 'Never'),
  },
  {
    accessorKey: 'updated_at',
    header: () => h('div', { class: 'text-end' }, 'Last update'),
    cell: ({ row }) => {
      const formattedDate = new Intl.DateTimeFormat('en-US').format(
        new Date(row.getValue('updated_at'))
      )

      return h('div', { class: 'text-end' }, formattedDate)
    },
  },
  {
    id: 'actions',
    header: () => h('div', { class: 'text-end' }, 'Actions'),
    cell: ({ row }) =>
      h('div', { class: 'flex items-center justify-end gap-1' }, [
        h(DialogEditSchedule, {
          schedule: row.original,
          onUpdated: (schedule: Schedule) => updateSchedule(schedule),
        }),
        h(DialogDeleteSchedule, {
          schedule: row.original,
          onDeleted: () => removeSchedule(row.original.id!),
        }),
      ]),
  },
]

const columnFilters = ref<ColumnFiltersState>([])

const table = useTable({
  features,
  get data() {
    return unref(schedules)
  },
  columns,
  onColumnFiltersChange: (updaterOrValue) =>
    valueUpdater(updaterOrValue, columnFilters),
  state: {
    get columnFilters() {
      return columnFilters.value
    },
  },
})

const filter = computed({
  get() {
    return table.getColumn('name')?.getFilterValue() as string
  },
  set(value: string) {
    table.getColumn('name')?.setFilterValue(value)
  },
})

loadSchedules()
</script>

<template>
  <div class="w-full">
    <div class="flex gap-2 items-center justify-between py-4">
      <Input
        v-model="filter"
        class="max-w-sm"
        placeholder="Filter schedules by name"
      />
      <DialogNewSchedule />
    </div>
    <div class="rounded-md border">
      <Table>
        <TableHeader>
          <TableRow
            v-for="headerGroup in table.getHeaderGroups()"
            :key="headerGroup.id"
          >
            <TableHead v-for="header in headerGroup.headers" :key="header.id">
              <FlexRender v-if="!header.isPlaceholder" :header="header" />
            </TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          <template v-if="table.getRowModel().rows?.length">
            <template v-for="row in table.getRowModel().rows" :key="row.id">
              <TableRow>
                <TableCell v-for="cell in row.getAllCells()" :key="cell.id">
                  <FlexRender :cell="cell" />
                </TableCell>
              </TableRow>
            </template>
          </template>

          <TableRow v-else>
            <TableCell :colspan="columns.length" class="h-24 text-center">
              No results.
            </TableCell>
          </TableRow>
        </TableBody>
      </Table>
    </div>
  </div>
</template>
