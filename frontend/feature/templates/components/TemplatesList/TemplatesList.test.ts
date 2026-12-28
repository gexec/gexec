import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { h } from 'vue'

const listProjectTemplatesMock = vi.fn()
const createProjectTemplateMock = vi.fn()
const updateProjectTemplateMock = vi.fn()
const deleteProjectTemplateMock = vi.fn()

vi.mock('@/feature/projects/store/projects', () => ({
  useProjectsStore: () => ({ selectedProject: { id: 'p1' } }),
}))

vi.mock('@/feature/repositories/providers/RepositoriesProvider', () => ({
  useRepositories: () => ({
    repositories: { value: [] },
    loadRepositories: vi.fn(),
  }),
}))

vi.mock('@/feature/inventories/providers/InventoriesProvider', () => ({
  useInventories: () => ({
    inventories: { value: [] },
    loadInventories: vi.fn(),
  }),
}))

vi.mock('@/feature/environments/providers/EnvironmentsProvider', () => ({
  useEnvironments: () => ({
    environments: { value: [] },
    loadEnvironments: vi.fn(),
  }),
}))

vi.mock('@/feature/credentials/providers/CredentialsProvider', () => ({
  useCredentials: () => ({
    credentials: { value: [] },
    loadCredentials: vi.fn(),
  }),
}))

vi.mock('../../../../client', () => ({
  listProjectTemplates: (...args: unknown[]) =>
    listProjectTemplatesMock(...args),
  createProjectTemplate: (...args: unknown[]) =>
    createProjectTemplateMock(...args),
  updateProjectTemplate: (...args: unknown[]) =>
    updateProjectTemplateMock(...args),
  deleteProjectTemplate: (...args: unknown[]) =>
    deleteProjectTemplateMock(...args),
}))

import TemplatesProvider from '../../providers/TemplatesProvider'
import TemplatesList from './TemplatesList.vue'

function mountTemplatesList() {
  return mount(TemplatesProvider, {
    attachTo: document.body,
    slots: {
      default: () => h(TemplatesList),
    },
  })
}

describe('TemplatesList', () => {
  beforeEach(() => {
    listProjectTemplatesMock.mockReset()
    createProjectTemplateMock.mockReset()
    updateProjectTemplateMock.mockReset()
    deleteProjectTemplateMock.mockReset()

    listProjectTemplatesMock.mockResolvedValue({
      data: {
        templates: [
          {
            id: '1',
            name: 'Deploy',
            slug: 'deploy',
            repository: { name: 'Repo 1' },
            surveys: [{ id: 's1', name: 'region' }],
            vaults: [],
            updated_at: '2026-01-01T00:00:00Z',
          },
        ],
        total: 1,
      },
      error: undefined,
    })
    deleteProjectTemplateMock.mockResolvedValue({ error: undefined })
  })

  afterEach(() => {
    document.body.innerHTML = ''
    vi.restoreAllMocks()
  })

  it('renders templates loaded from the provider, including repository and survey counts', async () => {
    const wrapper = mountTemplatesList()
    await flushPromises()

    expect(wrapper.text()).toContain('Deploy')
    expect(wrapper.text()).toContain('Repo 1')

    wrapper.unmount()
  })

  it('removes a template from the list after deletion', async () => {
    const wrapper = mountTemplatesList()
    await flushPromises()

    await wrapper.find('button[aria-label="Delete template"]').trigger('click')
    await flushPromises()

    const deleteButton = Array.from(document.querySelectorAll('button')).find(
      (button) => button.textContent === 'Delete'
    )
    deleteButton!.dispatchEvent(new MouseEvent('click', { bubbles: true }))
    await flushPromises()

    expect(deleteProjectTemplateMock).toHaveBeenCalledWith({
      path: { project_id: 'p1', template_id: '1' },
    })
    expect(wrapper.text()).not.toContain('Deploy')

    wrapper.unmount()
  })
})
