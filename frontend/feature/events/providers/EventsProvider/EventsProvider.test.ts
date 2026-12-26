import { mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h } from 'vue'

const listProjectEventsMock = vi.fn()

vi.mock('@/feature/projects/store/projects', () => ({
  useProjectsStore: () => ({ selectedProject: { id: 'p1' } }),
}))

vi.mock('../../../../client', () => ({
  listProjectEvents: (...args: unknown[]) => listProjectEventsMock(...args),
}))

import EventsProvider from './EventsProvider.vue'
import { useEvents } from './context'

function mountWithContext() {
  let context!: NonNullable<ReturnType<typeof useEvents>>

  const Consumer = defineComponent({
    setup() {
      context = useEvents()
      return () => h('div')
    },
  })

  mount(EventsProvider, {
    slots: {
      default: () => h(Consumer),
    },
  })

  return context
}

describe('EventsProvider', () => {
  beforeEach(() => {
    listProjectEventsMock.mockReset()
  })

  it('starts with an empty events list', () => {
    const { events, total } = mountWithContext()

    expect(events.value).toEqual([])
    expect(total.value).toBe(0)
  })

  it('loads events for the selected project', async () => {
    listProjectEventsMock.mockResolvedValue({
      data: { events: [{ object_id: '1', action: 'create' }], total: 1 },
      error: undefined,
    })

    const { events, total, loadEvents } = mountWithContext()

    await loadEvents({ search: 'foo', limit: 50, offset: 0 })

    expect(listProjectEventsMock).toHaveBeenCalledWith({
      path: { project_id: 'p1' },
      query: { search: 'foo', limit: 50, offset: 0 },
    })
    expect(events.value).toHaveLength(1)
    expect(total.value).toBe(1)
  })

  it('handles load errors without throwing', async () => {
    listProjectEventsMock.mockResolvedValue({
      data: undefined,
      error: { status: 500, message: 'boom' },
    })

    const { events, loadEvents } = mountWithContext()

    await loadEvents()

    expect(events.value).toEqual([])
  })
})
