import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

const deleteProjectMock = vi.fn()

vi.mock('../../../../client', () => ({
  deleteProject: (...args: unknown[]) => deleteProjectMock(...args),
}))

import DialogDeleteProject from './DialogDeleteProject.vue'

const project = {
  id: '1',
  name: 'Infra',
  slug: 'infra',
  created_at: '2026-01-01T00:00:00Z',
  updated_at: '2026-01-01T00:00:00Z',
}

describe('DialogDeleteProject', () => {
  beforeEach(() => {
    deleteProjectMock.mockReset()
    deleteProjectMock.mockResolvedValue({
      data: { message: 'ok' },
      error: undefined,
    })
  })

  afterEach(() => {
    vi.restoreAllMocks()
  })

  it('opens a confirmation modal on a plain click and does not delete yet', async () => {
    const wrapper = mount(DialogDeleteProject, {
      props: { project },
      attachTo: document.body,
    })

    await wrapper.find('button[aria-label="Delete project"]').trigger('click')
    await flushPromises()

    expect(deleteProjectMock).not.toHaveBeenCalled()
    expect(document.body.textContent).toContain('Delete project')
    expect(document.body.textContent).toContain('Infra')

    wrapper.unmount()
  })

  it('deletes the project when confirming in the modal', async () => {
    const wrapper = mount(DialogDeleteProject, {
      props: { project },
      attachTo: document.body,
    })

    await wrapper.find('button[aria-label="Delete project"]').trigger('click')
    await flushPromises()

    const deleteButton = Array.from(document.querySelectorAll('button')).find(
      (button) => button.textContent === 'Delete'
    )
    expect(deleteButton).toBeTruthy()

    deleteButton!.dispatchEvent(new MouseEvent('click', { bubbles: true }))
    await flushPromises()

    expect(deleteProjectMock).toHaveBeenCalledWith({
      path: { project_id: '1' },
    })
    expect(wrapper.emitted('deleted')).toBeTruthy()

    wrapper.unmount()
  })

  it('cancels without deleting', async () => {
    const wrapper = mount(DialogDeleteProject, {
      props: { project },
      attachTo: document.body,
    })

    await wrapper.find('button[aria-label="Delete project"]').trigger('click')
    await flushPromises()

    const cancelButton = Array.from(document.querySelectorAll('button')).find(
      (button) => button.textContent === 'Cancel'
    )

    cancelButton!.dispatchEvent(new MouseEvent('click', { bubbles: true }))
    await flushPromises()

    expect(deleteProjectMock).not.toHaveBeenCalled()

    wrapper.unmount()
  })

  it('deletes immediately without the modal when shift-clicking', async () => {
    const wrapper = mount(DialogDeleteProject, {
      props: { project },
      attachTo: document.body,
    })

    await wrapper
      .find('button[aria-label="Delete project"]')
      .trigger('click', { shiftKey: true })
    await flushPromises()

    expect(deleteProjectMock).toHaveBeenCalledWith({
      path: { project_id: '1' },
    })
    expect(wrapper.emitted('deleted')).toBeTruthy()
    expect(document.body.textContent).not.toContain('Are you sure')

    wrapper.unmount()
  })
})
