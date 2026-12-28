import { Select } from '@/components/ui/select'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

const createGlobalRunnerMock = vi.fn()
const addRunnerMock = vi.fn()

vi.mock('@/feature/projects/store/projects', () => ({
  useProjectsStore: () => ({
    projects: [{ id: 'p1', name: 'Project 1' }],
  }),
}))

vi.mock('../../providers/GlobalRunnersProvider', () => ({
  useGlobalRunners: () => ({
    addRunner: addRunnerMock,
  }),
}))

vi.mock('../../../../client', () => ({
  createGlobalRunner: (...args: unknown[]) => createGlobalRunnerMock(...args),
}))

import DialogNewGlobalRunner from './DialogNewGlobalRunner.vue'

async function openDialog() {
  const wrapper = mount(DialogNewGlobalRunner, { attachTo: document.body })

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

describe('DialogNewGlobalRunner', () => {
  beforeEach(() => {
    createGlobalRunnerMock.mockReset()
    addRunnerMock.mockReset()

    createGlobalRunnerMock.mockResolvedValue({
      data: { id: '1', name: 'Runner 1' },
      error: undefined,
    })
  })

  afterEach(() => {
    document.body.innerHTML = ''
    vi.restoreAllMocks()
  })

  it('creates a runner unassigned to any project by default', async () => {
    await openDialog()

    const nameInput =
      document.querySelector<HTMLInputElement>('input[name="name"]')!
    nameInput.value = 'Global runner'
    nameInput.dispatchEvent(new Event('input'))

    const slugInput =
      document.querySelector<HTMLInputElement>('input[name="slug"]')!
    slugInput.value = 'global-runner'
    slugInput.dispatchEvent(new Event('input'))

    const tokenInput = document.querySelector<HTMLInputElement>(
      'input[name="token"]'
    )!
    tokenInput.value = 'tok'
    tokenInput.dispatchEvent(new Event('input'))
    await flushPromises()

    await submitForm()

    expect(createGlobalRunnerMock).toHaveBeenCalledWith({
      body: expect.objectContaining({
        name: 'Global runner',
        slug: 'global-runner',
        token: 'tok',
        project_id: undefined,
      }),
    })
    expect(addRunnerMock).toHaveBeenCalledWith({ id: '1', name: 'Runner 1' })
  })

  it('creates a runner assigned to the selected project', async () => {
    const wrapper = await openDialog()

    const nameInput =
      document.querySelector<HTMLInputElement>('input[name="name"]')!
    nameInput.value = 'Global runner'
    nameInput.dispatchEvent(new Event('input'))

    const tokenInput = document.querySelector<HTMLInputElement>(
      'input[name="token"]'
    )!
    tokenInput.value = 'tok'
    tokenInput.dispatchEvent(new Event('input'))

    const select = wrapper.findComponent(Select)
    select.vm.$emit('update:modelValue', 'p1')
    await flushPromises()

    await submitForm()

    expect(createGlobalRunnerMock).toHaveBeenCalledWith({
      body: expect.objectContaining({
        project_id: 'p1',
      }),
    })
  })
})
