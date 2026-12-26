import { mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'

const loadRunnersMock = vi.fn()
const updateRunnerMock = vi.fn()
const removeRunnerMock = vi.fn()

const runners = ref([
  {
    id: '1',
    name: 'Runner 1',
    slug: 'runner-1',
    token: 'abcdef123456',
    project: { id: 'p1', name: 'Project 1' },
    updated_at: '2026-01-02T00:00:00Z',
  },
  {
    id: '2',
    name: 'Runner 2',
    slug: 'runner-2',
    token: 'ghijkl123456',
    updated_at: '2026-01-02T00:00:00Z',
  },
])

vi.mock('../../providers/GlobalRunnersProvider', () => ({
  useGlobalRunners: () => ({
    runners,
    loadRunners: loadRunnersMock,
    updateRunner: updateRunnerMock,
    removeRunner: removeRunnerMock,
  }),
}))

vi.mock('../DialogNewGlobalRunner', () => ({
  default: { template: '<div />' },
}))
vi.mock('../DialogEditGlobalRunner', () => ({
  default: { template: '<div />' },
}))
vi.mock('../DialogDeleteGlobalRunner', () => ({
  default: { template: '<div />' },
}))

import GlobalRunnersList from './GlobalRunnersList.vue'

describe('GlobalRunnersList', () => {
  beforeEach(() => {
    loadRunnersMock.mockReset()
  })

  it('loads runners on mount and renders project assignment', () => {
    const wrapper = mount(GlobalRunnersList)

    expect(loadRunnersMock).toHaveBeenCalled()
    expect(wrapper.text()).toContain('Runner 1')
    expect(wrapper.text()).toContain('Project 1')
    expect(wrapper.text()).toContain('Unassigned')
  })
})
