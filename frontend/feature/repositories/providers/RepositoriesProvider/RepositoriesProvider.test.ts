import { mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h } from 'vue'

const listProjectRepositoriesMock = vi.fn()

vi.mock('@/feature/projects/store/projects', () => ({
  useProjectsStore: () => ({ selectedProject: { id: 'p1' } }),
}))

vi.mock('../../../../client', () => ({
  listProjectRepositories: (...args: unknown[]) =>
    listProjectRepositoriesMock(...args),
}))

import RepositoriesProvider from './RepositoriesProvider.vue'
import { useRepositories } from './context'

function mountWithContext() {
  let context!: NonNullable<ReturnType<typeof useRepositories>>

  const Consumer = defineComponent({
    setup() {
      context = useRepositories()
      return () => h('div')
    },
  })

  mount(RepositoriesProvider, {
    slots: {
      default: () => h(Consumer),
    },
  })

  return context
}

describe('RepositoriesProvider', () => {
  beforeEach(() => {
    listProjectRepositoriesMock.mockReset()
  })

  it('starts with an empty repositories list', () => {
    const { repositories } = mountWithContext()

    expect(repositories.value).toEqual([])
  })

  it('loads repositories for the selected project', async () => {
    listProjectRepositoriesMock.mockResolvedValue({
      data: { repositories: [{ id: '1', name: 'Main' }], total: 1 },
      error: undefined,
    })

    const { repositories, loadRepositories } = mountWithContext()

    await loadRepositories()

    expect(listProjectRepositoriesMock).toHaveBeenCalledWith({
      path: { project_id: 'p1' },
    })
    expect(repositories.value).toHaveLength(1)
  })

  it('prepends a new repository', () => {
    const { repositories, addRepository } = mountWithContext()

    addRepository({ id: '1', name: 'Main' })

    expect(repositories.value).toEqual([{ id: '1', name: 'Main' }])
  })

  it('updates an existing repository by id', () => {
    const { repositories, addRepository, updateRepository } =
      mountWithContext()

    addRepository({ id: '1', name: 'Main' })
    updateRepository({ id: '1', name: 'Renamed' })

    expect(repositories.value).toEqual([{ id: '1', name: 'Renamed' }])
  })

  it('removes a repository by id', () => {
    const { repositories, addRepository, removeRepository } =
      mountWithContext()

    addRepository({ id: '1', name: 'Main' })
    removeRepository('1')

    expect(repositories.value).toEqual([])
  })
})
