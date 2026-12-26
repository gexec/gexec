import { mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h } from 'vue'

const listProjectExecutionsMock = vi.fn()

vi.mock('@/feature/projects/store/projects', () => ({
  useProjectsStore: () => ({ selectedProject: { id: 'p1' } }),
}))

vi.mock('../../../../client', () => ({
  listProjectExecutions: (...args: unknown[]) =>
    listProjectExecutionsMock(...args),
}))

import ExecutionsProvider from './ExecutionsProvider.vue'
import { useExecutions } from './context'

function mountWithContext() {
  let context!: NonNullable<ReturnType<typeof useExecutions>>

  const Consumer = defineComponent({
    setup() {
      context = useExecutions()
      return () => h('div')
    },
  })

  mount(ExecutionsProvider, {
    slots: {
      default: () => h(Consumer),
    },
  })

  return context
}

describe('ExecutionsProvider', () => {
  beforeEach(() => {
    listProjectExecutionsMock.mockReset()
  })

  it('starts with an empty executions list', () => {
    const { executions } = mountWithContext()

    expect(executions.value).toEqual([])
  })

  it('loads executions for the selected project', async () => {
    listProjectExecutionsMock.mockResolvedValue({
      data: { executions: [{ id: '1', name: 'Run 1' }], total: 1 },
      error: undefined,
    })

    const { executions, loadExecutions } = mountWithContext()

    await loadExecutions()

    expect(listProjectExecutionsMock).toHaveBeenCalledWith({
      path: { project_id: 'p1' },
    })
    expect(executions.value).toHaveLength(1)
  })

  it('prepends a new execution', () => {
    const { executions, addExecution } = mountWithContext()

    addExecution({ id: '1', name: 'Run 1' })

    expect(executions.value).toEqual([{ id: '1', name: 'Run 1' }])
  })

  it('removes an execution by id', () => {
    const { executions, addExecution, removeExecution } = mountWithContext()

    addExecution({ id: '1', name: 'Run 1' })
    removeExecution('1')

    expect(executions.value).toEqual([])
  })
})
