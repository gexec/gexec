import { Select } from '@/components/ui/select'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'

const createProjectExecutionMock = vi.fn()
const loadTemplatesMock = vi.fn()
const addExecutionMock = vi.fn()

vi.mock('@/feature/projects/store/projects', () => ({
  useProjectsStore: () => ({ selectedProject: { id: 'p1' } }),
}))

vi.mock('@/feature/templates/providers/TemplatesProvider', () => ({
  useTemplates: () => ({
    templates: ref([{ id: 't1', name: 'Deploy' }]),
    loadTemplates: loadTemplatesMock,
  }),
}))

vi.mock('../../providers/ExecutionsProvider', () => ({
  useExecutions: () => ({
    addExecution: addExecutionMock,
  }),
}))

vi.mock('../../../../client', () => ({
  createProjectExecution: (...args: unknown[]) =>
    createProjectExecutionMock(...args),
}))

import DialogNewExecution from './DialogNewExecution.vue'

async function openDialog() {
  const wrapper = mount(DialogNewExecution, { attachTo: document.body })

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

describe('DialogNewExecution', () => {
  beforeEach(() => {
    createProjectExecutionMock.mockReset()
    loadTemplatesMock.mockReset()
    addExecutionMock.mockReset()

    createProjectExecutionMock.mockResolvedValue({
      data: { id: '1', template_id: 't1' },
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

  it('creates an execution for the selected template', async () => {
    const wrapper = await openDialog()

    const selects = wrapper.findAllComponents(Select)
    selects[0].vm.$emit('update:modelValue', 't1')
    await flushPromises()

    await submitForm()

    expect(createProjectExecutionMock).toHaveBeenCalledWith({
      path: { project_id: 'p1' },
      body: expect.objectContaining({
        template_id: 't1',
        debug: false,
      }),
    })
    expect(addExecutionMock).toHaveBeenCalledWith({
      id: '1',
      template_id: 't1',
    })

    wrapper.unmount()
  })
})
