import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

const deleteProjectEnvironmentMock = vi.fn()

vi.mock('@/feature/projects/store/projects', () => ({
  useProjectsStore: () => ({ selectedProject: { id: 'p1' } }),
}))

vi.mock('../../../../client', () => ({
  deleteProjectEnvironment: (...args: unknown[]) =>
    deleteProjectEnvironmentMock(...args),
}))

import DialogDeleteEnvironment from './DialogDeleteEnvironment.vue'

const environment = { id: '1', name: 'Production' }

describe('DialogDeleteEnvironment', () => {
  beforeEach(() => {
    deleteProjectEnvironmentMock.mockReset()
  })

  afterEach(() => {
    document.body.innerHTML = ''
    vi.restoreAllMocks()
  })

  it('deletes the environment after confirmation', async () => {
    deleteProjectEnvironmentMock.mockResolvedValue({ error: undefined })

    const wrapper = mount(DialogDeleteEnvironment, {
      props: { environment },
      attachTo: document.body,
    })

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
    expect(wrapper.emitted('deleted')).toBeTruthy()

    wrapper.unmount()
  })

  it('skips confirmation on shift-click', async () => {
    deleteProjectEnvironmentMock.mockResolvedValue({ error: undefined })

    const wrapper = mount(DialogDeleteEnvironment, {
      props: { environment },
      attachTo: document.body,
    })

    await wrapper
      .find('button[aria-label="Delete environment"]')
      .trigger('click', { shiftKey: true })
    await flushPromises()

    expect(deleteProjectEnvironmentMock).toHaveBeenCalledWith({
      path: { project_id: 'p1', environment_id: '1' },
    })

    wrapper.unmount()
  })
})
