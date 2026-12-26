import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'

const deleteProjectExecutionMock = vi.fn()

vi.mock('@/feature/projects/store/projects', () => ({
  useProjectsStore: () => ({ selectedProject: { id: 'p1' } }),
}))

vi.mock('../../../../client', () => ({
  deleteProjectExecution: (...args: unknown[]) =>
    deleteProjectExecutionMock(...args),
}))

import DialogDeleteExecution from './DialogDeleteExecution.vue'

const execution = { id: '1', name: 'Run 1' }

describe('DialogDeleteExecution', () => {
  beforeEach(() => {
    deleteProjectExecutionMock.mockReset()
    deleteProjectExecutionMock.mockResolvedValue({ error: undefined })
  })

  it('deletes the execution after confirmation', async () => {
    const wrapper = mount(DialogDeleteExecution, {
      props: { execution },
      attachTo: document.body,
    })

    await wrapper.find('button[aria-label="Delete execution"]').trigger('click')
    await flushPromises()

    const deleteButton = Array.from(document.querySelectorAll('button')).find(
      (button) => button.textContent?.trim() === 'Delete'
    )!
    deleteButton.dispatchEvent(new Event('click', { bubbles: true }))
    await flushPromises()

    expect(deleteProjectExecutionMock).toHaveBeenCalledWith({
      path: { project_id: 'p1', execution_id: '1' },
    })
    expect(wrapper.emitted('deleted')).toBeTruthy()

    wrapper.unmount()
  })

  it('skips confirmation on shift-click', async () => {
    const wrapper = mount(DialogDeleteExecution, {
      props: { execution },
      attachTo: document.body,
    })

    await wrapper
      .find('button[aria-label="Delete execution"]')
      .trigger('click', { shiftKey: true })
    await flushPromises()

    expect(deleteProjectExecutionMock).toHaveBeenCalled()
    expect(wrapper.emitted('deleted')).toBeTruthy()

    wrapper.unmount()
  })
})
