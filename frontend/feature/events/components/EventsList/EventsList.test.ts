import { mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'

const loadEventsMock = vi.fn()

const events = ref([
  {
    object_id: 'obj-1',
    object_display: 'my-credential',
    object_type: 'credential',
    action: 'create',
    user_id: 'u1',
    user_display: 'Jane Doe',
    created_at: '2026-01-02T00:00:00Z',
  },
  {
    object_id: 'obj-2',
    object_display: 'my-project',
    object_type: 'project',
    action: 'delete',
    user_id: 'u2',
    user_handle: 'jdoe',
    created_at: '2026-01-03T00:00:00Z',
  },
])

vi.mock('../../providers/EventsProvider', () => ({
  useEvents: () => ({
    events,
    total: ref(120),
    isLoading: ref(false),
    loadEvents: loadEventsMock,
  }),
}))

import EventsList from './EventsList.vue'

describe('EventsList', () => {
  beforeEach(() => {
    loadEventsMock.mockReset()
  })

  it('loads events on mount and renders them', () => {
    const wrapper = mount(EventsList)

    expect(loadEventsMock).toHaveBeenCalledWith({
      search: undefined,
      limit: 50,
      offset: 0,
    })
    expect(wrapper.text()).toContain('my-credential')
    expect(wrapper.text()).toContain('Jane Doe')
    expect(wrapper.text()).toContain('my-project')
    expect(wrapper.text()).toContain('jdoe')
    expect(wrapper.text()).toContain('120 event(s) total')
  })

  it('advances to the next page on click', async () => {
    const wrapper = mount(EventsList)
    loadEventsMock.mockClear()

    await wrapper.findAll('button').at(-1)!.trigger('click')

    expect(loadEventsMock).toHaveBeenCalledWith({
      search: undefined,
      limit: 50,
      offset: 50,
    })
  })
})
