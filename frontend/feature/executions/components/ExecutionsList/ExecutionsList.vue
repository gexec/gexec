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
import type { Execution, Template } from '../../../../client'
import { Input } from '@/components/ui/input'
import { Button } from '@/components/ui/button'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { Eye } from 'lucide-vue-next'
import { computed, h, ref, unref } from 'vue'
import { useRouter } from 'vue-router'
import { valueUpdater } from '@/lib/utils'
import { useExecutions } from '../../providers/ExecutionsProvider'
import DialogNewExecution from '../DialogNewExecution'
import DialogDeleteExecution from '../DialogDeleteExecution'

const { executions, loadExecutions, removeExecution } = useExecutions()
const router = useRouter()

const features = tableFeatures({
  columnFilteringFeature,
  filteredRowModel: createFilteredRowModel(),
})

const columns: ColumnDef<typeof features, Execution>[] = [
  {
    accessorKey: 'name',
    header: 'Name',
    cell: ({ row }) => row.getValue('name') || row.original.id,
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
    accessorKey: 'status',
    header: 'Status',
    cell: ({ row }) => row.getValue('status'),
  },
  {
    accessorKey: 'debug',
    header: 'Debug',
    cell: ({ row }) => (row.getValue('debug') ? 'Yes' : 'No'),
  },
  {
    accessorKey: 'created_at',
    header: () => h('div', { class: 'text-end' }, 'Created'),
    cell: ({ row }) => {
      const formattedDate = new Intl.DateTimeFormat('en-US').format(
        new Date(row.getValue('created_at'))
      )

      return h('div', { class: 'text-end' }, formattedDate)
    },
  },
  {
    id: 'actions',
    header: () => h('div', { class: 'text-end' }, 'Actions'),
    cell: ({ row }) =>
      h('div', { class: 'flex items-center justify-end gap-1' }, [
        h(
          Button,
          {
            variant: 'ghost',
            size: 'icon',
            'aria-label': 'View execution details',
            onClick: () =>
              router.push({
                name: 'execution-detail',
                params: { execution_id: row.original.id },
              }),
          },
          () => h(Eye, { class: 'h-4 w-4' })
        ),
        h(DialogDeleteExecution, {
          execution: row.original,
          onDeleted: () => removeExecution(row.original.id!),
        }),
      ]),
  },
]

const columnFilters = ref<ColumnFiltersState>([])

const table = useTable({
  features,
  get data() {
    return unref(executions)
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

loadExecutions()
</script>

<template>
  <div class="w-full">
    <div class="flex gap-2 items-center justify-between py-4">
      <Input
        v-model="filter"
        class="max-w-sm"
        placeholder="Filter executions by name"
      />
      <DialogNewExecution />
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
