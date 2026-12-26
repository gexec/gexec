import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { h } from 'vue'

const listProjectCredentialsMock = vi.fn()
const createProjectCredentialMock = vi.fn()
const updateProjectCredentialMock = vi.fn()
const deleteProjectCredentialMock = vi.fn()

vi.mock('@/feature/projects/store/projects', () => ({
  useProjectsStore: () => ({ selectedProject: { id: 'p1' } }),
}))

vi.mock('../../../../client', () => ({
  listProjectCredentials: (...args: unknown[]) =>
    listProjectCredentialsMock(...args),
  createProjectCredential: (...args: unknown[]) =>
    createProjectCredentialMock(...args),
  updateProjectCredential: (...args: unknown[]) =>
    updateProjectCredentialMock(...args),
  deleteProjectCredential: (...args: unknown[]) =>
    deleteProjectCredentialMock(...args),
}))

import CredentialsProvider from '../../providers/CredentialsProvider'
import CredentialsList from './CredentialsList.vue'

function mountCredentialsList() {
  return mount(CredentialsProvider, {
    attachTo: document.body,
    slots: {
      default: () => h(CredentialsList),
    },
  })
}

describe('CredentialsList', () => {
  beforeEach(() => {
    listProjectCredentialsMock.mockReset()
    createProjectCredentialMock.mockReset()
    updateProjectCredentialMock.mockReset()
    deleteProjectCredentialMock.mockReset()

    listProjectCredentialsMock.mockResolvedValue({
      data: {
        credentials: [
          {
            id: '1',
            name: 'Prod',
            slug: 'prod',
            kind: 'empty',
            updated_at: '2026-01-01T00:00:00Z',
          },
        ],
        total: 1,
      },
      error: undefined,
    })
    deleteProjectCredentialMock.mockResolvedValue({
      data: { message: 'ok' },
      error: undefined,
    })
  })

  afterEach(() => {
    vi.restoreAllMocks()
  })

  it('renders credentials loaded from the provider', async () => {
    const wrapper = mountCredentialsList()
    await flushPromises()

    expect(wrapper.text()).toContain('Prod')

    wrapper.unmount()
  })

  it('removes a credential from the list after deletion', async () => {
    const wrapper = mountCredentialsList()
    await flushPromises()

    await wrapper
      .find('button[aria-label="Delete credential"]')
      .trigger('click')
    await flushPromises()

    const deleteButton = Array.from(document.querySelectorAll('button')).find(
      (button) => button.textContent === 'Delete'
    )
    deleteButton!.dispatchEvent(new MouseEvent('click', { bubbles: true }))
    await flushPromises()

    expect(deleteProjectCredentialMock).toHaveBeenCalledWith({
      path: { project_id: 'p1', credential_id: '1' },
    })
    expect(wrapper.text()).not.toContain('Prod')

    wrapper.unmount()
  })
})
