import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { h, ref } from 'vue'

const listProjectRepositoriesMock = vi.fn()
const createProjectRepositoryMock = vi.fn()
const updateProjectRepositoryMock = vi.fn()
const deleteProjectRepositoryMock = vi.fn()

vi.mock('@/feature/projects/store/projects', () => ({
  useProjectsStore: () => ({ selectedProject: { id: 'p1' } }),
}))

vi.mock('@/feature/credentials/providers/CredentialsProvider', () => ({
  useCredentials: () => ({
    credentials: ref([{ id: 'c1', name: 'Cred 1' }]),
    isLoading: ref(false),
    loadCredentials: vi.fn(),
  }),
}))

vi.mock('../../../../client', () => ({
  listProjectRepositories: (...args: unknown[]) =>
    listProjectRepositoriesMock(...args),
  createProjectRepository: (...args: unknown[]) =>
    createProjectRepositoryMock(...args),
  updateProjectRepository: (...args: unknown[]) =>
    updateProjectRepositoryMock(...args),
  deleteProjectRepository: (...args: unknown[]) =>
    deleteProjectRepositoryMock(...args),
}))

import RepositoriesProvider from '../../providers/RepositoriesProvider'
import RepositoriesList from './RepositoriesList.vue'

function mountRepositoriesList() {
  return mount(RepositoriesProvider, {
    attachTo: document.body,
    slots: {
      default: () => h(RepositoriesList),
    },
  })
}

describe('RepositoriesList', () => {
  beforeEach(() => {
    listProjectRepositoriesMock.mockReset()
    createProjectRepositoryMock.mockReset()
    updateProjectRepositoryMock.mockReset()
    deleteProjectRepositoryMock.mockReset()

    listProjectRepositoriesMock.mockResolvedValue({
      data: {
        repositories: [
          {
            id: '1',
            name: 'Main',
            slug: 'main',
            branch: 'main',
            updated_at: '2026-01-01T00:00:00Z',
          },
        ],
        total: 1,
      },
      error: undefined,
    })
    deleteProjectRepositoryMock.mockResolvedValue({
      data: { message: 'ok' },
      error: undefined,
    })
  })

  afterEach(() => {
    vi.restoreAllMocks()
  })

  it('renders repositories loaded from the provider', async () => {
    const wrapper = mountRepositoriesList()
    await flushPromises()

    expect(wrapper.text()).toContain('Main')

    wrapper.unmount()
  })

  it('removes a repository from the list after deletion', async () => {
    const wrapper = mountRepositoriesList()
    await flushPromises()

    await wrapper
      .find('button[aria-label="Delete repository"]')
      .trigger('click')
    await flushPromises()

    const deleteButton = Array.from(document.querySelectorAll('button')).find(
      (button) => button.textContent === 'Delete'
    )
    deleteButton!.dispatchEvent(new MouseEvent('click', { bubbles: true }))
    await flushPromises()

    expect(deleteProjectRepositoryMock).toHaveBeenCalledWith({
      path: { project_id: 'p1', repository_id: '1' },
    })
    expect(wrapper.text()).not.toContain('Main')

    wrapper.unmount()
  })
})
