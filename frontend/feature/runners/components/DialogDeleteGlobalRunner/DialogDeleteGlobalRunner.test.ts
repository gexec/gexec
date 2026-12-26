import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

const deleteGlobalRunnerMock = vi.fn()

vi.mock('../../../../client', () => ({
  deleteGlobalRunner: (...args: unknown[]) => deleteGlobalRunnerMock(...args),
}))

import DialogDeleteGlobalRunner from './DialogDeleteGlobalRunner.vue'

const runner = { id: 'r1', name: 'Runner 1' }

describe('DialogDeleteGlobalRunner', () => {
  beforeEach(() => {
    deleteGlobalRunnerMock.mockReset()
    deleteGlobalRunnerMock.mockResolvedValue({ error: undefined })
  })

  afterEach(() => {
    document.body.innerHTML = ''
    vi.restoreAllMocks()
  })

  it('deletes the runner after confirming', async () => {
    const wrapper = mount(DialogDeleteGlobalRunner, {
      props: { runner },
      attachTo: document.body,
    })

    await wrapper.find('button').trigger('click')
    await flushPromises()

    const deleteButton = Array.from(
      document.querySelectorAll('button')
    ).find((button) => button.textContent === 'Delete')!
    deleteButton.dispatchEvent(new MouseEvent('click', { bubbles: true }))
    await flushPromises()

    expect(deleteGlobalRunnerMock).toHaveBeenCalledWith({
      path: { runner_id: 'r1' },
    })
    expect(wrapper.emitted('deleted')).toBeTruthy()
  })

  it('deletes immediately on shift-click', async () => {
    const wrapper = mount(DialogDeleteGlobalRunner, {
      props: { runner },
      attachTo: document.body,
    })

    await wrapper.find('button').trigger('click', { shiftKey: true })
    await flushPromises()

    expect(deleteGlobalRunnerMock).toHaveBeenCalledWith({
      path: { runner_id: 'r1' },
    })
    expect(wrapper.emitted('deleted')).toBeTruthy()
  })
})
