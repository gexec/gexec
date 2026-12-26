import { mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h } from 'vue'

const listGlobalEventsMock = vi.fn()

vi.mock('../../../../client', () => ({
  listGlobalEvents: (...args: unknown[]) => listGlobalEventsMock(...args),
}))

import GlobalEventsProvider from './GlobalEventsProvider.vue'
import { useGlobalEvents } from './context'

function mountWithContext() {
  let context!: NonNullable<ReturnType<typeof useGlobalEvents>>

  const Consumer = defineComponent({
    setup() {
      context = useGlobalEvents()
      return () => h('div')
    },
  })

  mount(GlobalEventsProvider, {
    slots: {
      default: () => h(Consumer),
    },
  })

  return context
}

describe('GlobalEventsProvider', () => {
  beforeEach(() => {
    listGlobalEventsMock.mockReset()
  })

  it('starts with an empty events list', () => {
    const { events, total } = mountWithContext()

    expect(events.value).toEqual([])
    expect(total.value).toBe(0)
  })

  it('loads global events', async () => {
    listGlobalEventsMock.mockResolvedValue({
      data: { events: [{ object_id: '1', action: 'delete' }], total: 1 },
      error: undefined,
    })

    const { events, total, loadEvents } = mountWithContext()

    await loadEvents({ search: 'foo', limit: 50, offset: 0 })

    expect(listGlobalEventsMock).toHaveBeenCalledWith({
      query: { search: 'foo', limit: 50, offset: 0 },
    })
    expect(events.value).toHaveLength(1)
    expect(total.value).toBe(1)
  })

  it('throws on load errors', async () => {
    listGlobalEventsMock.mockResolvedValue({
      data: undefined,
      error: { status: 500, message: 'boom' },
    })

    const { loadEvents } = mountWithContext()

    await expect(loadEvents()).rejects.toEqual({ status: 500, message: 'boom' })
  })
})
