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
    updated_at: '2026-01-02T00:00:00Z',
  },
])

vi.mock('../../providers/RunnersProvider', () => ({
  useRunners: () => ({
    runners,
    loadRunners: loadRunnersMock,
    updateRunner: updateRunnerMock,
    removeRunner: removeRunnerMock,
  }),
}))

vi.mock('../DialogNewRunner', () => ({
  default: { template: '<div />' },
}))
vi.mock('../DialogEditRunner', () => ({
  default: { template: '<div />' },
}))
vi.mock('../DialogDeleteRunner', () => ({
  default: { template: '<div />' },
}))

import RunnersList from './RunnersList.vue'

describe('RunnersList', () => {
  beforeEach(() => {
    loadRunnersMock.mockReset()
  })

  it('loads runners on mount and renders them', () => {
    const wrapper = mount(RunnersList)

    expect(loadRunnersMock).toHaveBeenCalled()
    expect(wrapper.text()).toContain('Runner 1')
    expect(wrapper.text()).toContain('runner-1')
    expect(wrapper.text()).toContain('abcdef…')
  })
})
