import { mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h } from 'vue'

const listGlobalRunnersMock = vi.fn()

vi.mock('../../../../client', () => ({
  listGlobalRunners: (...args: unknown[]) => listGlobalRunnersMock(...args),
}))

import GlobalRunnersProvider from './GlobalRunnersProvider.vue'
import { useGlobalRunners } from './context'

function mountWithContext() {
  let context!: NonNullable<ReturnType<typeof useGlobalRunners>>

  const Consumer = defineComponent({
    setup() {
      context = useGlobalRunners()
      return () => h('div')
    },
  })

  mount(GlobalRunnersProvider, {
    slots: {
      default: () => h(Consumer),
    },
  })

  return context
}

describe('GlobalRunnersProvider', () => {
  beforeEach(() => {
    listGlobalRunnersMock.mockReset()
  })

  it('starts with an empty runners list', () => {
    const { runners } = mountWithContext()

    expect(runners.value).toEqual([])
  })

  it('loads all global runners', async () => {
    listGlobalRunnersMock.mockResolvedValue({
      data: { runners: [{ id: '1', name: 'Runner 1' }], total: 1 },
      error: undefined,
    })

    const { runners, loadRunners } = mountWithContext()

    await loadRunners()

    expect(listGlobalRunnersMock).toHaveBeenCalled()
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
