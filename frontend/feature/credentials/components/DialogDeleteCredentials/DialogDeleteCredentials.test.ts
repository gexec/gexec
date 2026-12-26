import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

const deleteProjectCredentialMock = vi.fn()

vi.mock('@/feature/projects/store/projects', () => ({
  useProjectsStore: () => ({ selectedProject: { id: 'p1' } }),
}))

vi.mock('../../../../client', () => ({
  deleteProjectCredential: (...args: unknown[]) =>
    deleteProjectCredentialMock(...args),
}))

import DialogDeleteCredentials from './DialogDeleteCredentials.vue'

const credential = { id: '1', name: 'API key', slug: 'api-key' }

describe('DialogDeleteCredentials', () => {
  beforeEach(() => {
    deleteProjectCredentialMock.mockReset()
    deleteProjectCredentialMock.mockResolvedValue({
      data: { message: 'ok' },
      error: undefined,
    })
  })

  afterEach(() => {
    vi.restoreAllMocks()
  })

  it('opens a confirmation modal on a plain click and does not delete yet', async () => {
    const wrapper = mount(DialogDeleteCredentials, {
      props: { credential },
      attachTo: document.body,
    })

    await wrapper
      .find('button[aria-label="Delete credential"]')
      .trigger('click')
    await flushPromises()

    expect(deleteProjectCredentialMock).not.toHaveBeenCalled()
    expect(document.body.textContent).toContain('Delete credential')
    expect(document.body.textContent).toContain('API key')

    wrapper.unmount()
  })

  it('deletes the credential when confirming in the modal', async () => {
    const wrapper = mount(DialogDeleteCredentials, {
      props: { credential },
      attachTo: document.body,
    })

    await wrapper
      .find('button[aria-label="Delete credential"]')
      .trigger('click')
    await flushPromises()

    const deleteButton = Array.from(document.querySelectorAll('button')).find(
      (button) => button.textContent === 'Delete'
    )
    expect(deleteButton).toBeTruthy()

    deleteButton!.dispatchEvent(new MouseEvent('click', { bubbles: true }))
    await flushPromises()

    expect(deleteProjectCredentialMock).toHaveBeenCalledWith({
      path: { project_id: 'p1', credential_id: '1' },
    })
    expect(wrapper.emitted('deleted')).toBeTruthy()

    wrapper.unmount()
  })

  it('deletes immediately without the modal when shift-clicking', async () => {
    const wrapper = mount(DialogDeleteCredentials, {
      props: { credential },
      attachTo: document.body,
    })

    await wrapper
      .find('button[aria-label="Delete credential"]')
      .trigger('click', { shiftKey: true })
    await flushPromises()

    expect(deleteProjectCredentialMock).toHaveBeenCalledWith({
      path: { project_id: 'p1', credential_id: '1' },
    })
    expect(wrapper.emitted('deleted')).toBeTruthy()
    expect(document.body.textContent).not.toContain('Are you sure')

    wrapper.unmount()
  })
})
