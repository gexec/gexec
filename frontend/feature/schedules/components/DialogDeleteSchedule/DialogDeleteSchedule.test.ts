import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

const deleteProjectScheduleMock = vi.fn()

vi.mock('@/feature/projects/store/projects', () => ({
  useProjectsStore: () => ({ selectedProject: { id: 'p1' } }),
}))

vi.mock('../../../../client', () => ({
  deleteProjectSchedule: (...args: unknown[]) =>
    deleteProjectScheduleMock(...args),
}))

import DialogDeleteSchedule from './DialogDeleteSchedule.vue'

const schedule = { id: '1', name: 'Nightly' }

describe('DialogDeleteSchedule', () => {
  beforeEach(() => {
    deleteProjectScheduleMock.mockReset()
  })

  afterEach(() => {
    document.body.innerHTML = ''
    vi.restoreAllMocks()
  })

  it('deletes the schedule after confirmation', async () => {
    deleteProjectScheduleMock.mockResolvedValue({ error: undefined })

    const wrapper = mount(DialogDeleteSchedule, {
      props: { schedule },
      attachTo: document.body,
    })

    await wrapper.find('button[aria-label="Delete schedule"]').trigger('click')
    await flushPromises()

    const deleteButton = Array.from(document.querySelectorAll('button')).find(
      (button) => button.textContent === 'Delete'
    )
    deleteButton!.dispatchEvent(new MouseEvent('click', { bubbles: true }))
    await flushPromises()

    expect(deleteProjectScheduleMock).toHaveBeenCalledWith({
      path: { project_id: 'p1', schedule_id: '1' },
    })
    expect(wrapper.emitted('deleted')).toBeTruthy()

    wrapper.unmount()
  })

  it('skips confirmation on shift-click', async () => {
    deleteProjectScheduleMock.mockResolvedValue({ error: undefined })

    const wrapper = mount(DialogDeleteSchedule, {
      props: { schedule },
      attachTo: document.body,
    })

    await wrapper
      .find('button[aria-label="Delete schedule"]')
      .trigger('click', { shiftKey: true })
    await flushPromises()

    expect(deleteProjectScheduleMock).toHaveBeenCalledWith({
      path: { project_id: 'p1', schedule_id: '1' },
    })

    wrapper.unmount()
  })
})
