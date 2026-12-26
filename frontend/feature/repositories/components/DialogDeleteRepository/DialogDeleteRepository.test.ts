import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

const deleteProjectRepositoryMock = vi.fn()

vi.mock('@/feature/projects/store/projects', () => ({
  useProjectsStore: () => ({ selectedProject: { id: 'p1' } }),
}))

vi.mock('../../../../client', () => ({
  deleteProjectRepository: (...args: unknown[]) =>
    deleteProjectRepositoryMock(...args),
}))

import DialogDeleteRepository from './DialogDeleteRepository.vue'

const repository = { id: '1', name: 'Main', slug: 'main' }

describe('DialogDeleteRepository', () => {
  beforeEach(() => {
    deleteProjectRepositoryMock.mockReset()
    deleteProjectRepositoryMock.mockResolvedValue({
      data: { message: 'ok' },
      error: undefined,
    })
  })

  afterEach(() => {
    vi.restoreAllMocks()
  })

  it('opens a confirmation modal on a plain click and does not delete yet', async () => {
    const wrapper = mount(DialogDeleteRepository, {
      props: { repository },
      attachTo: document.body,
    })

    await wrapper
      .find('button[aria-label="Delete repository"]')
      .trigger('click')
    await flushPromises()

    expect(deleteProjectRepositoryMock).not.toHaveBeenCalled()
    expect(document.body.textContent).toContain('Delete repository')
    expect(document.body.textContent).toContain('Main')

    wrapper.unmount()
  })

  it('deletes the repository when confirming in the modal', async () => {
    const wrapper = mount(DialogDeleteRepository, {
      props: { repository },
      attachTo: document.body,
    })

    await wrapper
      .find('button[aria-label="Delete repository"]')
      .trigger('click')
    await flushPromises()

    const deleteButton = Array.from(document.querySelectorAll('button')).find(
      (button) => button.textContent === 'Delete'
    )
    expect(deleteButton).toBeTruthy()

    deleteButton!.dispatchEvent(new MouseEvent('click', { bubbles: true }))
    await flushPromises()

    expect(deleteProjectRepositoryMock).toHaveBeenCalledWith({
      path: { project_id: 'p1', repository_id: '1' },
    })
    expect(wrapper.emitted('deleted')).toBeTruthy()

    wrapper.unmount()
  })

  it('deletes immediately without the modal when shift-clicking', async () => {
    const wrapper = mount(DialogDeleteRepository, {
      props: { repository },
      attachTo: document.body,
    })

    await wrapper
      .find('button[aria-label="Delete repository"]')
      .trigger('click', { shiftKey: true })
    await flushPromises()

    expect(deleteProjectRepositoryMock).toHaveBeenCalledWith({
      path: { project_id: 'p1', repository_id: '1' },
    })
    expect(wrapper.emitted('deleted')).toBeTruthy()
    expect(document.body.textContent).not.toContain('Are you sure')

    wrapper.unmount()
  })
})
