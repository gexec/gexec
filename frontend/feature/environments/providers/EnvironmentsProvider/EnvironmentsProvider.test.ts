import { mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h } from 'vue'

const listProjectEnvironmentsMock = vi.fn()

vi.mock('@/feature/projects/store/projects', () => ({
  useProjectsStore: () => ({ selectedProject: { id: 'p1' } }),
}))

vi.mock('../../../../client', () => ({
  listProjectEnvironments: (...args: unknown[]) =>
    listProjectEnvironmentsMock(...args),
}))

import EnvironmentsProvider from './EnvironmentsProvider.vue'
import { useEnvironments } from './context'

function mountWithContext() {
  let context!: NonNullable<ReturnType<typeof useEnvironments>>

  const Consumer = defineComponent({
    setup() {
      context = useEnvironments()
      return () => h('div')
    },
  })

  mount(EnvironmentsProvider, {
    slots: {
      default: () => h(Consumer),
    },
  })

  return context
}

describe('EnvironmentsProvider', () => {
  beforeEach(() => {
    listProjectEnvironmentsMock.mockReset()
  })

  it('starts with an empty environments list', () => {
    const { environments } = mountWithContext()

    expect(environments.value).toEqual([])
  })

  it('loads environments for the selected project', async () => {
    listProjectEnvironmentsMock.mockResolvedValue({
      data: { environments: [{ id: '1', name: 'Production' }], total: 1 },
      error: undefined,
    })

    const { environments, loadEnvironments } = mountWithContext()

    await loadEnvironments()

    expect(listProjectEnvironmentsMock).toHaveBeenCalledWith({
      path: { project_id: 'p1' },
    })
    expect(environments.value).toHaveLength(1)
  })

  it('prepends a new environment', () => {
    const { environments, addEnvironment } = mountWithContext()

    addEnvironment({ id: '1', name: 'Production' })

    expect(environments.value).toEqual([{ id: '1', name: 'Production' }])
  })

  it('updates an existing environment by id', () => {
    const { environments, addEnvironment, updateEnvironment } =
      mountWithContext()

    addEnvironment({ id: '1', name: 'Production' })
    updateEnvironment({ id: '1', name: 'Renamed' })

    expect(environments.value).toEqual([{ id: '1', name: 'Renamed' }])
  })

  it('removes an environment by id', () => {
    const { environments, addEnvironment, removeEnvironment } =
      mountWithContext()

    addEnvironment({ id: '1', name: 'Production' })
    removeEnvironment('1')

    expect(environments.value).toEqual([])
  })
})
