import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

const deleteProjectRunnerMock = vi.fn()

vi.mock('@/feature/projects/store/projects', () => ({
  useProjectsStore: () => ({ selectedProject: { id: 'p1' } }),
}))

vi.mock('../../../../client', () => ({
  deleteProjectRunner: (...args: unknown[]) => deleteProjectRunnerMock(...args),
}))

import DialogDeleteRunner from './DialogDeleteRunner.vue'

const runner = { id: 'r1', name: 'Runner 1' }

describe('DialogDeleteRunner', () => {
  beforeEach(() => {
    deleteProjectRunnerMock.mockReset()
    deleteProjectRunnerMock.mockResolvedValue({ error: undefined })
  })

  afterEach(() => {
    document.body.innerHTML = ''
    vi.restoreAllMocks()
  })

  it('deletes the runner after confirming', async () => {
    const wrapper = mount(DialogDeleteRunner, {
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

    expect(deleteProjectRunnerMock).toHaveBeenCalledWith({
      path: { project_id: 'p1', runner_id: 'r1' },
    })
    expect(wrapper.emitted('deleted')).toBeTruthy()
  })

  it('deletes immediately on shift-click', async () => {
    const wrapper = mount(DialogDeleteRunner, {
      props: { runner },
      attachTo: document.body,
    })

    await wrapper.find('button').trigger('click', { shiftKey: true })
    await flushPromises()

    expect(deleteProjectRunnerMock).toHaveBeenCalledWith({
      path: { project_id: 'p1', runner_id: 'r1' },
    })
    expect(wrapper.emitted('deleted')).toBeTruthy()
  })
})
