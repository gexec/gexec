import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'

const updateProjectScheduleMock = vi.fn()
const loadTemplatesMock = vi.fn()

vi.mock('@/feature/projects/store/projects', () => ({
  useProjectsStore: () => ({ selectedProject: { id: 'p1' } }),
}))

vi.mock('@/feature/templates/providers/TemplatesProvider', () => ({
  useTemplates: () => ({
    templates: ref([{ id: 't1', name: 'Deploy' }]),
    loadTemplates: loadTemplatesMock,
  }),
}))

vi.mock('../../../../client', () => ({
  updateProjectSchedule: (...args: unknown[]) =>
    updateProjectScheduleMock(...args),
}))

import DialogEditSchedule from './DialogEditSchedule.vue'

const schedule = {
  id: '1',
  name: 'Nightly',
  slug: 'nightly',
  template_id: 't1',
  cron: '0 0 * * *',
  active: true,
}

async function openDialog() {
  const wrapper = mount(DialogEditSchedule, {
    props: { schedule },
    attachTo: document.body,
  })

  await wrapper.find('button[aria-label="Edit schedule"]').trigger('click')
  await flushPromises()

  return wrapper
}

async function submitForm() {
  document
    .querySelector('form')!
    .dispatchEvent(new Event('submit', { cancelable: true, bubbles: true }))

  await new Promise((resolve) => setTimeout(resolve, 300))
  await flushPromises()
}

describe('DialogEditSchedule', () => {
  beforeEach(() => {
    updateProjectScheduleMock.mockReset()
    loadTemplatesMock.mockReset()
    updateProjectScheduleMock.mockResolvedValue({
      data: { ...schedule },
      error: undefined,
    })
  })

  afterEach(() => {
    document.body.innerHTML = ''
    vi.restoreAllMocks()
  })

  it('does not render the form until opened', () => {
    const wrapper = mount(DialogEditSchedule, {
      props: { schedule },
      attachTo: document.body,
    })

    expect(document.querySelector('form')).toBeNull()
    wrapper.unmount()
  })

  it('loads templates and prefills the form when opened', async () => {
    const wrapper = await openDialog()

    expect(loadTemplatesMock).toHaveBeenCalled()

    const nameInput =
      document.querySelector<HTMLInputElement>('input[name="name"]')

    expect(nameInput?.value).toBe('Nightly')

    wrapper.unmount()
  })

  it('submits the update', async () => {
    const wrapper = await openDialog()

    await submitForm()

    expect(updateProjectScheduleMock).toHaveBeenCalledWith({
      path: { project_id: 'p1', schedule_id: '1' },
      body: {
        name: 'Nightly',
        slug: 'nightly',
        template_id: 't1',
        cron: '0 0 * * *',
        active: true,
      },
    })
    expect(wrapper.emitted('updated')).toBeTruthy()

    wrapper.unmount()
  })
})
