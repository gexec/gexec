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
    project_display: 'Acme',
    user_id: 'u1',
    user_display: 'Jane Doe',
    created_at: '2026-01-02T00:00:00Z',
  },
  {
    object_id: 'obj-2',
    object_display: 'some-user',
    object_type: 'user',
    action: 'update',
    user_id: 'u2',
    user_handle: 'jdoe',
    created_at: '2026-01-03T00:00:00Z',
  },
])

vi.mock('../../providers/GlobalEventsProvider', () => ({
  useGlobalEvents: () => ({
    events,
    total: ref(2),
    isLoading: ref(false),
    loadEvents: loadEventsMock,
  }),
}))

import GlobalEventsList from './GlobalEventsList.vue'

describe('GlobalEventsList', () => {
  beforeEach(() => {
    loadEventsMock.mockReset()
  })

  it('loads events on mount and renders them with project column', () => {
    const wrapper = mount(GlobalEventsList)

    expect(loadEventsMock).toHaveBeenCalledWith({
      search: undefined,
      limit: 50,
      offset: 0,
    })
    expect(wrapper.text()).toContain('my-credential')
    expect(wrapper.text()).toContain('Acme')
    expect(wrapper.text()).toContain('some-user')
    expect(wrapper.text()).toContain('—')
  })
})
