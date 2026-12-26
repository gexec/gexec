import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

const deleteProjectTemplateMock = vi.fn()

vi.mock('@/feature/projects/store/projects', () => ({
  useProjectsStore: () => ({ selectedProject: { id: 'p1' } }),
}))

vi.mock('../../../../client', () => ({
  deleteProjectTemplate: (...args: unknown[]) =>
    deleteProjectTemplateMock(...args),
}))

import DialogDeleteTemplate from './DialogDeleteTemplate.vue'

const template = { id: '1', name: 'Deploy' }

describe('DialogDeleteTemplate', () => {
  beforeEach(() => {
    deleteProjectTemplateMock.mockReset()
  })

  afterEach(() => {
    document.body.innerHTML = ''
    vi.restoreAllMocks()
  })

  it('deletes the template after confirmation', async () => {
    deleteProjectTemplateMock.mockResolvedValue({ error: undefined })

    const wrapper = mount(DialogDeleteTemplate, {
      props: { template },
      attachTo: document.body,
    })

    await wrapper.find('button[aria-label="Delete template"]').trigger('click')
    await flushPromises()

    const deleteButton = Array.from(document.querySelectorAll('button')).find(
      (button) => button.textContent === 'Delete'
    )
    deleteButton!.dispatchEvent(new MouseEvent('click', { bubbles: true }))
    await flushPromises()

    expect(deleteProjectTemplateMock).toHaveBeenCalledWith({
      path: { project_id: 'p1', template_id: '1' },
    })
    expect(wrapper.emitted('deleted')).toBeTruthy()

    wrapper.unmount()
  })

  it('skips confirmation on shift-click', async () => {
    deleteProjectTemplateMock.mockResolvedValue({ error: undefined })

    const wrapper = mount(DialogDeleteTemplate, {
      props: { template },
      attachTo: document.body,
    })

    await wrapper
      .find('button[aria-label="Delete template"]')
      .trigger('click', { shiftKey: true })
    await flushPromises()

    expect(deleteProjectTemplateMock).toHaveBeenCalledWith({
      path: { project_id: 'p1', template_id: '1' },
    })

    wrapper.unmount()
  })
})
