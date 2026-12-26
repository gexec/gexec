import { Select } from '@/components/ui/select'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'

const createProjectScheduleMock = vi.fn()
const loadTemplatesMock = vi.fn()
const addScheduleMock = vi.fn()

vi.mock('@/feature/projects/store/projects', () => ({
  useProjectsStore: () => ({ selectedProject: { id: 'p1' } }),
}))

vi.mock('@/feature/templates/providers/TemplatesProvider', () => ({
  useTemplates: () => ({
    templates: ref([{ id: 't1', name: 'Deploy' }]),
    loadTemplates: loadTemplatesMock,
  }),
}))

vi.mock('../../providers/SchedulesProvider', () => ({
  useSchedules: () => ({
    addSchedule: addScheduleMock,
  }),
}))

vi.mock('../../../../client', () => ({
  createProjectSchedule: (...args: unknown[]) =>
    createProjectScheduleMock(...args),
}))

import DialogNewSchedule from './DialogNewSchedule.vue'

async function openDialog() {
  const wrapper = mount(DialogNewSchedule, { attachTo: document.body })

  await wrapper.find('button').trigger('click')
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

describe('DialogNewSchedule', () => {
  beforeEach(() => {
    createProjectScheduleMock.mockReset()
    loadTemplatesMock.mockReset()
    addScheduleMock.mockReset()

    createProjectScheduleMock.mockResolvedValue({
      data: { id: '1', name: 'Nightly' },
      error: undefined,
    })
  })

  afterEach(() => {
    document.body.innerHTML = ''
    vi.restoreAllMocks()
  })

  it('loads templates when opened', async () => {
    await openDialog()

    expect(loadTemplatesMock).toHaveBeenCalled()
  })

  it('creates a schedule with the selected template', async () => {
    const wrapper = await openDialog()

    const nameInput =
      document.querySelector<HTMLInputElement>('input[name="name"]')!
    nameInput.value = 'Nightly run'
    nameInput.dispatchEvent(new Event('input'))

    const slugInput =
      document.querySelector<HTMLInputElement>('input[name="slug"]')!
    slugInput.value = 'nightly-run'
    slugInput.dispatchEvent(new Event('input'))

    const cronInput =
      document.querySelector<HTMLInputElement>('input[name="cron"]')!
    cronInput.value = '0 0 * * *'
    cronInput.dispatchEvent(new Event('input'))
    await flushPromises()

    const selects = wrapper.findAllComponents(Select)
    selects[0].vm.$emit('update:modelValue', 't1')
    await flushPromises()

    await submitForm()

    expect(createProjectScheduleMock).toHaveBeenCalledWith({
      path: { project_id: 'p1' },
      body: expect.objectContaining({
        name: 'Nightly run',
        slug: 'nightly-run',
        template_id: 't1',
        cron: '0 0 * * *',
        active: true,
      }),
    })
    expect(addScheduleMock).toHaveBeenCalledWith({ id: '1', name: 'Nightly' })

    wrapper.unmount()
  })
})
