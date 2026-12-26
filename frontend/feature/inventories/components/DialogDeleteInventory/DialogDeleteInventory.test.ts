import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

const deleteProjectInventoryMock = vi.fn()

vi.mock('@/feature/projects/store/projects', () => ({
  useProjectsStore: () => ({ selectedProject: { id: 'p1' } }),
}))

vi.mock('../../../../client', () => ({
  deleteProjectInventory: (...args: unknown[]) =>
    deleteProjectInventoryMock(...args),
}))

import DialogDeleteInventory from './DialogDeleteInventory.vue'

const inventory = { id: '1', name: 'Main' }

describe('DialogDeleteInventory', () => {
  beforeEach(() => {
    deleteProjectInventoryMock.mockReset()
  })

  afterEach(() => {
    document.body.innerHTML = ''
    vi.restoreAllMocks()
  })

  it('deletes the inventory after confirmation', async () => {
    deleteProjectInventoryMock.mockResolvedValue({ error: undefined })

    const wrapper = mount(DialogDeleteInventory, {
      props: { inventory },
      attachTo: document.body,
    })

    await wrapper.find('button[aria-label="Delete inventory"]').trigger('click')
    await flushPromises()

    const deleteButton = Array.from(document.querySelectorAll('button')).find(
      (button) => button.textContent === 'Delete'
    )
    deleteButton!.dispatchEvent(new MouseEvent('click', { bubbles: true }))
    await flushPromises()

    expect(deleteProjectInventoryMock).toHaveBeenCalledWith({
      path: { project_id: 'p1', inventory_id: '1' },
    })
    expect(wrapper.emitted('deleted')).toBeTruthy()

    wrapper.unmount()
  })

  it('skips confirmation on shift-click', async () => {
    deleteProjectInventoryMock.mockResolvedValue({ error: undefined })

    const wrapper = mount(DialogDeleteInventory, {
      props: { inventory },
      attachTo: document.body,
    })

    await wrapper
      .find('button[aria-label="Delete inventory"]')
      .trigger('click', { shiftKey: true })
    await flushPromises()

    expect(deleteProjectInventoryMock).toHaveBeenCalledWith({
      path: { project_id: 'p1', inventory_id: '1' },
    })

    wrapper.unmount()
  })
})
