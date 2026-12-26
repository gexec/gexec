import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

const updateProjectMock = vi.fn()

vi.mock('../../../../client', () => ({
  updateProject: (...args: unknown[]) => updateProjectMock(...args),
}))

import DialogEditProject from './DialogEditProject.vue'

const project = {
  id: '1',
  name: 'Infra',
  slug: 'infra',
  created_at: '2026-01-01T00:00:00Z',
  updated_at: '2026-01-01T00:00:00Z',
}

async function openDialog() {
  const wrapper = mount(DialogEditProject, {
    props: { project },
    attachTo: document.body,
  })

  await wrapper.find('button[aria-label="Edit project"]').trigger('click')
  await flushPromises()

  return wrapper
}

// vee-validate's async schema validation resolves over several macrotasks,
// so flushPromises() alone isn't enough to observe the submit outcome.
async function submitForm() {
  document
    .querySelector('form')!
    .dispatchEvent(new Event('submit', { cancelable: true, bubbles: true }))

  await new Promise((resolve) => setTimeout(resolve, 300))
  await flushPromises()
}

describe('DialogEditProject', () => {
  beforeEach(() => {
    updateProjectMock.mockReset()
    updateProjectMock.mockResolvedValue({
      data: { ...project },
      error: undefined,
    })
  })

  afterEach(() => {
    vi.restoreAllMocks()
  })

  it('does not render the form until opened', () => {
    const wrapper = mount(DialogEditProject, {
      props: { project },
      attachTo: document.body,
    })

    expect(document.querySelector('form')).toBeNull()
    wrapper.unmount()
  })

  it('prefills the form with the given project when opened', async () => {
    const wrapper = await openDialog()

    const nameInput =
      document.querySelector<HTMLInputElement>('input[name="name"]')
    const slugInput =
      document.querySelector<HTMLInputElement>('input[name="slug"]')

    expect(nameInput?.value).toBe('Infra')
    expect(slugInput?.value).toBe('infra')

    wrapper.unmount()
  })

  it('submits the update', async () => {
    const wrapper = await openDialog()

    await submitForm()

    expect(updateProjectMock).toHaveBeenCalledWith({
      path: { project_id: '1' },
      body: { name: 'Infra', slug: 'infra' },
    })
    expect(wrapper.emitted('updated')).toBeTruthy()

    wrapper.unmount()
  })
})
