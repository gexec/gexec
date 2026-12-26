import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { h } from 'vue'

const listProjectEnvironmentsMock = vi.fn()
const createProjectEnvironmentMock = vi.fn()
const updateProjectEnvironmentMock = vi.fn()
const deleteProjectEnvironmentMock = vi.fn()

vi.mock('@/feature/projects/store/projects', () => ({
  useProjectsStore: () => ({ selectedProject: { id: 'p1' } }),
}))

vi.mock('../../../../client', () => ({
  listProjectEnvironments: (...args: unknown[]) =>
    listProjectEnvironmentsMock(...args),
  createProjectEnvironment: (...args: unknown[]) =>
    createProjectEnvironmentMock(...args),
  updateProjectEnvironment: (...args: unknown[]) =>
    updateProjectEnvironmentMock(...args),
  deleteProjectEnvironment: (...args: unknown[]) =>
    deleteProjectEnvironmentMock(...args),
}))

import EnvironmentsProvider from '../../providers/EnvironmentsProvider'
import EnvironmentsList from './EnvironmentsList.vue'

function mountEnvironmentsList() {
  return mount(EnvironmentsProvider, {
    attachTo: document.body,
    slots: {
      default: () => h(EnvironmentsList),
    },
  })
}

describe('EnvironmentsList', () => {
  beforeEach(() => {
    listProjectEnvironmentsMock.mockReset()
    createProjectEnvironmentMock.mockReset()
    updateProjectEnvironmentMock.mockReset()
    deleteProjectEnvironmentMock.mockReset()

    listProjectEnvironmentsMock.mockResolvedValue({
      data: {
        environments: [
          {
            id: '1',
            name: 'Production',
            slug: 'production',
            secrets: [{ id: 's1', name: 'API_KEY', kind: 'var' }],
            values: [],
            updated_at: '2026-01-01T00:00:00Z',
          },
        ],
        total: 1,
      },
      error: undefined,
    })
    deleteProjectEnvironmentMock.mockResolvedValue({ error: undefined })
  })

  afterEach(() => {
    document.body.innerHTML = ''
    vi.restoreAllMocks()
  })

  it('renders environments loaded from the provider, including secret counts', async () => {
    const wrapper = mountEnvironmentsList()
    await flushPromises()

    expect(wrapper.text()).toContain('Production')
    expect(wrapper.text()).toContain('1')

    wrapper.unmount()
  })

  it('removes an environment from the list after deletion', async () => {
    const wrapper = mountEnvironmentsList()
    await flushPromises()

    await wrapper
      .find('button[aria-label="Delete environment"]')
      .trigger('click')
    await flushPromises()

    const deleteButton = Array.from(document.querySelectorAll('button')).find(
      (button) => button.textContent === 'Delete'
    )
    deleteButton!.dispatchEvent(new MouseEvent('click', { bubbles: true }))
    await flushPromises()

    expect(deleteProjectEnvironmentMock).toHaveBeenCalledWith({
      path: { project_id: 'p1', environment_id: '1' },
    })
    expect(wrapper.text()).not.toContain('Production')

    wrapper.unmount()
  })
})
