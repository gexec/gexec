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
import type { Credential, Inventory, Repository } from '../../../../client'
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
import { valueUpdater } from '@/lib/utils'
import { useInventories } from '../../providers/InventoriesProvider'
import DialogNewInventory from '../DialogNewInventory'
import DialogEditInventory from '../DialogEditInventory'
import DialogDeleteInventory from '../DialogDeleteInventory'

const { inventories, loadInventories, updateInventory, removeInventory } =
  useInventories()

const features = tableFeatures({
  columnFilteringFeature,
  filteredRowModel: createFilteredRowModel(),
})

const columns: ColumnDef<typeof features, Inventory>[] = [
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
    accessorKey: 'kind',
    header: 'Kind',
    cell: ({ row }) => row.getValue('kind'),
  },
  {
    accessorKey: 'repository',
    header: 'Repository',
    cell: ({ row }) => {
      const repository = row.getValue<Repository>('repository')

      if (!repository) {
        return h('span', {}, '—')
      }

      return h('span', {}, repository.name)
    },
  },
  {
    accessorKey: 'credential',
    header: 'Credential',
    cell: ({ row }) => {
      const credential = row.getValue<Credential>('credential')

      if (!credential) {
        return h('span', {}, '—')
      }

      return h('span', {}, credential.name)
    },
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
        h(DialogEditInventory, {
          inventory: row.original,
          onUpdated: (inventory: Inventory) => updateInventory(inventory),
        }),
        h(DialogDeleteInventory, {
          inventory: row.original,
          onDeleted: () => removeInventory(row.original.id!),
        }),
      ]),
  },
]

const columnFilters = ref<ColumnFiltersState>([])

const table = useTable({
  features,
  get data() {
    return unref(inventories)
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

loadInventories()
</script>

<template>
  <div class="w-full">
    <div class="flex gap-2 items-center justify-between py-4">
      <Input
        v-model="filter"
        class="max-w-sm"
        placeholder="Filter inventories by name"
      />
      <DialogNewInventory />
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
