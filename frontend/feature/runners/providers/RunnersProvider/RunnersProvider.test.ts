import { mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h } from 'vue'

const listProjectRunnersMock = vi.fn()

vi.mock('@/feature/projects/store/projects', () => ({
  useProjectsStore: () => ({ selectedProject: { id: 'p1' } }),
}))

vi.mock('../../../../client', () => ({
  listProjectRunners: (...args: unknown[]) => listProjectRunnersMock(...args),
}))

import RunnersProvider from './RunnersProvider.vue'
import { useRunners } from './context'

function mountWithContext() {
  let context!: NonNullable<ReturnType<typeof useRunners>>

  const Consumer = defineComponent({
    setup() {
      context = useRunners()
      return () => h('div')
    },
  })

  mount(RunnersProvider, {
    slots: {
      default: () => h(Consumer),
    },
  })

  return context
}

describe('RunnersProvider', () => {
  beforeEach(() => {
    listProjectRunnersMock.mockReset()
  })

  it('starts with an empty runners list', () => {
    const { runners } = mountWithContext()

    expect(runners.value).toEqual([])
  })

  it('loads runners for the selected project', async () => {
    listProjectRunnersMock.mockResolvedValue({
      data: { runners: [{ id: '1', name: 'Runner 1' }], total: 1 },
      error: undefined,
    })

    const { runners, loadRunners } = mountWithContext()

    await loadRunners()

    expect(listProjectRunnersMock).toHaveBeenCalledWith({
      path: { project_id: 'p1' },
    })
    expect(runners.value).toHaveLength(1)
  })

  it('prepends a new runner', () => {
    const { runners, addRunner } = mountWithContext()

    addRunner({ id: '1', name: 'Runner 1' })

    expect(runners.value).toEqual([{ id: '1', name: 'Runner 1' }])
  })

  it('updates an existing runner by id', () => {
    const { runners, addRunner, updateRunner } = mountWithContext()

    addRunner({ id: '1', name: 'Runner 1' })
    updateRunner({ id: '1', name: 'Renamed' })

    expect(runners.value).toEqual([{ id: '1', name: 'Renamed' }])
  })

  it('removes a runner by id', () => {
    const { runners, addRunner, removeRunner } = mountWithContext()

    addRunner({ id: '1', name: 'Runner 1' })
    removeRunner('1')

    expect(runners.value).toEqual([])
  })
})
